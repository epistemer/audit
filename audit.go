// Package audit keeps an app's audit trail: who did what to which record,
// when and why, with the values before and after.
//
// A line is written in the app's own PostgreSQL transaction, so it commits
// with the change it describes: a change that rolls back leaves no line, and
// one that commits always has one. The trail can only be added to: the
// package has no way to change or remove a line, and Schema's triggers
// refuse one.
//
// A field that holds personal data (DeclarePersonal) is kept out of the trail
// in the clear: it is stored as a keyed hash (WithPersonal), so the trail can
// be kept for longer than the personal data it mentions.
//
// The actions, the kinds of actor, the types of record and the fields of a
// change are declared once, so a misspelled one is a compile error, and so is
// a value of the wrong type in a field:
//
//	var (
//		Staff       = audit.DeclareActorKind("staff")
//		Order       = audit.DeclareSubjectType("order")
//		OrderCancel = audit.DeclareAction("order.cancel")
//		State       = audit.DeclareField("state", OrderState.Text, ParseOrderState)
//		Phone       = audit.DeclarePersonal("phone")
//	)
//
//	trail, err := audit.New(audit.WithPersonal("k1", key))
//	…
//	err = trail.Record(ctx, tx, audit.Record{
//		Actor:   Staff.Of("42"),
//		Action:  OrderCancel,
//		Subject: Order.Of("7"),
//		Before:  []audit.Detail{State.Is(Paid)},
//		After:   []audit.Detail{State.Is(Cancelled)},
//		Reason:  "asked by the customer",
//	})
//
// Other packages that change records in the app's transaction (a second
// approval, a change of power) declare a recorder of their own; the app
// writes their events here, in the same transaction (neozp ADR 0003).
package audit

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

// Actor is who did something: its declared kind, such as staff, a customer,
// a job or the system, and its id within that kind. An actor with no id of
// its own, such as the system, leaves ID empty. ActorKind.Of makes one.
type Actor struct {
	Kind ActorKind
	ID   string
}

// Subject is the record something was done to: its declared type, such as
// an order, and its id. A subject that is the whole app, such as a global
// setting, leaves ID empty. SubjectType.Of makes one.
type Subject struct {
	Type SubjectType
	ID   string
}

// Record is what an app writes: one thing done to one subject.
//
// Before and After are the few fields that changed, each made by its declared
// Field's Is and given once; their order isn't kept. Either may be nil: nil
// Before for a record created, nil After for one removed, both nil for an act
// that changes no field (a record opened by staff). Action, the ids and
// Reason are stored in the clear: put no personal data in them.
type Record struct {
	Actor   Actor
	Action  Action // declared with DeclareAction
	Subject Subject
	Before  []Detail
	After   []Detail
	Reason  string
}

// Line is a Record as the trail keeps it. Before and After are sorted by the
// fields' names, and personal fields hold their hash.
type Line struct {
	ID int64 // grows with each line written
	At time.Time
	Record
}

// Trail writes and reads the trail. It holds no connection: each call takes
// the transaction or the pool it runs on. It is safe for concurrent use.
type Trail struct {
	now   func() time.Time
	keyID string
	key   []byte
}

// Option configures New.
type Option func(*Trail) error

// New returns a Trail. It refuses to make one without WithPersonal while a
// personal field is declared, so make the trail when the app starts, after
// the package-level declarations. Record refuses a personal field declared
// later than a trail with no key.
func New(opts ...Option) (*Trail, error) {
	t := &Trail{}
	for _, o := range opts {
		if err := o(t); err != nil {
			return nil, err
		}
	}
	if names := personalFields(); t.key == nil && len(names) > 0 {
		return nil, fmt.Errorf("audit: New needs WithPersonal: declared personal: %s", strings.Join(names, ", "))
	}
	return t, nil
}

// WithClock makes each line's time now(). Without it a line takes the time
// its transaction started, as PostgreSQL's now() gives it.
func WithClock(now func() time.Time) Option {
	return func(t *Trail) error {
		if now == nil {
			return errors.New("audit: WithClock needs a clock")
		}
		t.now = now
		return nil
	}
}

