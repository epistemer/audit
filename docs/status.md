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

