# audit

neozp's audit trail, written in the app's PostgreSQL transaction.

- Read [docs/interface.md](docs/interface.md) and the newest entry of
  [docs/status.md](docs/status.md). The design is neozp ADR 0003.
- Additive API (a new function, option or field that changes nothing an app
  already uses) is this package's call, recorded in interface §3; epistemer
  can overturn it (neozp D19). Breaking changes and the lock are epistemer's.
- Never weaken a guarantee of interface §2 without a test that fails first.
  Never log or store a personal-data key, and never store a personal field
  in the clear.
- This repository is public: examples and tests use a toy shop, never an
  app's private names.
- Every working session adds an entry to docs/status.md.

## Skills

- This package's skill is `audit` and neozp's design rules are the `neozp` skill: `.claude/skills/<name>/SKILL.md` for Claude Code, with identical copies at `.agents/skills/<name>/SKILL.md` for Gemini and agy. Read both before you write or review code here.
- Update this package's skill in the same pull request as any exported API change, in both copies, and add each new release tag to its line "Release tags this skill is written for:". CI fails otherwise (neozp's `tools/agents/check`); before pushing a tag, run `<neozp checkout>/tools/agents/check -release <tag> .` from this repository.
- `.claude/skills/neozp/`, `.agents/skills/neozp/` and `.agents/rules/neozp.md` are vendored from epistemer/neozp with its `tools/skills/sync`: change them there.

@.agents/rules/neozp.md