// WithPersonal gives the key for the fields declared with DeclarePersonal.
// Their values are stored as an HMAC-SHA-256 of the value under key, never in
// the clear, written as keyID, a colon and the MAC in unpadded base64url.
// Equal values give equal hashes, so a value can still be found (Hash), and
// once the key is destroyed no hash can be tied to a value again.
//
// key is at least 32 bytes, such as a cfgx Secret. keyID names it in each
// hash, so a later key can be told apart from this one; it is not empty and
// holds no colon, no NUL and only valid UTF-8. The key is never logged or stored.
//
// New refuses a second WithPersonal. It takes one while no personal field is
// declared: Hash then still finds what an older release stored.
func WithPersonal(keyID string, key []byte) Option {
	return func(t *Trail) error {
		switch {
		case t.key != nil:
			return errors.New("audit: WithPersonal given twice; a trail has one key")
		case keyID == "" || strings.Contains(keyID, ":"):
			return fmt.Errorf("audit: key id %q is empty or holds a colon", keyID)
		case len(key) < 32:
			return errors.New("audit: the personal-data key is shorter than 32 bytes")
		}
		// It is part of every hash, so it reaches PostgreSQL after Record has
		// checked the values.
		if err := storable("key id", keyID); err != nil {
			return fmt.Errorf("audit: %w", err)
		}
		t.keyID, t.key = keyID, append([]byte(nil), key...)
		return nil
	}
}

// ErrNoKey is Hash's error on a Trail made without WithPersonal.
var ErrNoKey = errors.New("audit: no personal-data key (WithPersonal)")

// Hash returns what a personal field holding value is stored as, so lines
// that mention a value can be found.
func (t *Trail) Hash(value string) (string, error) {
	if t.key == nil {
		return "", ErrNoKey
	}
	m := hmac.New(sha256.New, t.key)
	m.Write([]byte(value))
	return t.keyID + ":" + base64.RawURLEncoding.EncodeToString(m.Sum(nil)), nil
}

// Record adds r to the trail in tx, the transaction that makes the change r
// describes. It refuses a record whose actor kind, action or subject type is
// missing or isn't declared in this process (one copied from a Line that an
// older release wrote, say); one with a Detail that no declared field made, or
// with the same field twice in Before or twice in After; and one with a string
// that isn't valid UTF-8 or holds a NUL byte, which PostgreSQL can't store. It
// refuses before it touches tx, and no error holds a field's text. The error of
// such a string has the Kind "invalid", which github.com/epistemer/errors reads:
// whoever typed it is asked for another. The others are the app's own mistakes.
//
// A personal Detail read from the trail holds its hash, not its value, so
// recording it again hashes the hash: give Is the value instead.
func (t *Trail) Record(ctx context.Context, tx pgx.Tx, r Record) error {
	switch {
	case r.Actor.Kind.IsZero():
		return errors.New("audit: a record needs an actor kind")
	case r.Action.IsZero():
		return errors.New("audit: a record needs an action")
	case r.Subject.Type.IsZero():
		return errors.New("audit: a record needs a subject type")
	case !actorKinds.has(r.Actor.Kind.name):
		return fmt.Errorf("audit: actor kind %q isn't declared", r.Actor.Kind.name)
	case !actions.has(r.Action.name):
		return fmt.Errorf("audit: action %q isn't declared", r.Action.name)
	case !subjectTypes.has(r.Subject.Type.name):
		return fmt.Errorf("audit: subject type %q isn't declared", r.Subject.Type.name)
	}
	if err := r.storable(); err != nil {
		return fmt.Errorf("audit: record %s: %w", r.Action, err)
	}
	before, err := t.encode("Before", r.Before)
	if err != nil {
		return fmt.Errorf("audit: record %s: %w", r.Action, err)
	}
	after, err := t.encode("After", r.After)
	if err != nil {
		return fmt.Errorf("audit: record %s: %w", r.Action, err)
	}
	var at any
	if t.now != nil {
		at = t.now()
	}
	_, err = tx.Exec(ctx, `insert into audit_trail
		(at, actor_kind, actor_id, action, subject_type, subject_id, before, after, reason)
		values (coalesce($1::timestamptz, now()), $2, $3, $4, $5, $6, $7, $8, $9)`,
		at, r.Actor.Kind.name, r.Actor.ID, r.Action.name, r.Subject.Type.name, r.Subject.ID, before, after, r.Reason)
	if err != nil {
		return fmt.Errorf("audit: record %s: %w", r.Action, err)
	}
	return nil
}

