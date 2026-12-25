# Status

## 2026-12-11

- Wrote the package for neozp#25 from the issue and the design in neozp
  ADR 0003: `Record` in the caller's `pgx.Tx`, `Schema` with append-only
  triggers, personal fields as a keyed hash, reading by subject and by
  actor. Tested against PostgreSQL 16 (commit and rollback, the triggers,
  hashing, pages, the clock, refusals).
- epistemer chose a new package, locked as drafted (ADR 0003 Q1, Q2), and
  created this repository.
- zaynpay moved its stand-in audit table onto this package.

## 2026-12-14

- A cross-model review of the merged code found that a second
  `WithPersonal` left the first one's fields in the clear: `New` now
  refuses it. `Record` refuses strings PostgreSQL can't store, the next
  page carries the limit used, and the docs name the triggers' limits.
- The changelog dates `v0.1.0`; the tag follows this change.

## 2026-12-16

- Added `Filter` and `List` for a staff page of the whole trail (zaynpay's
  `/admin/audit` filters by person, merchant, kind of record, record id and
  date range, which `BySubject` and `ByActor` can't). Additive, recorded as
  interface amendment 1 with the defaults taken. `BySubject` and `ByActor`
  now share `List`'s query builder; their queries are unchanged. Tested
  against PostgreSQL 16. Written by Claude: a cross-model review is owed
  before it merges.
- Reviewed by `mai-code-2-flash` through Copilot: no blocking findings (Claude
  also read the diff). Dated for release; `v0.2.0` is tagged on
  the merge.

## 2026-12-16: declared names (v0.3.0, in review)

- Actions, kinds of actor and types of record are typed values declared
  once (interface amendment 2, breaking), after epistemer's rule that neozp
  has no magic strings. Defaults are listed in the amendment. Stacked on
  the `Filter` and `List` branch, so it is tagged `v0.3.0` after `v0.2.0`.
  The tests declare the toy shop's names once; tested against PostgreSQL
  16. Written by Claude: a cross-model review is owed before it merges.

## 2026-12-16: project skills for Claude and Gemini (docs and CI only)

- **Asked by you:** "Add skills to the repos" (2026-12-16): the neozp skills
  lived only in `~/.claude/skills` on one computer, so cloud sessions and agy
  never loaded them.
- **Landed:** `.claude/skills/audit/SKILL.md`, written for v0.2.0 (with
  `Filter` and `List`), plus neozp's design rules (`.claude/skills/neozp/`,
  vendored from epistemer/neozp); identical copies in `.agents/skills/` for
  agy; `AGENTS.md` with a Skills section, which `CLAUDE.md` and
  `GEMINI.md` import; a `Skills` CI job running neozp's `tools/agents/check`
  (copies identical, the skill changed with the API, release tags listed).
- **Next:** update the skill in the same pull request as any public API
  change.

## 2026-12-22: the review of declared names (amendment 3)

- Reviewed by Gemini Neon (High), the cross-model review amendment 2 waited
  for. Fixed, each with a test that failed first: `Record` took names nobody
  declares; an unchecked `Lookup` widened `List` to the whole trail; `ByActor`
  and `BySubject` took an actor or subject with no kind or type; the tests
  panicked on a second run in one process. The missing tests it listed are
  added (old rows read back, JSON, the length limit, sorting, `-race`).
- The fixes are Claude's, so they need a Gemini look before the merge; then
  the `v0.3.0` tag. Tested against PostgreSQL 16.
