# Interface

The contract of `github.com/epistemer/audit`. The reasons are
[neozp ADR 0003](https://github.com/epistemer/neozp/blob/main/docs/adr/0003-audit-trail.md).

**Status:** locked as drafted on 2026-12-11: epistemer chose the new package
with its interface locked (ADR 0003 Q1 and Q2) and created this repository.

## 1. Surface

| Identifier | What it is |
|---|---|
| `Schema` | the SQL for the app's migration: table `audit_trail`, indexes by subject and by actor, triggers that refuse an update, delete or truncate (SQLSTATE `AU001`) |
| `Actor{Kind, ID}`, `Subject{Type, ID}` | who did it and to what; ids are text, empty for the system or the whole app |
| `Record` | actor, action, subject, `Before` and `After` (maps of text, either may be nil), reason |
| `Line` | a `Record` with its `ID` and `At` |
| `New(opts...)`, `Option` | a `Trail`; it holds no connection |
| `WithClock(now)` | the time of each line; without it, the transaction's `now()` |
| `WithPersonal(keyID, key, fields...)` | fields stored as HMAC-SHA-256 under key (≥ 32 bytes), written `keyID:base64url` |
| `(*Trail).Record(ctx, pgx.Tx, Record)` | adds a line in the caller's transaction |
| `(*Trail).Hash(value)`, `ErrNoKey` | what a personal value is stored as |
| `Querier`, `Page{Before, Limit}` | what reading runs on (a tx, pool or conn); a page newest first |
| `(*Trail).BySubject`, `(*Trail).ByActor` | a page of lines and the page after it, or nil |

## 2. Guarantees

1. `Record` writes through the `pgx.Tx` it is given and nothing else: the line
   commits or rolls back with that transaction.
2. Nothing in the package changes or removes a line. With `Schema` applied,
   an `UPDATE` or `DELETE` that matches a row of `audit_trail`, or a
   `TRUNCATE`, fails with `AU001`. The triggers don't hold against the
   database's owner, who can drop them or set `session_replication_role` to
   `replica`; revoking the rights from the app's role does.
3. A field named in `WithPersonal` never reaches the database in the clear,
   in `Before` or `After`. `Action`, the ids and `Reason` are stored as given.
   `New` refuses a second `WithPersonal`, so no field set replaces another.
4. `Record` refuses a record with no actor kind, no action or no subject type,
   or with a string that isn't valid UTF-8 or holds a NUL byte, before it
   touches the transaction.
5. Pages are ordered by `ID`, newest first; `Limit` is 50 when zero or less
   and at most 500, and the next page carries the limit used. A line whose
   transaction commits after a page was read, with a lower id than that
   page's start, is missed by that walk, not lost from the table.

## 3. Amendments

None yet.
