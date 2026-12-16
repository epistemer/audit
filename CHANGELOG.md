# Changelog

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and versions follow [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.3.0] - 2026-12-16

### Changed (breaking)
- `Record.Action` and `Filter.Action` are now `Action`, `Actor.Kind` is
  `ActorKind` and `Subject.Type` is `SubjectType`: declared once with
  `DeclareAction`, `DeclareActorKind` and `DeclareSubjectType`, so a
  misspelled one is a compile error (interface amendment 2). Replace
  `audit.Actor{Kind: "staff", ID: id}` with `Staff.Of(id)` and
  `Action: "order.cancel"` with `Action: OrderCancel`, where `Staff` and
  `OrderCancel` are package-level declarations. The stored text and
  `Schema` are unchanged.

### Added
- `Actions`, `ActorKinds`, `SubjectTypes` and `LookupAction`,
  `LookupActorKind`, `LookupSubjectType`: the declared names at runtime.

## [0.2.0] - 2026-12-16

### Added
- `Filter` and `(*Trail).List`: a page of the lines that match an actor
  (or kind of actor), a subject (or type of subject), an action and a time
  range, newest first, for a staff page of the whole trail (interface
  amendment 1).

## [0.1.0] - 2026-12-14

### Added
- The audit trail: `Schema`, `Trail` with `Record`, `Hash`, `BySubject` and
  `ByActor`, and the options `WithClock` and `WithPersonal` (neozp ADR 0003).

[Unreleased]: https://github.com/epistemer/audit/compare/v0.3.0...HEAD
[0.3.0]: https://github.com/epistemer/audit/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/epistemer/audit/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/epistemer/audit/releases/tag/v0.1.0