- The skill is updated for `v0.3.0` after its pull request (#4) merged:
  declared values in place of the app's own named strings.
- Neon read the skill and found gaps, now filled: `Lookup`'s `ok` is false for
  a blank filter too, revoking rights holds only against a role that doesn't
  own the table, and the examples dropped errors an agent would copy. Nothing
  but a cross-model look checks a skill's sentences.

### Postmortem

1. **`Record` wrote undeclared names.** *How it got in:* amendment 2 took a
   typed value as proof that its name was declared, and dropped the check of
   the text, while the same change let reading build that type from any stored
   name. *Why nothing caught it:* every test read back only lines it had
   written with declared names. *What catches it now:*
   `TestLinesWithUndeclaredNames` inserts an old line with SQL, reads it and
   writes each of its names back.
2. **A misspelled filter showed the whole trail.** *How it got in:* the zero
   value meant two things, "left unset" to `List` and "not found" from
   `Lookup`. The amendment stated both rules and never put them together.
   *Why nothing caught it:* `Lookup`'s miss was tested alone, not passed on to
   `List`. *What catches it now:* `TestUnknownNamesDontWidenList`.
3. **The tests panicked with `-count=2`.** *How it got in:* the tests declared
   names in their bodies, against the package's own rule to declare at package
   level. *Why nothing caught it:* CI ran each test once per process. *What
   catches it now:* CI runs them twice.

## 2026-12-22: declared fields (v0.4.0)

- epistemer approved issue #6: the fields of a change are declared, typed
  values (`DeclareField`, `DeclarePersonal`, `Field.Is`, `Detail`), and
  `WithPersonal` takes only the key. Breaking; interface amendment 4 lists the
  defaults taken, and the changelog how to change an app's code.
- What it removes, all by that approval: the `map[string]string` of `Before`
  and `After`, and `WithPersonal`'s field names with its refusal of an empty
  list.
- Nothing stored changes: the tests hold the bytes that v0.3.0 itself gave the
  database for one record, and compare a new line's columns with a line put in
  as v0.3.0 wrote it, on PostgreSQL 16.
- Declarations are one set per process, so an app that declares no personal
  field is tested in a test binary of its own, `internal/keyless`.
- Open, for epistemer: `Detail` has no `MarshalJSON`, so a `Line` encoded to
  JSON gives `{}` for each detail.
- Written by Claude, reviewed by Gemini Neon (below). The `v0.4.0` tag follows
  the merge.

### Postmortem

A personal field with a misspelled name would be stored in the clear. *How it got
in:* the locked interface named a personal field in two places, the map's key
and `WithPersonal`, as strings that nothing compared. Amendment 2 typed three
of the trail's names, and left this one to a note in the skill that asked each
app to type it. *Why nothing caught it:* the tests spelled each name right, and
a name that matches nothing in `WithPersonal` looks like any plain field.
*What catches it now:* the compiler, since the declaration is the only place
the name is written, and `New`, which refuses a trail with no key while a
personal field is declared.

**Gemini Neon's review** (at 70a7d20) was clean but for one low finding, fixed:
`WithPersonal` took a key id with a NUL byte or bad UTF-8. The strings of a
record were checked already and the key id wasn't, because it comes from
the app's settings and not from a record; nobody asked what else ends up in the
stored text. It is checked where it is given now. The ids, the reason, the
names and the values are the only other texts that are stored, and each has its
check.

## 2026-12-23: details from an app's own query (v0.5.0)

- Added `StoredDetails` and `Detail.Personal` (interface amendment 5,
  additive). Found by the first app on v0.4.0: its history pages read the trail
  through a view, to sort and search it, and had no way to the typed values.
  Amendment 4's tests read lines only through `BySubject`, `ByActor` and `List`.
- Tested against PostgreSQL 16. Written by Claude: a cross-model review is owed
  before it merges.

## 2026-12-25: a text that can't be stored is the typist's mistake

- The error of a NUL byte, or of bytes that aren't UTF-8, in a reason, an id, a
  detail or a filter has a kind now, "invalid". Found by ZaynPay.

### Postmortem

A form whose reason only the trail keeps answered 500 for a reason with a NUL
byte in it, and nothing was changed. *How it got in:* `Record` was made to refuse
such a string so that the caller's transaction isn't aborted, and its error was
written like those of the app's own mistakes, which rightly are the server's
fault. *Why nothing caught it:* the tests ask that the error is there and holds
no text, and this package doesn't use `errors`, so nothing here said that kinds
exist. *What catches it now:* `TestATextThatCantBeStoredIsInvalid`, for each
place that takes a text.