// storable refuses a string PostgreSQL can't store as given.
func (r Record) storable() error {
	for what, s := range map[string]string{
		"the actor id": r.Actor.ID, "the subject id": r.Subject.ID, "the reason": r.Reason,
	} {
		if err := storable(what, s); err != nil {
			return err
		}
	}
	return nil
}

// storable refuses an s PostgreSQL can't store as given: one that isn't
// valid UTF-8 (JSON would replace its bytes without a word) or holds a NUL
// (text refuses it and the caller's transaction would abort). Its error names
// what s is and never quotes it.
func storable(what, s string) error {
	switch {
	case !utf8.ValidString(s):
		return badText(what + " isn't valid UTF-8")
	case strings.IndexByte(s, 0) >= 0:
		return badText(what + " holds a NUL byte")
	}
	return nil
}

// badText says that a text can't be stored. The text comes from whoever asks for
// the change, such as a reason typed in a form, and not from the app.
type badText string

func (e badText) Error() string { return string(e) }

// Kind is the kind that github.com/epistemer/errors reads: the input is wrong,
// and nothing is wrong with the server.
func (badText) Kind() string { return "invalid" }

// Querier runs a query: a pgx.Tx, a *pgxpool.Pool or a *pgx.Conn.
type Querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// Page asks for lines, newest first. Before is the id the page starts
// below; zero starts at the newest line. Limit is at most 500; zero is 50.
//
// Ids come from an identity column, so a transaction that took an id and
// commits after a page was read can add a line below that page's start: a
// reader that pages while lines are being written may miss it. A line is
// never lost from the table, only from that walk through it.
type Page struct {
	Before int64
	Limit  int
}

// BySubject returns a page of the lines about s, newest first, and the page
// after it, or nil when there is none. It refuses a subject with no type.
func (t *Trail) BySubject(ctx context.Context, q Querier, s Subject, p Page) ([]Line, *Page, error) {
	if s.Type.IsZero() {
		return nil, nil, errors.New("audit: BySubject needs a subject type")
	}
	return t.page(ctx, q, []string{"subject_type = $%d", "subject_id = $%d"}, []any{s.Type.name, s.ID}, p)
}

// ByActor returns a page of the lines written for a, newest first, and the
// page after it, or nil when there is none. It refuses an actor with no kind.
func (t *Trail) ByActor(ctx context.Context, q Querier, a Actor, p Page) ([]Line, *Page, error) {
	if a.Kind.IsZero() {
		return nil, nil, errors.New("audit: ByActor needs an actor kind")
	}
	return t.page(ctx, q, []string{"actor_kind = $%d", "actor_id = $%d"}, []any{a.Kind.name, a.ID}, p)
}

// Filter narrows List. Each field left at its zero value matches every line,
// and the fields that are set must all match.
//
// Actor and Subject match by kind (or type) alone when ID is empty, so
// Actor{Kind: Staff} matches every staff member's lines, and by both when
// ID is set. To read only the lines of an actor or subject with no id, such
// as the system, use ByActor or BySubject. An ID without its Kind or Type is
// refused.
//
// A Kind, Type or Action that Lookup gave for a name not declared is refused:
// it isn't a field left unset. One read from a Line filters as any other,
// whether or not this process declares it.
//
// Action matches one action exactly. From and Until bound each line's At:
// From is included and Until is not, so a day is [midnight, next midnight).
// Until before From is refused.
type Filter struct {
	Actor   Actor
	Subject Subject
	Action  Action
	From    time.Time
	Until   time.Time
}

