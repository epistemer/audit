package audit

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
)

// Field is a field of a record whose changes the trail keeps, such as an
// order's price, holding a T. Declare each once, as a package-level variable,
// with DeclareField or DeclarePersonal; Is gives it a value. A misspelled
// field, or a value of another type, is then a compile error:
//
//	var (
//		Price = audit.DeclareField("price", Cents.Text, ParseCents)
//		Phone = audit.DeclarePersonal("phone")
//	)
//
// The zero Field is no field: Record refuses what its Is gives.
type Field[T any] struct {
	name string
	text func(T) string // nil in the zero Field and for a personal field
}

// Detail is one field of a change, in Before or After: a declared field with
// its value (Field.Is), or one read from the trail.
//
// It prints as its name and text ("price:50000"), and a personal field's as
// its name alone ("phone:(personal)"), whatever the verb, so a Record in a log
// line shows no personal value. It encodes to JSON as an empty object: a page
// or an API that shows one takes its Name and its Text or Value.
type Detail struct {
	name  string
	text  string
	value any
	// personal is a personal field's text, in place of text and value. It is
	// behind a pointer because fmt calls no Format on a Detail in another
	// struct's unexported field: it prints a pointer there as its address.
	personal *string
}

// fieldDecl is what a field's declaration says of it.
type fieldDecl struct {
	parse    func(string) (any, error) // nil for a personal field
	personal bool
}

var fields = registry[fieldDecl]{what: "field"}

// DeclareField declares a field that holds a T: text is how the trail stores
// it, such as a decimal's exact digits, and parse reads that text back. Its
// names and panics are DeclareAction's, and it panics on a nil text or parse
// too. Fields and personal fields share one set of names.
//
// The stored text is permanent, so parse should keep reading each form that
// text ever wrote. A text it refuses fails no page: that Detail's Value is
// the text itself.
func DeclareField[T any](name string, text func(T) string, parse func(string) (T, error)) Field[T] {
	switch {
	case text == nil:
		panic(fmt.Sprintf("audit: Declare field %q: its text function is nil", name))
	case parse == nil:
		panic(fmt.Sprintf("audit: Declare field %q: its parse function is nil", name))
	}
	return Field[T]{name: fields.declare(name, fieldDecl{
		parse: func(s string) (any, error) { return parse(s) },
	}), text: text}
}

// DeclarePersonal declares a field that holds personal data, such as a phone
// number: Record stores only its keyed hash (WithPersonal), never the value.
// Its names and panics are DeclareAction's.
func DeclarePersonal(name string) Field[string] {
	return Field[string]{name: fields.declare(name, fieldDecl{personal: true})}
}

// Is is the field with the value v, for a Record's Before or After.
func (f Field[T]) Is(v T) Detail {
	if f.text == nil {
		// DeclarePersonal's, where T is string, or the zero Field, whose
		// empty name Record refuses.
		s, _ := any(v).(string)
		return Detail{name: f.name, personal: &s}
	}
	return Detail{name: f.name, text: f.text(v), value: v}
}

// Name is the field's name as the trail stores it. A Detail read from the
// trail can hold a name this process doesn't declare; Name still gives it.
func (d Detail) Name() string { return d.name }

// Text is the field's text as the trail stores it. A personal field's is its
// hash in a Detail read from the trail, but the value itself, in the clear,
// in one that Is has just made.
func (d Detail) Text() string {
	if d.personal != nil {
		return *d.personal
	}
	return d.text
}

// Value is the T that the field is declared with, for a page to show as what
// it is: an amount, a state's translated name. In a Detail read from the
// trail it is what the declaration's parse reads from the text. It is Text, a
// string, for a personal field, for a name this process doesn't declare, and
// for a text that parse refuses, such as a form an older release wrote.
func (d Detail) Value() any {
	if d.personal != nil {
		return *d.personal
	}
	return d.value
}

// Personal says whether the field is one that DeclarePersonal declared: read
// from the trail, its Text and Value are a hash, which a page has nothing to
// show of but that it changed.
func (d Detail) Personal() bool { return d.personal != nil }

// Format prints the name and the text, and never a personal field's text.
func (d Detail) Format(s fmt.State, verb rune) {
	text := d.text
	if d.personal != nil {
		text = "(personal)"
	}
	if verb == 'v' && s.Flag('#') {
		fmt.Fprintf(s, "audit.Detail{name:%q, text:%q}", d.name, text)
		return
	}
	fmt.Fprintf(s, fmt.FormatString(s, verb), d.name+":"+text)
}

// personalFields is the names of the declared personal fields, sorted.
func personalFields() []string {
	return slices.DeleteFunc(fields.all(), func(name string) bool {
		d, _ := fields.get(name)
		return !d.personal
	})
}

// encode is the JSON object of ds, name to text, with personal fields
// hashed, or nil for nil. Its errors never hold a field's text.
func (t *Trail) encode(side string, ds []Detail) ([]byte, error) {
	if ds == nil {
		return nil, nil
	}
	m := make(map[string]string, len(ds))
	for i, d := range ds {
		if d.name == "" {
			return nil, fmt.Errorf("%s[%d] is a Detail that no declared field made", side, i)
		}
		decl, ok := fields.get(d.name)
		if !ok {
			return nil, fmt.Errorf("%s's field %q isn't declared", side, d.name)
		}
		if _, ok := m[d.name]; ok {
			return nil, fmt.Errorf("%s gives the field %q twice", side, d.name)
		}
		text := d.Text()
		if err := storable(fmt.Sprintf("%s's field %q", side, d.name), text); err != nil {
			return nil, err
		}
		if decl.personal {
			h, err := t.Hash(text)
			if err != nil {
				return nil, fmt.Errorf("%s's field %q is personal: %w", side, d.name, err)
			}
			text = h
		}
		m[d.name] = text
	}
	return json.Marshal(m)
}

// StoredDetails is the before or the after of a line that the app read with a
// query of its own, such as a view that joins the trail with other tables: a
// JSON object of text, which decodes to a map[string]string. It gives what a
// Line has: Details sorted by name, each with the Value its declaration reads,
// and nil for nil. BySubject, ByActor and List need none of it.
func StoredDetails(stored map[string]string) []Detail { return decode(stored) }

// decode is the stored fields as Details sorted by name, or nil for nil.
func decode(m map[string]string) []Detail {
	if m == nil {
		return nil
	}
	ds := make([]Detail, 0, len(m))
	for _, name := range slices.Sorted(maps.Keys(m)) {
		text := m[name]
		decl, _ := fields.get(name)
		if decl.personal {
			ds = append(ds, Detail{name: name, personal: &text})
			continue
		}
		d := Detail{name: name, text: text, value: text}
		if decl.parse != nil {
			if v, err := decl.parse(text); err == nil {
				d.value = v
			}
		}
		ds = append(ds, d)
	}
	return ds
}
