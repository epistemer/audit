---
name: audit
description: How to use audit (github.com/epistemer/audit), neozp's append-only audit trail, which records who did what to which record, when and why, with the values before and after, in the app's own PostgreSQL transaction. Use it when adding the audit_trail table to an app's migrations (audit.Schema, revoking UPDATE, DELETE and TRUNCATE, SQLSTATE AU001), making a Trail (audit.New, WithPersonal, WithClock), recording a change in the same pgx.Tx as the change (Trail.Record, Record, Actor, Subject, Before and After), declaring the app's actions, actor kinds and subject types (DeclareAction, DeclareActorKind, DeclareSubjectType, Of, LookupAction, Actions) and its personal field names once as typed values, keeping personal data out of the trail as a keyed hash (WithPersonal, Hash, ErrNoKey, key ids and rotation), showing a record's history or a person's recent actions (BySubject, ByActor, Page, Line, Querier), a staff page of the whole trail filtered by who, record, action and date (Filter, List), writing other packages' events (auth/approval's Recorder) into the trail through an adapter, or testing against PostgreSQL.
---

# Using audit

Written for **audit v0.3.0**: the locked interface plus amendments 1 to 3.
v0.3.0 is breaking: an action, an actor's kind and a subject's type are
declared values, not strings, so the examples here don't compile on v0.2.0
(the table is unchanged). Look at the version in the app's go.mod: on v0.2.0,
upgrade first or go by that version's `go doc`; if it's newer than v0.3.0,
read the repo's CHANGELOG.md.
The source is https://github.com/epistemer/audit; docs/interface.md is the
full contract (locked) and neozp ADR 0003 the design. audit imports no other
neozp package, only `github.com/jackc/pgx/v5`, so it needs no other skill;
load `auth` only for the approval adapter below, and `cfgx` for the key.

Release tags this skill is written for: `v0.2.0`, `v0.3.0`. (CI wants every
tag from this skill's first on that line; the text is v0.3.0's.)

## The model

- A **line** is one thing done to one subject: an `Actor{Kind, ID}`, an
  `Action`, a `Subject{Type, ID}`, `Before` and `After` (small maps of the
  changed fields, as text) and a `Reason`. The trail adds its `ID` and `At`.
- **A line commits with the change it describes.** `Record` writes only
  through the `pgx.Tx` it's given: a change that rolls back leaves no line,
  one that commits always has one.
- **Append-only.** The package has no update or delete, and `Schema`'s
  triggers refuse an `UPDATE`, `DELETE` or `TRUNCATE` with SQLSTATE `AU001`.
- **Personal data is never stored in the clear.** A field named in
  `WithPersonal` is stored as `keyID:` + HMAC-SHA-256 in base64url; destroy
  the key and no hash can be tied to a value again, so the trail can outlive
  the personal data.
- A `Trail` holds no connection: each call takes the transaction, pool or
  connection it runs on. It is safe for concurrent use; make one at startup.

## Wiring

```go
// a migration of the app's own (neozp D17): up is audit.Schema; down is
//   drop table audit_trail; drop function audit_trail_append_only();
// and, in the same migration or the role setup, run by the role that owns
// the table, which isn't the one the app connects as:
//   grant select, insert on audit_trail to app_role;
//   revoke update, delete, truncate on audit_trail from app_role;

trail, err := audit.New(
	// the key: a cfgx Secret of at least 32 bytes; personalFields: below
	audit.WithPersonal("k1", cfg.AuditKey().Bytes(), personalFields...),
)
if err != nil {
	return err
}
accounts := newAccounts(pool, trail) // hand it to the services that record
```

- The triggers guard against a mistake in the app's code, not against the
  table's owner, who can drop them, or a superuser (or a role granted `SET` on
  `session_replication_role`), who can skip them. **Revoke the rights from the
  role the app connects as.** That holds only if the role isn't a superuser,
  owns neither `audit_trail` nor its schema, isn't a member of a role that
  does, and doesn't get the rights through `PUBLIC` or another role: an owner
  can grant them back to itself, or drop the table. So run migrations as
  another role.
- `Schema` is also sqlc's schema for `audit_trail` if the app reads the
  table with its own queries.
