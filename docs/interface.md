# Interface

The contract of `github.com/epistemer/audit`. The reasons are
[neozp ADR 0003](https://github.com/epistemer/neozp/blob/main/docs/adr/0003-audit-trail.md).

**Status:** locked as drafted on 2026-12-11: epistemer chose the new package
with its interface locked (ADR 0003 Q1 and Q2) and created this repository.

## 1. Surface

| Identifier | What it is |
|---|---|
| `Schema` | the SQL for the app's migration: table `audit_trail`, indexes by subject and by actor, triggers that refuse an update, delete or truncate (SQLSTATE `AU001`) |
| `Action`, `ActorKind`, `SubjectType` | declared names (amendment 2): `DeclareAction`, `DeclareActorKind`, `DeclareSubjectType`; `Actions`, `ActorKinds`, `SubjectTypes`; `LookupAction`, `LookupActorKind`, `LookupSubjectType`; each has `Name`, `String`, `IsZero`, `MarshalText` |
| `Actor{Kind ActorKind, ID}`, `Subject{Type SubjectType, ID}`, `ActorKind.Of(id)`, `SubjectType.Of(id)` | who did it and to what; ids are text, empty for the system or the whole app |
| `Field[T]`, `DeclareField(name, text, parse)`, `DeclarePersonal(name)`, `Field.Is(v)` | a declared field of a change, holding a `T` (amendment 4); a personal one is a `Field[string]` |
| `Detail`: `Name`, `Text`, `Value`, `Personal`, `Format` | one field of a change; `Value` is the `T` its declaration reads from the text; `Personal` says that its field is a personal one; `Format` (fmt's) prints no personal value |
| `StoredDetails(map[string]string)` | the details of a line that the app read with its own query (amendment 5) |
| `Record` | actor, action, subject, `Before` and `After` (`[]Detail`, either may be nil), reason |
| `Line` | a `Record` with its `ID` and `At`; its details are sorted by name |
| `New(opts...)`, `Option` | a `Trail`; it holds no connection |
| `WithClock(now)` | the time of each line; without it, the transaction's `now()` |
| `WithPersonal(keyID, key)` | the key (≥ 32 bytes) for the declared personal fields: each is stored as its HMAC-SHA-256, written `keyID:base64url` |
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
3. The value of a field declared with `DeclarePersonal` never reaches the
   database in the clear, in `Before` or `After`, nor an error's text, nor
   what fmt prints of a `Detail` or a `Record` (a log line, say). Only `Text`
   and `Value` give it, on the `Detail` that `Is` made. `Action`, the ids and
   `Reason` are stored as given. `New` refuses a trail without `WithPersonal`
   while a personal field is declared, and a second `WithPersonal`.
4. `Record` refuses a record with no actor kind, no action or no subject type,
   with one this process doesn't declare (amendment 3), with a `Detail` that
   no field declared in this process made, with one field twice in `Before` or
   twice in `After` (amendment 4), or with a string that isn't valid UTF-8 or
   holds a NUL byte, before it touches the transaction. The error of such a
   string has the kind "invalid" (`Kind() string`), which
   `github.com/epistemer/errors` reads; the others are the app's own mistakes
   and have none. An action, kind or type can only be made by its
   `Declare` function (which panics on a bad or repeated name), by `Lookup`
   of a declared name, or by reading the trail, and a `Detail` only by a
   declared field's `Is`, by reading the trail, or by `StoredDetails` from text
   the app read from it, so a misspelled one doesn't
   compile.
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

2. **2026-12-16, declared names (breaking, v0.3.0).** epistemer's rule for
   neozp is typed declarations with no magic strings, so a misspelling is
   caught when the app builds, not in review. `Record.Action`,
   `Filter.Action`, `Actor.Kind` and `Subject.Type` change from `string`
   to `Action`, `ActorKind` and `SubjectType`: structs with an unexported
   name, so an untyped string constant can't stand in for one. Defaults
   taken, listed for epistemer:
   - All three are typed, not only the action: a kind of actor or a type
     of record is as easy to misspell.
   - A name is 1 to 64 bytes of `a-z`, `0-9`, `.`, `_`, `-`, starting with
     a letter. Each `Declare` panics on a bad name or on a name declared
     twice, at init, like `http.HandleFunc`. The three sets are separate:
     one word can be both a kind of actor and a type of record.
   - `Actions`, `ActorKinds` and `SubjectTypes` list the declared names,
     sorted, for a staff page's filter. `Lookup` turns a name from outside
     the code (a query string) into a value only when it is declared; a
     name that isn't comes back with `false` (and, since amendment 3, as a
     value `List` refuses).
   - A `Line` read from the trail keeps the name as stored, declared in
     this process or not, so an action an older release wrote still reads.
   - Each type has `MarshalText` and no `UnmarshalText`, so a `Line`
     encodes to JSON as the names, and only `Lookup` makes one from text.
   - `Schema` and the stored text are unchanged; no migration.

3. **2026-12-22, names that aren't declared (part of the same breaking
   v0.3.0).** The cross-model review of amendment 2 found that a `Line` read
   from the trail carries its stored names, so its `Record` could be written
   back with a name nobody declares, and that a `Lookup` whose `false` went
   unchecked gave a filter `List` ignored. Defaults taken, listed for
   epistemer:
   - `Record` refuses an actor kind, action or subject type that isn't
     declared in this process, before it touches the transaction. Reading is
     unchanged: a `Line` keeps any stored name, and `List`, `ByActor` and
     `BySubject` still find lines by one read from a `Line`.
   - `Lookup` of a name that isn't declared still reports `false` with a
     value whose `IsZero` is true, but `List` refuses that value instead of
     reading it as a field left unset. `Lookup("")`, a filter left blank,
     gives the zero value, which `List` ignores as before. No exported name
     changes.
   - `ByActor` refuses an actor with no kind and `BySubject` a subject with
     no type, as `Record` and `List` do; they used to return no lines.

