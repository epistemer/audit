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

## 2026-12-16: project skills for Claude and Gemini (docs and CI only)

- **Asked by you:** "Add skills to the repos" (2026-12-16): the neozp skills
  lived only in `~/.claude/skills` on one computer, so cloud sessions and agy
  never loaded them.
- **Landed:** `.claude/skills/audit/SKILL.md`, brought up to this repository's
  current release, plus neozp's design rules (`.claude/skills/neozp/`,
  vendored from epistemer/neozp); identical copies in `.agents/skills/` for
  agy; `GEMINI.md`; a Skills section in `CLAUDE.md`; a `Skills` CI job that
  fails when the copies differ.
- **Next:** update the skill in the same pull request as any public API
  change.