// List returns a page of the lines that match f, newest first, and the page
// after it, or nil when there is none. A zero Filter lists the whole trail.
// Pass the same Filter with each next page.
//
// Pages are ordered by ID, as BySubject's are, not by At: a line's time is
// its transaction's start (or WithClock's), so two lines can be in a
// different order by At than by ID.
//
// It refuses a filter with a string that isn't valid UTF-8 or holds a NUL
// byte before it touches q, so a refused filter leaves the caller's
// transaction usable.
func (t *Trail) List(ctx context.Context, q Querier, f Filter, p Page) ([]Line, *Page, error) {
	var where []string
	var args []any
	add := func(cond string, arg any) {
		where = append(where, cond)
		args = append(args, arg)
	}
	switch {
	case f.Actor.Kind.unknown:
		return nil, nil, errors.New("audit: a filter's actor kind isn't declared")
	case f.Subject.Type.unknown:
		return nil, nil, errors.New("audit: a filter's subject type isn't declared")
	case f.Action.unknown:
		return nil, nil, errors.New("audit: a filter's action isn't declared")
	case f.Actor.ID != "" && f.Actor.Kind.IsZero():
		return nil, nil, errors.New("audit: a filter's actor id needs its kind")
	case f.Subject.ID != "" && f.Subject.Type.IsZero():
		return nil, nil, errors.New("audit: a filter's subject id needs its type")
	case !f.From.IsZero() && !f.Until.IsZero() && f.Until.Before(f.From):
		return nil, nil, errors.New("audit: a filter's time range ends before it starts")
	}
	for what, s := range map[string]string{
		"actor id": f.Actor.ID, "subject id": f.Subject.ID,
	} {
		if err := storable(what, s); err != nil {
			return nil, nil, fmt.Errorf("audit: a filter's %w", err)
		}
	}
	if !f.Actor.Kind.IsZero() {
		add("actor_kind = $%d", f.Actor.Kind.name)
		if f.Actor.ID != "" {
			add("actor_id = $%d", f.Actor.ID)
		}
	}
	if !f.Subject.Type.IsZero() {
		add("subject_type = $%d", f.Subject.Type.name)
		if f.Subject.ID != "" {
			add("subject_id = $%d", f.Subject.ID)
		}
	}
	if !f.Action.IsZero() {
		add("action = $%d", f.Action.name)
	}
	if !f.From.IsZero() {
		add("at >= $%d", f.From)
	}
	if !f.Until.IsZero() {
		add("at < $%d", f.Until)
	}
	return t.page(ctx, q, where, args, p)
}

const maxLimit = 500

// page reads a page of the lines that match every condition of where. Each
// condition holds one $%d, numbered in order with args.
func (t *Trail) page(ctx context.Context, q Querier, where []string, args []any, p Page) ([]Line, *Page, error) {
	limit := p.Limit
	switch {
	case limit <= 0:
		limit = 50
	case limit > maxLimit:
		limit = maxLimit
	}
	before := p.Before
	if before <= 0 {
		before = 1<<63 - 1
	}
	conds := make([]string, 0, len(where)+1)
	for i, c := range where {
		conds = append(conds, fmt.Sprintf(c, i+1))
	}
	conds = append(conds, fmt.Sprintf("id < $%d", len(args)+1))
	args = append(args, before, limit+1)
	rows, err := q.Query(ctx, `select id, at, actor_kind, actor_id, action, subject_type, subject_id,
		before, after, reason from audit_trail
		where `+strings.Join(conds, " and ")+fmt.Sprintf(` order by id desc limit $%d`, len(args)), args...)
	if err != nil {
		return nil, nil, fmt.Errorf("audit: read: %w", err)
	}
	lines, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Line, error) {
		var l Line
		var before, after map[string]string
		err := row.Scan(&l.ID, &l.At, &l.Actor.Kind.name, &l.Actor.ID, &l.Action.name,
			&l.Subject.Type.name, &l.Subject.ID, &before, &after, &l.Reason)
		l.Before, l.After = decode(before), decode(after)
		return l, err
	})
	if err != nil {
		return nil, nil, fmt.Errorf("audit: read: %w", err)
	}
	if len(lines) <= limit {
		return lines, nil, nil
	}
	lines = lines[:limit]
	return lines, &Page{Before: lines[limit-1].ID, Limit: limit}, nil
}