- `WithClock(now)` sets each line's time; without it a line takes its
  transaction's `now()` (the time the transaction started, so every line of
  one transaction shares it). Order is by `ID`, never by `At`.
- `New` returns an error for a nil clock, a second `WithPersonal`, an empty
  key id or one with a colon, a key shorter than 32 bytes, or no fields.
  Name every personal field in one `WithPersonal`.

## Names: declare once

An action, a kind of actor and a type of record are values of
`audit.Action`, `audit.ActorKind` and `audit.SubjectType`, each declared once
at package level. A literal in their place doesn't compile. The keys of
`Before`/`After` and `WithPersonal`'s field names are still **plain strings**:
give them a named type of the app's own.

```go
var (
	AccountClose = audit.DeclareAction("account.close")
	AccountOpen  = audit.DeclareAction("account.open")

	Staff  = audit.DeclareActorKind("staff")
	System = audit.DeclareActorKind("system")

	Account = audit.DeclareSubjectType("account")
)

type Field string // a key of Before and After

const (
	FieldState Field = "state"
	FieldEmail Field = "email" // personal: named in WithPersonal
	FieldPhone Field = "phone" // personal
)

var personalFields = []string{string(FieldEmail), string(FieldPhone)} // WithPersonal("k1", key, personalFields...)

func auditRecord(a audit.Action, by audit.Actor, s audit.Subject, before, after map[Field]string, why string) audit.Record {
	return audit.Record{Actor: by, Action: a, Subject: s,
		Before: fields(before), After: fields(after), Reason: why}
}

func fields(m map[Field]string) map[string]string {
	if m == nil {
		return nil // nil stays nil: a record created, or removed
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[string(k)] = v
	}
	return out
}
```

- `Staff.Of(id)` is an `Actor` and `Account.Of(id)` a `Subject`.
- A name is 1 to 64 bytes of `a-z`, `0-9`, `.`, `_`, `-`, starting with a
  letter. Each `Declare` panics on a bad name or one declared twice, so call
  it only in a package-level `var`, in tests too. The three sets are
  separate.
- Each type has `Name()`, `String()`, `IsZero()` and `MarshalText`, and no
  `UnmarshalText`: text becomes one only through `Lookup` (see Reading).
- Fields matter most: **a field name that doesn't match
  `WithPersonal`'s exactly is stored in the clear.** One declared `Field`,
  used in both places, makes that a compile-time fact.
- Actions, kinds and types are stored in the table and read back by pages
  and reports: treat them as permanent, like i18n keys.
