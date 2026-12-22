package audit_test

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/epistemer/audit"
)

// Declared at package level, as an app does, so the tests can run more than
// once in one process.
var (
	refund  = audit.DeclareAction("test.refund")
	courier = audit.DeclareActorKind("test.courier")
	parcel  = audit.DeclareSubjectType("test.parcel")

	// A name is separate for each of the four: the same word can be all.
	bothAction = audit.DeclareAction("test.both")
	bothKind   = audit.DeclareActorKind("test.both")
	bothType   = audit.DeclareSubjectType("test.both")

	bothField = audit.DeclareField("test.both", text, parseText)

	longest = audit.DeclareAction("t" + strings.Repeat("9", 61) + "_-")
)

func TestDeclareAndLookup(t *testing.T) {
	if refund.Name() != "test.refund" || refund.String() != "test.refund" || refund.IsZero() {
		t.Fatalf("declared action = %q", refund.Name())
	}
	got, ok := audit.LookupAction("test.refund")
	if !ok || got != refund {
		t.Fatalf("LookupAction = %v, %v", got, ok)
	}
	if got, ok := audit.LookupAction("test.refnud"); ok || !got.IsZero() {
		t.Fatalf("LookupAction of a misspelled name = %v, %v", got, ok)
	}
	if !slices.Contains(audit.Actions(), refund) {
		t.Fatalf("Actions() lacks %v", refund)
	}
	if all := names(audit.Actions()); !slices.IsSorted(all) {
		t.Errorf("Actions() not sorted: %v", all)
	}
	if all := names(audit.ActorKinds()); !slices.IsSorted(all) {
		t.Errorf("ActorKinds() not sorted: %v", all)
	}
	if all := names(audit.SubjectTypes()); !slices.IsSorted(all) {
		t.Errorf("SubjectTypes() not sorted: %v", all)
	}
	if len(longest.Name()) != 64 {
		t.Errorf("the longest name is %d bytes", len(longest.Name()))
	}

	if k, ok := audit.LookupActorKind("test.courier"); !ok || k != courier || !slices.Contains(audit.ActorKinds(), courier) {
		t.Fatalf("LookupActorKind = %v, %v", k, ok)
	}
	if a := courier.Of("c1"); a.Kind != courier || a.ID != "c1" {
		t.Fatalf("Of = %+v", a)
	}
	if ty, ok := audit.LookupSubjectType("test.parcel"); !ok || ty != parcel || !slices.Contains(audit.SubjectTypes(), parcel) {
		t.Fatalf("LookupSubjectType = %v, %v", ty, ok)
	}
	if courier.Name() != "test.courier" || courier.String() != "test.courier" ||
		parcel.Name() != "test.parcel" || parcel.String() != "test.parcel" {
		t.Fatalf("names %q %q", courier, parcel)
	}
	if k, ok := audit.LookupActorKind("test.parcel"); ok || !k.IsZero() {
		t.Fatal("a type of record was found as a kind of actor")
	}
	if a, ok := audit.LookupAction("test.both"); !ok || a != bothAction {
		t.Fatalf("LookupAction = %v, %v", a, ok)
	}
	if k, ok := audit.LookupActorKind("test.both"); !ok || k != bothKind {
		t.Fatalf("LookupActorKind = %v, %v", k, ok)
	}
	if ty, ok := audit.LookupSubjectType("test.both"); !ok || ty != bothType {
		t.Fatalf("LookupSubjectType = %v, %v", ty, ok)
	}
	if s := parcel.Of(""); s.Type != parcel || s.ID != "" {
		t.Fatalf("Of = %+v", s)
	}
	if _, ok := audit.LookupSubjectType("test.courier"); ok {
		t.Fatal("a kind of actor was found as a type of record")
	}

	b, err := json.Marshal(audit.Record{Actor: courier.Of("c1"), Action: refund, Subject: parcel.Of("p1")})
	if err != nil || !strings.Contains(string(b), `"Action":"test.refund"`) ||
		!strings.Contains(string(b), `"Kind":"test.courier"`) || !strings.Contains(string(b), `"Type":"test.parcel"`) {
		t.Fatalf("JSON = %s, %v", b, err)
	}
	// Text makes none of the three; only Lookup does.
	for _, v := range []any{new(audit.Action), new(audit.ActorKind), new(audit.SubjectType)} {
		if err := json.Unmarshal([]byte(`"test.both"`), v); err == nil {
			t.Errorf("JSON text became a %T", v)
		}
	}
}

func names[T interface{ Name() string }](vs []T) []string {
	var s []string
	for _, v := range vs {
		s = append(s, v.Name())
	}
	return s
}