4. **2026-12-22, declared fields (breaking, v0.4.0).**
   epistemer approved the proposal in issue #6: amendment 2 left the details of
   a line as text for both halves, so a misspelled field compiled, a misspelled
   personal one was stored in the clear, and a page couldn't tell an amount
   from a count. `Record.Before` and `After` change from `map[string]string` to
   `[]Detail`, made by `Field.Is`, and `WithPersonal` loses its field names to
   `DeclarePersonal`. As approved: the compiler refuses a misspelled field or a
   value of another type, `New` needs `WithPersonal` while a personal field is
   declared, and `Record` refuses a name given twice. Defaults taken, listed
   for epistemer:
   - `Declare`'s rules are amendment 2's: the same names, and a panic on a bad
     or repeated one, or on a nil `text` or `parse`. Fields and personal
     fields share one set of names, separate from the other three.
   - `Schema` and what is stored are unchanged, byte for byte: a JSON object of
     name to text, SQL `NULL` for nil, `{}` for an empty slice. No migration.
   - `Record` also refuses a field this process doesn't declare (one read from
     an older release's line), as amendment 3 does for the other names.
   - A `Line`'s details are sorted by name. `Value` is the stored text, a
     string, for a personal field's hash, for a name this process doesn't
     declare, and for a text its `parse` refuses, such as a form an older
     release wrote: one old line never fails a page.
   - `WithPersonal` is accepted while no personal field is declared, so `Hash`
     still finds what an older release stored.
   - `Detail` has one method the proposal didn't list, `Format`, which fmt
     needs to print a personal field without its value.
   - A personal `Detail` read from a `Line` and recorded again has its hash
     hashed, as v0.3.0 did: `Record` can't tell a hash from a value.
   - A `Detail` encodes to JSON as `{}`, where the maps encoded as they were.
     A `MarshalJSON` would be a new exported name, so it waits for epistemer.

5. **2026-12-23, `StoredDetails` and `Detail.Personal` (additive).** An app's
   history page sorts, searches and joins the trail in a view of its own, which
   `Schema`'s comment allows, and since amendment 4 only a `Line` had the
   values that the declarations read: such a page showed an amount as its
   stored digits. `StoredDetails` gives them for the text it read. `Personal`
   replaces a second list of the personal names in the app, kept so that a page
   shows no hash. Defaults taken, listed for epistemer:
   - It takes the decoded object, as pgx scans the `jsonb`, and not its bytes,
     so it has no error to return.
   - It asks no `Trail`: what a declaration reads depends on none.
   - The guarantees stay. A `Detail` it makes is one read from the trail, and
     `Record` treats it as one: a name not declared is refused, and a personal
     field's text is hashed.
