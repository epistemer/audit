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
| `Filter{Actor, Subject, Action, From, Until}`, `(*Trail).List` | a page of the lines that match every field set, and the page after it, or nil (amendment 1) |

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
5. Pages, `List`'s included, are ordered by `ID`, newest first; `Limit` is 50 when zero or less
   and at most 500, and the next page carries the limit used. A line whose
   transaction commits after a page was read, with a lower id than that
   page's start, is missed by that walk, not lost from the table.

## 3. Amendments

1. **2026-12-16, `Filter` and `List` (additive).** An app's staff page of
   the whole trail filters by who, by kind or id of record, by action and
   by date, which `BySubject` and `ByActor` can't. `List` reads a page of
   the lines that match every field of a `Filter` that is set; a zero
   `Filter` lists the whole trail. Defaults taken, which epistemer can
   overturn (D19):
   - `Actor` and `Subject` match by kind or type alone when `ID` is empty,
     and by both when it is set. The lines of an actor or subject with no
     id alone stay `ByActor`'s and `BySubject`'s. An `ID` without its kind
     or type is refused.
   - `Action` matches exactly; there is no prefix match.
   - `From` is included and `Until` is not; `Until` before `From` is
     refused. They bound `At`, but pages stay ordered and keyed by `ID`
     (guarantee 5), since `At` is a transaction's start and can disagree
     with `ID`'s order.
   - A filter with a string that isn't valid UTF-8 or holds a NUL is
     refused before the querier is used, so it can't abort the caller's
     transaction.
   - `Schema` gains no index. A filter by actor or subject uses its index;
     one by action or time alone has no index of its own, so on a
     large trail it reads more rows to fill a page. An app whose trail grows large adds its own index in a
     migration, such as on `(action, id)` or `(at)`.
   - The caller passes the same `Filter` with each next page; `Page` does
     not carry it.