- When another neozp package hands the app an actor (auth's session user, an
  approval's `Actor`), map its kind to the app's declared
  `audit.ActorKind` in one adapter.

## Recording

```go
const reasonClosedByHolder = "asked by the holder" // declared once, like the actions

return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
	if err := q.WithTx(tx).CloseAccount(ctx, id); err != nil {
		return err
	}
	return trail.Record(ctx, tx, auditRecord(AccountClose, Staff.Of(userID), Account.Of(id),
		map[Field]string{FieldState: "open"},
		map[Field]string{FieldState: "closed"},
		reasonClosedByHolder)) // a declared reason, never free text someone typed
})
```

- **Record in the transaction that makes the change**, never in one of its
  own or after the commit: that is the whole guarantee.
- `Before` nil for a record created, `After` nil for one removed, both nil
  for an act that changes no field (staff opened a record). Put only the
  fields that changed, as text, so a decimal stays exact (`amount.String()`).
- `Action`, the ids and `Reason` are stored as given: **no personal data in
  them** (no email as a subject id, no name in a reason). Don't pass text a
  person typed into `Reason`: the line is append-only, so whatever it holds
  stays forever. Use a declared reason, or keep the typed note in the app's
  own table, where it can be removed.
- **No secrets anywhere in a line**: no password or its hash, token, API
  key or code in `Before`, `After` or `Reason` (`WithPersonal` only hashes,
  and a keyed hash of a secret is still a lasting fingerprint of it). For a
  credential change, record the action with nil maps, or a key's id.
- `Record` refuses, before it touches `tx`, a record whose actor kind, action
  or subject type is missing or isn't declared in this process, and any
  string that isn't valid UTF-8 or holds a
  NUL byte. Its errors are plain Go errors, private: return them (the
  transaction rolls back) and let the app's own error declarations decide
  what people see.
- An actor with no id of its own (the system, a job) is `System.Of("")`; a
  subject that is the whole app (a global setting) has an empty id too.
- Other packages' events reach the trail through an adapter the app writes.
  auth's `approval.Recorder` hands the app each proposal and decision in the
  same `pgx.Tx`; declare an audit action for each of its
  `EventKind`s, from approval's own constant and not a literal:

```go
var approvalActions = map[approval.EventKind]audit.Action{
	approval.Proposed:  audit.DeclareAction(string(approval.Proposed)),
	approval.Approved:  audit.DeclareAction(string(approval.Approved)),
	approval.Rejected:  audit.DeclareAction(string(approval.Rejected)),
	approval.Withdrawn: audit.DeclareAction(string(approval.Withdrawn)),
}

type approvalAudit struct{ trail *audit.Trail }

func (a approvalAudit) Record(ctx context.Context, tx pgx.Tx, e approval.Event) error {
	return a.trail.Record(ctx, tx, audit.Record{
		// actorKindOf and subjectTypeOf map approval's strings to the app's
		// declared audit.ActorKind and audit.SubjectType, so BySubject and
		// ByActor find these lines
		Actor:   actorKindOf(e.By.Kind).Of(e.By.ID),
		Action:  approvalActions[e.Kind], // a kind not in the map is refused, and rolls back
		Subject: subjectTypeOf(e.Proposal.Subject.Type).Of(e.Proposal.Subject.ID),
		// No Reason: a rejection's reason is free text a person typed. It is
		// kept with the proposal already; don't copy it into the trail too.
	})
}
// approval.New(approval.WithRecorder(approvalAudit{trail}))
```

## Reading

```go
// every line of one account, a page at a time
page := audit.Page{Limit: 20}
for {
	lines, next, err := trail.BySubject(ctx, pool, Account.Of(id), page)
	if err != nil {
		return err
	}
	for _, l := range lines {
		show(l) // l.ID, l.At, l.Actor, l.Action, l.Before, l.After, l.Reason
	}
	if next == nil { // nil after the last page
		return nil
	}
	page = *next
}
```

`trail.ByActor(ctx, pool, Staff.Of(userID), page)` gives a person's actions
the same way.

A staff page of the whole trail uses `List` with a `Filter`; every field that
is set must match, and a zero `Filter` lists everything:

```go
f := audit.Filter{
	Actor:  audit.Actor{Kind: Staff}, // any staff member; Staff.Of(id) for one
	Action: AccountClose,             // exact match, no prefix
	From:   from, Until: until,       // From included, Until not
}
lines, next, err := trail.List(ctx, pool, f, page) // audit.Page{} for the first
if err != nil {
	return err // a filter List refuses, too
}
render(lines, next) // *next, with the same Filter, is the page after
```

- In `List`'s `Filter`, `Actor` and `Subject` match by kind or type alone
  when `ID` is empty (every id of that kind), so to read only the lines
  with no id, such as the system's, use `ByActor` or `BySubject`; an
  `ID` without its kind or type is refused, and so is `Until` before `From`.
- **A filter from a query string goes through `Lookup`**:

  ```go
  name := q.Get("action")
  a, ok := audit.LookupAction(name)
  if !ok && name != "" { // ok is false for a blank filter too
  	return errUnknownAction // the app's own 400
  }
  f.Action = a
  ```

  A name that isn't declared gives a value that `List` refuses, so a check
  left out is an error and never the whole trail; `""` gives the zero value,
  which `List` ignores. `IsZero()` is true for both, so don't tell them apart
  by it. `LookupActorKind` and `LookupSubjectType` do the same. `Actions()`,
  `ActorKinds()` and `SubjectTypes()` fill the page's menus.
- `BySubject` refuses a subject with no type and `ByActor` an actor with no
  kind.
- `From` and `Until` bound `At`, but pages stay keyed by `ID`.
- `Schema` adds no index for action or time: an app with a large trail adds
  its own in a migration, such as on `(action, id)` or `(at)`.
- A `Querier` is a `pgx.Tx`, a `*pgxpool.Pool` or a `*pgx.Conn`.
- Pages are newest first by `ID`. `Limit` ≤ 0 is 50, at most 500; `Before` 0
  starts at the newest line; the next page carries the limit used.
- A personal field reads back as its hash. To find lines that mention a
  value, `h, err := trail.Hash(v)` and compare with the stored field (in the
  app's own query on `before`/`after`, which are `jsonb`). `Hash` on a trail
  with no `WithPersonal` is `ErrNoKey`.
- Compare `l.Action == AccountClose`, never its `Name()` with a literal. A
  line may hold a name an older release declared: it still reads, `Name()`
  gives it, and it can filter `List`, but `Record` refuses it in a new line.
- A line whose transaction commits after a page was read, with a lower id
  than that page's start, is missed by that walk, not lost from the table.

## Keys

- The key is a secret (a cfgx Secret): never log it or store it beside the
  trail. audit never logs or stores it.
- To rotate, make the trail with a new key id (`"k2"`) and key. Old lines
  keep `k1:` hashes; `Hash` gives only the current key's, so a search by
  value finds lines written under the current key. Destroying a key is how
  its personal values are forgotten.

## Testing

The package's own tests need PostgreSQL: `AUDIT_TEST_DSN` names a database
where they may create and drop schemas; without it they skip. An app tests
the same way, against a real database with `audit.Schema` applied:

```go
trail, err := audit.New(
	audit.WithClock(func() time.Time { return fixed }),
	audit.WithPersonal("test", bytes.Repeat([]byte{1}, 32), personalFields...),
)
if err != nil {
	t.Fatal(err)
}
// run the handler or service under test, then:
lines, _, err := trail.BySubject(ctx, pool, Account.Of("7"), audit.Page{})
if err != nil {
	t.Fatal(err)
}
hash, err := trail.Hash("sara@toyshop.example")
if err != nil {
	t.Fatal(err)
}
want := map[string]string{string(FieldState): "closed", string(FieldEmail): hash} // never the address
if len(lines) != 1 || lines[0].Action != AccountClose || !maps.Equal(lines[0].After, want) {
	t.Errorf("got %+v, want one %s with %v", lines, AccountClose, want)
}
```

- Test the rollback too: a change whose transaction fails leaves no line.
- An `UPDATE` or `DELETE` on `audit_trail` that matches a row fails with a
  `*pgconn.PgError` whose `Code` is `"AU001"` (the trigger runs per row, so
  one that matches none succeeds: insert a line first). `TRUNCATE` always
  fails.

## Pitfalls

- A `Declare` call outside a package-level `var`: a second run of the same
  function or test panics, since a name is declared once per process.
- A literal field name at a call site: a typo stores a personal field in the
  clear. Declare it once (above).
- Recording outside the change's transaction (after `Commit`, or on the
  pool): a crash between the two leaves a change with no line.
- Personal data in `Action`, an id or `Reason`: only `Before`/`After` fields
  named in `WithPersonal` are hashed. Secrets go in no field at all.
- Two `WithPersonal` options: `New` refuses it; name every field in one.
- Relying on the triggers alone: revoke `UPDATE`, `DELETE` and `TRUNCATE`
  from the app's role.
- Sorting by `At`: lines of one transaction share it. Sort by `ID`.

## Working with Gemini (agy)

agy reads workspace skills from `.agents/skills/`, so this file has an
identical copy at `.agents/skills/audit/SKILL.md`, and the repository's
`GEMINI.md` tells Gemini to read it. When you brief Gemini on audit code, name
that path and ask it to read the file first; don't paste the file into the
brief.

## Keeping this skill current

This file lives in audit's repository at `.claude/skills/audit/SKILL.md`
(https://github.com/epistemer/audit), with an identical copy for agy at
`.agents/skills/audit/SKILL.md`. When the exported API changes, update this file
in the same pull request and copy it over the `.agents` copy. When you
prepare a release, bump the "Written for" line and add the new tag to the
line "Release tags this skill is written for:". CI (neozp's
`tools/agents/check`) fails when the copies differ, when the API changed but
this file didn't, and when a release or a pushed tag isn't on that line. Apps vendor
it with neozp's `tools/skills/sync`.
