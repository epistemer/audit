package audit_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/epistemer/audit"
)

func TestDeclareAndLookup(t *testing.T) {
	refund := audit.DeclareAction("test.refund")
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
	names := func(as []audit.Action) []string {
		var s []string
		for _, a := range as {
			s = append(s, a.Name())
		}
		return s
	}
	if all := names(audit.Actions()); !slices.IsSorted(all) {
		t.Fatalf("Actions() not sorted: %v", all)
	}

	courier := audit.DeclareActorKind("test.courier")
	if k, ok := audit.LookupActorKind("test.courier"); !ok || k != courier || !slices.Contains(audit.ActorKinds(), courier) {
		t.Fatalf("LookupActorKind = %v, %v", k, ok)
	}
	if a := courier.Of("c1"); a.Kind != courier || a.ID != "c1" {
		t.Fatalf("Of = %+v", a)
	}
	parcel := audit.DeclareSubjectType("test.parcel")
	if ty, ok := audit.LookupSubjectType("test.parcel"); !ok || ty != parcel || !slices.Contains(audit.SubjectTypes(), parcel) {
		t.Fatalf("LookupSubjectType = %v, %v", ty, ok)
	}
	if s := parcel.Of(""); s.Type != parcel || s.ID != "" {
		t.Fatalf("Of = %+v", s)
	}
	if _, ok := audit.LookupSubjectType("test.courier"); ok {
		t.Fatal("a kind of actor was found as a type of record")
	}

	b, err := json.Marshal(audit.Record{Actor: courier.Of("c1"), Action: refund, Subject: parcel.Of("p1")})
	if err != nil || !strings.Contains(string(b), `"Action":"test.refund"`) || !strings.Contains(string(b), `"Kind":"test.courier"`) {
		t.Fatalf("JSON = %s, %v", b, err)
	}
}

func TestDeclarePanics(t *testing.T) {
	audit.DeclareAction("test.twice")
	for name, f := range map[string]func(){
		"twice":           func() { audit.DeclareAction("test.twice") },
		"empty":           func() { audit.DeclareAction("") },
		"upper case":      func() { audit.DeclareActorKind("Staff") },
		"space":           func() { audit.DeclareSubjectType("shop order") },
		"digit first":     func() { audit.DeclareAction("1st.step") },
		"NUL":             func() { audit.DeclareAction("a\x00b") },
		"not UTF-8":       func() { audit.DeclareActorKind("st\xffaff") },
		"too long":        func() { audit.DeclareSubjectType(strings.Repeat("a", 65)) },
		"separator first": func() { audit.DeclareAction(".order") },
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
	// A name is separate for each of the three: the same word can be a kind
	// of actor and a type of record.
	audit.DeclareActorKind("test.both")
	audit.DeclareSubjectType("test.both")
}

func TestZeroValuesAreRefused(t *testing.T) {
	var a audit.Action
	var k audit.ActorKind
	var ty audit.SubjectType
	if !a.IsZero() || !k.IsZero() || !ty.IsZero() || a.Name() != "" {
		t.Fatal("zero values aren't zero")
	}
}
