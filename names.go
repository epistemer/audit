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
type Action struct{ name string }

// ActorKind is a kind of actor, such as "staff", "customer" or "system".
// Declare each once with DeclareActorKind; Of gives one actor of the kind.
type ActorKind struct{ name string }

// SubjectType is a type of record, such as "order". Declare each once with
// DeclareSubjectType; Of gives one record of the type.
type SubjectType struct{ name string }

var (
	actions      = registry{what: "action"}
	actorKinds   = registry{what: "actor kind"}
	subjectTypes = registry{what: "subject type"}
)

// DeclareAction declares an action and returns it. A name is 1 to 64 bytes
// of lower-case letters, digits and the separators . _ -, starting with a
// letter. DeclareAction panics on a name that isn't, or on a name already
// declared: both are mistakes in the app's code, found when it starts.
func DeclareAction(name string) Action { return Action{actions.declare(name)} }

// DeclareActorKind declares a kind of actor. Its names and panics are
// DeclareAction's.
func DeclareActorKind(name string) ActorKind { return ActorKind{actorKinds.declare(name)} }

// DeclareSubjectType declares a type of record. Its names and panics are
// DeclareAction's.
func DeclareSubjectType(name string) SubjectType {
	return SubjectType{subjectTypes.declare(name)}
}

// Actions returns every declared action, sorted by name: for a staff page's
// filter, say.
func Actions() []Action { return wrap(actions.all(), func(n string) Action { return Action{n} }) }

// ActorKinds returns every declared kind of actor, sorted by name.
func ActorKinds() []ActorKind {
	return wrap(actorKinds.all(), func(n string) ActorKind { return ActorKind{n} })
}

// SubjectTypes returns every declared type of record, sorted by name.
func SubjectTypes() []SubjectType {
	return wrap(subjectTypes.all(), func(n string) SubjectType { return SubjectType{n} })
}

// LookupAction returns the declared action with that name: for a filter
// that comes from a query string, say. It reports false for a name not
// declared in this process, with the zero Action.
func LookupAction(name string) (Action, bool) {
	if !actions.has(name) {
		return Action{}, false
	}
	return Action{name}, true
}

// LookupActorKind returns the declared kind of actor with that name.
func LookupActorKind(name string) (ActorKind, bool) {
	if !actorKinds.has(name) {
		return ActorKind{}, false
	}
	return ActorKind{name}, true
}

// LookupSubjectType returns the declared type of record with that name.
func LookupSubjectType(name string) (SubjectType, bool) {
	if !subjectTypes.has(name) {
		return SubjectType{}, false
	}
	return SubjectType{name}, true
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

// IsZero reports whether a is the zero Action.
func (a Action) IsZero() bool { return a.name == "" }

// IsZero reports whether k is the zero ActorKind.
func (k ActorKind) IsZero() bool { return k.name == "" }

// IsZero reports whether t is the zero SubjectType.
func (t SubjectType) IsZero() bool { return t.name == "" }

// MarshalText gives the name, so a Line encodes to JSON as the trail holds
// it. There is no UnmarshalText: a name from outside the app's code becomes
// a value only through Lookup, which checks that it is declared.
func (a Action) MarshalText() ([]byte, error)      { return []byte(a.name), nil }
func (k ActorKind) MarshalText() ([]byte, error)   { return []byte(k.name), nil }
func (t SubjectType) MarshalText() ([]byte, error) { return []byte(t.name), nil }

// registry is the set of names declared for one of the three types.
type registry struct {
	what string
	mu   sync.Mutex
	m    map[string]bool
}

func (r *registry) declare(name string) string {
	if err := validName(name); err != nil {
		panic(fmt.Sprintf("audit: Declare %s %q: %v", r.what, name, err))
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.m[name] {
		panic(fmt.Sprintf("audit: %s %q is declared twice", r.what, name))
	}
	if r.m == nil {
		r.m = map[string]bool{}
	}
	r.m[name] = true
	return name
}

func (r *registry) has(name string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.m[name]
}

func (r *registry) all() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	names := make([]string, 0, len(r.m))
	for n := range r.m {
		names = append(names, n)
	}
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
