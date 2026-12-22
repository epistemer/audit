package audit

import (
	"fmt"
	"slices"
	"sync"
)

// Action is something done to a record, such as "order.ship". An app
// declares each of its actions once, as a package-level variable, and uses
// that value everywhere, so a misspelled action is a compile error rather
// than a line no filter finds:
//
//	var OrderShip = audit.DeclareAction("order.ship")
//
// The zero Action is no action: Record refuses it and Filter ignores it.
type Action struct {
	name    string
	unknown bool // LookupAction's for a name not declared: List refuses it
}

// ActorKind is a kind of actor, such as "staff", "customer" or "system".
// Declare each once with DeclareActorKind; Of gives one actor of the kind.
type ActorKind struct {
	name    string
	unknown bool // as Action's
}

// SubjectType is a type of record, such as "order". Declare each once with
// DeclareSubjectType; Of gives one record of the type.
type SubjectType struct {
	name    string
	unknown bool // as Action's
}

var (
	actions      = registry[struct{}]{what: "action"}
	actorKinds   = registry[struct{}]{what: "actor kind"}
	subjectTypes = registry[struct{}]{what: "subject type"}
)

// DeclareAction declares an action and returns it. A name is 1 to 64 bytes
// of lower-case letters, digits and the separators . _ -, starting with a
// letter. DeclareAction panics on a name that isn't, or on a name already
// declared: both are mistakes in the app's code, found when it starts.
func DeclareAction(name string) Action { return Action{name: actions.declare(name, struct{}{})} }

// DeclareActorKind declares a kind of actor. Its names and panics are
// DeclareAction's.
func DeclareActorKind(name string) ActorKind {
	return ActorKind{name: actorKinds.declare(name, struct{}{})}
}

// DeclareSubjectType declares a type of record. Its names and panics are
// DeclareAction's.
func DeclareSubjectType(name string) SubjectType {
	return SubjectType{name: subjectTypes.declare(name, struct{}{})}
}

// Actions returns every declared action, sorted by name: for a staff page's
// filter, say.
func Actions() []Action { return wrap(actions.all(), func(n string) Action { return Action{name: n} }) }

// ActorKinds returns every declared kind of actor, sorted by name.
func ActorKinds() []ActorKind {
	return wrap(actorKinds.all(), func(n string) ActorKind { return ActorKind{name: n} })
}

// SubjectTypes returns every declared type of record, sorted by name.
func SubjectTypes() []SubjectType {
	return wrap(subjectTypes.all(), func(n string) SubjectType { return SubjectType{name: n} })
}

// LookupAction returns the declared action with that name: for a filter
// that comes from a query string, say. It reports false for a name not
// declared in this process, with an Action that is zero (IsZero) but that
// List refuses, so a misspelled filter is an error and never the whole
// trail. An empty name, a filter left blank, gives the zero Action, which
// List ignores.
func LookupAction(name string) (Action, bool) {
	if !actions.has(name) {
		return Action{unknown: name != ""}, false
	}
	return Action{name: name}, true
}

// LookupActorKind returns the declared kind of actor with that name, or,
// as LookupAction does, one that List refuses.
func LookupActorKind(name string) (ActorKind, bool) {
	if !actorKinds.has(name) {
		return ActorKind{unknown: name != ""}, false
	}
	return ActorKind{name: name}, true
}

// LookupSubjectType returns the declared type of record with that name, or,
// as LookupAction does, one that List refuses.
func LookupSubjectType(name string) (SubjectType, bool) {
	if !subjectTypes.has(name) {
		return SubjectType{unknown: name != ""}, false
	}
	return SubjectType{name: name}, true
}

// Of is the actor of this kind with that id. An actor with no id of its
// own, such as the system, passes "".
func (k ActorKind) Of(id string) Actor { return Actor{Kind: k, ID: id} }

// Of is the record of this type with that id. A subject that is the whole
// app, such as a global setting, passes "".
func (t SubjectType) Of(id string) Subject { return Subject{Type: t, ID: id} }

// Name is the action's name as the trail stores it. A Line read from the
// trail can hold a name this process doesn't declare (one an older release
// wrote, say); Name still gives it.
func (a Action) Name() string { return a.name }

// Name is the kind's name as the trail stores it.
func (k ActorKind) Name() string { return k.name }

// Name is the type's name as the trail stores it.
func (t SubjectType) Name() string { return t.name }

func (a Action) String() string      { return a.name }
func (k ActorKind) String() string   { return k.name }
func (t SubjectType) String() string { return t.name }

// IsZero reports whether a names no action: the zero Action, or Lookup's
// for a name not declared.
func (a Action) IsZero() bool { return a.name == "" }

// IsZero reports whether k names no kind.
func (k ActorKind) IsZero() bool { return k.name == "" }

// IsZero reports whether t names no type.
func (t SubjectType) IsZero() bool { return t.name == "" }

// MarshalText gives the name, so an Actor, a Subject or an Action encodes to
// JSON as the trail holds it. There is no UnmarshalText: a name from outside
// the app's code becomes a value only through Lookup, which checks that it is
// declared.
func (a Action) MarshalText() ([]byte, error)      { return []byte(a.name), nil }
func (k ActorKind) MarshalText() ([]byte, error)   { return []byte(k.name), nil }
func (t SubjectType) MarshalText() ([]byte, error) { return []byte(t.name), nil }

// registry is the set of names declared for one of the three types or for
// the fields, each with what its declaration says of it.
type registry[D any] struct {
	what string
	mu   sync.RWMutex
	m    map[string]D
}

func (r *registry[D]) declare(name string, d D) string {
	if err := validName(name); err != nil {
		panic(fmt.Sprintf("audit: Declare %s %q: %v", r.what, name, err))
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.m[name]; ok {
		panic(fmt.Sprintf("audit: %s %q is declared twice", r.what, name))
	}
	if r.m == nil {
		r.m = map[string]D{}
	}
	r.m[name] = d
	return name
}

func (r *registry[D]) has(name string) bool {
	_, ok := r.get(name)
	return ok
}

func (r *registry[D]) get(name string) (D, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	d, ok := r.m[name]
	return d, ok
}

func (r *registry[D]) all() []string {
	r.mu.RLock()
	names := make([]string, 0, len(r.m))
	for n := range r.m {
		names = append(names, n)
	}
	r.mu.RUnlock()
	slices.Sort(names)
	return names
}

func wrap[T any](names []string, f func(string) T) []T {
	out := make([]T, len(names))
	for i, n := range names {
		out[i] = f(n)
	}
	return out
}

const maxName = 64

func validName(s string) error {
	if len(s) == 0 || len(s) > maxName {
		return fmt.Errorf("%d bytes, want 1 to %d", len(s), maxName)
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z':
		case i > 0 && (c >= '0' && c <= '9' || c == '.' || c == '_' || c == '-'):
		default:
			return fmt.Errorf("byte %d is %q; want a-z first, then a-z, 0-9, . _ -", i, c)
		}
	}
	return nil
}
