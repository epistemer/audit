package audit

// Schema is the SQL that makes the trail: the table audit_trail, its two
// indexes, and the triggers that refuse an update, a delete or a truncate.
// The app puts it in a migration of its own, with its other files (neozp
// D17); it is also sqlc's schema for the table, if the app reads it itself.
//
// The triggers raise SQLSTATE AU001. They guard against a mistake in the
// app's code, not against the database's owner, who can drop a trigger or
// set session_replication_role to replica, which skips them. To guard
// against that too, revoke UPDATE, DELETE and TRUNCATE on audit_trail from
// the role the app connects as. The update and delete trigger runs for each
// row, so an UPDATE or DELETE that matches no row succeeds: it changed
// nothing.
//
// The down migration is:
//
//	drop table audit_trail;
//	drop function audit_trail_append_only();
const Schema = `create table audit_trail (
    id           bigint generated always as identity primary key,
    at           timestamptz not null,
    actor_kind   text not null check (actor_kind <> ''),
    actor_id     text not null default '',
    action       text not null check (action <> ''),
    subject_type text not null check (subject_type <> ''),
    subject_id   text not null default '',
    before       jsonb,
    after        jsonb,
    reason       text not null default ''
);
create index audit_trail_subject on audit_trail (subject_type, subject_id, id);
create index audit_trail_actor on audit_trail (actor_kind, actor_id, id);

create function audit_trail_append_only() returns trigger language plpgsql as $$
begin
    raise exception 'audit_trail is append-only' using errcode = 'AU001';
end $$;
create trigger audit_trail_no_change before update or delete on audit_trail
    for each row execute function audit_trail_append_only();
create trigger audit_trail_no_truncate before truncate on audit_trail
    for each statement execute function audit_trail_append_only();
`
