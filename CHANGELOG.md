# Changelog

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and versions follow [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.5.1] - 2026-12-27

### Changed
- The error of a text that PostgreSQL can't store (a NUL byte, or bytes that
  aren't UTF-8), in a `Record` or a `Filter`, has the kind "invalid" that
  `github.com/epistemer/errors` reads. An app that answers by the kind of an
  error gives 400 for a reason typed with such a byte, where it gave 500. No
  exported name is new, and the package needs no new module.

## [0.5.0] - 2026-12-23

Additive: nothing to change in an app.

### Added
- `StoredDetails` gives the details of a line that the app read with its own
  query, such as a view, with the `Value` that each declaration reads
  (interface amendment 5).
- `Detail.Personal` says that a detail is of a personal field, so a page can
  show that it changed and not its hash.

## [0.4.0] - 2026-12-22

It changes how a record's fields are written.

### Changed (breaking)
- `Record.Before` and `Record.After` are `[]Detail`, not `map[string]string`,
  and each `Detail` is made by a field declared once with `DeclareField` or
  `DeclarePersonal`. A misspelled field, or an amount where a state belongs,
  is a compile error (interface amendment 4, issue #6). `Schema`, the names
  and the stored text are unchanged: no migration, and old lines read as
  before.
- `WithPersonal(keyID, key)` takes no field names: the personal fields are the
  ones declared with `DeclarePersonal`. `New` refuses to make a trail without
  it while one is declared.
- `Record` refuses a `Detail` that no declared field made, a field this process
  doesn't declare, and one field twice in `Before` or twice in `After`.
- A `Line`'s `Before` and `After` are sorted by name. They no longer encode to
  JSON: a `Detail` encodes as `{}`, so build an API's answer from its `Name`
  and `Text`.

### Added
- `Field[T]`, `DeclareField`, `DeclarePersonal`, `Field.Is`, and `Detail` with
  `Name`, `Text` and `Value`: a page switches on the type of `Value` to show an
  amount as an amount. A `Detail` prints without a personal field's value.

### Fixed
- `WithPersonal` refuses a key id that holds a NUL byte or isn't valid UTF-8.
  It is part of every stored hash and nothing checked it, so a NUL aborted the
  app's transaction, and a hash with bad UTF-8 was stored as one that `Hash`
  never gives.

### How to change your code
1. List every key you put in `Before` and `After`, and declare each once at
   package level: `Price = audit.DeclareField("price", Cents.Text, ParseCents)`.
   Keep the name and the text exactly as they are stored today, so old lines
   read back as values. A key that isn't `a-z`, `0-9`, `.`, `_`, `-` starting
   with a letter can't be declared: its old lines still read, as text, and new
   lines need a new name.
2. **Declare each name your `WithPersonal` listed with `DeclarePersonal`**, and
   drop the names from `WithPersonal`. Check this list by hand: a personal
   field declared with `DeclareField` is stored in the clear.
3. Replace `After: map[string]string{"price": p.Text()}` with
   `After: []audit.Detail{Price.Is(p)}`.
4. Where a page or a test read `line.After["price"]`, go through the details
   and use `Name`, `Text` and `Value`.

## [0.3.0] - 2026-12-22

### Changed (breaking)
- `Record.Action` and `Filter.Action` are now `Action`, `Actor.Kind` is
  `ActorKind` and `Subject.Type` is `SubjectType`: declared once with
  `DeclareAction`, `DeclareActorKind` and `DeclareSubjectType`, so a
  misspelled one is a compile error (interface amendment 2). Replace
  `audit.Actor{Kind: "staff", ID: id}` with `Staff.Of(id)` and
  `Action: "order.cancel"` with `Action: OrderCancel`, where `Staff` and
  `OrderCancel` are package-level declarations. The stored text and
  `Schema` are unchanged.
- `Record` refuses an actor kind, action or subject type that this process
  doesn't declare, so a name an older release wrote, read back in a `Line`,
  can't be written into a new line. `ByActor` refuses an actor with no kind
  and `BySubject` a subject with no type (interface amendment 3).

### Added
- `Actions`, `ActorKinds`, `SubjectTypes` and `LookupAction`,
  `LookupActorKind`, `LookupSubjectType`: the declared names at runtime. What
  `Lookup` gives for a name that isn't declared is refused by `List`, so an
  unchecked `false` is an error and never the whole trail.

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

[Unreleased]: https://github.com/epistemer/audit/compare/v0.5.1...HEAD
[0.5.1]: https://github.com/epistemer/audit/compare/v0.5.0...v0.5.1
[0.5.0]: https://github.com/epistemer/audit/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/epistemer/audit/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/epistemer/audit/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/epistemer/audit/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/epistemer/audit/releases/tag/v0.1.0