func TestDeclarePanics(t *testing.T) {
	for name, f := range map[string]func(){
		"action twice":    func() { audit.DeclareAction("test.refund") },
		"kind twice":      func() { audit.DeclareActorKind("test.courier") },
		"type twice":      func() { audit.DeclareSubjectType("test.parcel") },
		"empty":           func() { audit.DeclareAction("") },
		"upper case":      func() { audit.DeclareActorKind("Staff") },
		"space":           func() { audit.DeclareSubjectType("shop order") },
		"digit first":     func() { audit.DeclareAction("1st.step") },
		"NUL":             func() { audit.DeclareAction("a\x00b") },
		"not UTF-8":       func() { audit.DeclareActorKind("st\xffaff") },
		"too long":        func() { audit.DeclareSubjectType(strings.Repeat("a", 65)) },
		"separator first": func() { audit.DeclareAction(".order") },

		"field twice":               func() { audit.DeclareField("price", text, parseText) },
		"personal twice":            func() { audit.DeclarePersonal("phone") },
		"a field, then personal":    func() { audit.DeclarePersonal("price") },
		"personal, then a field":    func() { audit.DeclareField("phone", text, parseText) },
		"empty field":               func() { audit.DeclareField("", text, parseText) },
		"upper case field":          func() { audit.DeclareField("Price", text, parseText) },
		"too long a personal field": func() { audit.DeclarePersonal(strings.Repeat("a", 65)) },
		"space in a personal field": func() { audit.DeclarePersonal("home phone") },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: no panic", name)
				}
			}()
			f()
		}()
	}
}

// A value that names nothing is refused before the database is touched, by
// everything but List, where it is a field left unset.
func TestZeroValuesAreRefused(t *testing.T) {
	ctx := context.Background()
	trail := newTrail(t)
	if !(audit.Action{}).IsZero() || !(audit.ActorKind{}).IsZero() || !(audit.SubjectType{}).IsZero() {
		t.Fatal("zero values aren't zero")
	}
	for name, r := range map[string]audit.Record{
		"actor kind":   {Actor: audit.Actor{ID: "1"}, Action: refund, Subject: parcel.Of("1")},
		"action":       {Actor: courier.Of("1"), Subject: parcel.Of("1")},
		"subject type": {Actor: courier.Of("1"), Action: refund, Subject: audit.Subject{ID: "1"}},
	} {
		if err := trail.Record(ctx, nil, r); err == nil {
			t.Errorf("Record with no %s: no error", name)
		}
	}
	if _, _, err := trail.ByActor(ctx, nil, audit.Actor{ID: "42"}, audit.Page{}); err == nil {
		t.Error("ByActor with no kind: no error")
	}
	if _, _, err := trail.BySubject(ctx, nil, audit.Subject{ID: "42"}, audit.Page{}); err == nil {
		t.Error("BySubject with no type: no error")
	}
}

// A name nobody declared, looked up from a query string whose ok went
// unchecked, is an error in List, never a filter that isn't there. A blank
// one is no filter.
func TestUnknownNamesDontWidenList(t *testing.T) {
	ctx := context.Background()
	trail := newTrail(t)
	action, _ := audit.LookupAction("test.refnud")
	kind, _ := audit.LookupActorKind("test.couriers")
	typ, _ := audit.LookupSubjectType("test.parcels")
	if !action.IsZero() || !kind.IsZero() || !typ.IsZero() || action.Name() != "" {
		t.Fatal("a name nobody declared isn't zero")
	}
	for name, f := range map[string]audit.Filter{
		"action":            {Action: action},
		"actor kind":        {Actor: kind.Of("")},
		"actor kind and id": {Actor: kind.Of("42")},
		"subject type":      {Subject: typ.Of("")},
		"one of two":        {Actor: courier.Of("1"), Action: action},
	} {
		if _, _, err := trail.List(ctx, nil, f, audit.Page{}); err == nil || !strings.Contains(err.Error(), "isn't declared") {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := trail.Record(ctx, nil, audit.Record{Actor: kind.Of("1"), Action: action, Subject: typ.Of("1")}); err == nil {
		t.Error("Record took names nobody declared")
	}
	if a, ok := audit.LookupAction(""); ok || a != (audit.Action{}) {
		t.Errorf("a blank action = %+v, %v", a, ok)
	}
	if k, ok := audit.LookupActorKind(""); ok || k != (audit.ActorKind{}) {
		t.Errorf("a blank actor kind = %+v, %v", k, ok)
	}
	if ty, ok := audit.LookupSubjectType(""); ok || ty != (audit.SubjectType{}) {
		t.Errorf("a blank subject type = %+v, %v", ty, ok)
	}
}

var declared int

// Names are looked up while others are declared (run with -race).
func TestNamesConcurrently(t *testing.T) {
	declared++ // names of its own for each run of the test
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			name := fmt.Sprintf("test.concurrent.%d.%d", declared, i)
			a := audit.DeclareAction(name)
			for range 50 {
				if got, ok := audit.LookupAction(name); !ok || got != a || !slices.Contains(audit.Actions(), a) {
					t.Errorf("LookupAction(%q) = %v, %v", name, got, ok)
				}
			}
		})
	}
	wg.Wait()
}
