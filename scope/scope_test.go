package scope_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/qlustra/conduit/scope"
)

func mustTags(t *testing.T, raw string) scope.Tags {
	t.Helper()
	tags, err := scope.ParseTags(raw)
	if err != nil {
		t.Fatalf("ParseTags(%q): %v", raw, err)
	}
	return tags
}

func TestParseTagsAndValidateName(t *testing.T) {
	tags, err := scope.ParseTags(" build , log, build , release-1_0 ")
	if err != nil {
		t.Fatal(err)
	}
	if tags.Len() != 3 || tags.IsEmpty() || !tags.Has("build") || !tags.Has("log") || !tags.Has("release-1_0") || tags.Has("other") {
		t.Fatalf("unexpected tags: %#v", tags.Values())
	}
	got := tags.Values()
	if !reflect.DeepEqual(got, []string{"build", "log", "release-1_0"}) {
		t.Fatalf("Values = %v", got)
	}
	got[0] = "mutated"
	if !tags.Has("build") {
		t.Fatal("Values exposed internal slice")
	}

	var empty scope.Tags
	if !empty.IsEmpty() || empty.Len() != 0 || empty.Has("a") || empty.Values() != nil {
		t.Fatalf("zero Tags unexpected state: %#v", empty)
	}

	for _, bad := range []string{"", "   ", "a,,b", ",a", "a,", "a b", "a.b", "a/b", "a*", "!a", "a>b"} {
		if _, err := scope.ParseTags(bad); err == nil {
			t.Errorf("ParseTags(%q) succeeded, want error", bad)
		}
	}
}

func TestZeroSelectorIsUnfiltered(t *testing.T) {
	var zero scope.Selector
	if !zero.IsZero() {
		t.Fatal("zero Selector not IsZero")
	}
	if err := zero.Validate(); err != nil {
		t.Fatalf("zero Validate: %v", err)
	}
	if !zero.Matches(nil, scope.Tags{}) || !zero.Matches([]scope.Tags{mustTags(t, "build")}, mustTags(t, "log")) {
		t.Fatal("zero Selector did not match")
	}
}

func TestHasAnyAndNonHereditarySemantics(t *testing.T) {
	build := mustTags(t, "build")
	logErr := mustTags(t, "log,error")
	plain := scope.Tags{}

	if scope.Has("build").Matches([]scope.Tags{build}, plain) {
		t.Fatal("Has matched descendant solely via ancestor tag (hereditary leak)")
	}
	if !scope.Has("build").Matches(nil, build) {
		t.Fatal("Has did not match direct tag")
	}
	if !scope.Has("log", "error").Matches(nil, logErr) {
		t.Fatal("compound Has did not match node with both tags")
	}
	if scope.Has("log", "error").Matches(nil, mustTags(t, "log")) {
		t.Fatal("compound Has matched node missing second tag")
	}
	if scope.Any().IsZero() || !scope.Any().Matches(nil, plain) {
		t.Fatal("Any did not match untagged node")
	}
}

func TestDescendantAndChildCombinators(t *testing.T) {
	build := mustTags(t, "build")
	out := mustTags(t, "out")
	other := mustTags(t, "other")
	logTag := mustTags(t, "log")

	// build > log
	direct := scope.Has("build").Child(scope.Has("log"))
	if !direct.Matches([]scope.Tags{build}, logTag) {
		t.Fatal("build > log should match immediate child")
	}
	if direct.Matches([]scope.Tags{build, out}, logTag) {
		t.Fatal("build > log should not match grandchild")
	}
	if direct.Matches(nil, logTag) {
		t.Fatal("build > log should not match root node with no parent")
	}

	// build log
	desc := scope.Has("build").Descendant(scope.Has("log"))
	if !desc.Matches([]scope.Tags{build}, logTag) || !desc.Matches([]scope.Tags{build, other, out}, logTag) {
		t.Fatal("build log should match child and deep descendant")
	}
	if desc.Matches([]scope.Tags{out}, logTag) || desc.Matches(nil, logTag) {
		t.Fatal("build log should not match without build ancestor")
	}

	// Chained left-to-right hops: build > out > log
	chain := scope.Has("build").Child(scope.Has("out")).Child(scope.Has("log"))
	if !chain.Matches([]scope.Tags{build, out}, logTag) {
		t.Fatal("build > out > log should match [build, out] -> log")
	}
	if !chain.Matches([]scope.Tags{other, build, out}, logTag) {
		t.Fatal("build > out > log should match [other, build, out] -> log")
	}
	if chain.Matches([]scope.Tags{build, other, out}, logTag) {
		t.Fatal("build > out > log must not match when other separates build and out")
	}

	// Mixed: build > out log
	mixed1 := scope.Has("build").Child(scope.Has("out")).Descendant(scope.Has("log"))
	if !mixed1.Matches([]scope.Tags{build, out, other}, logTag) {
		t.Fatal("build > out log should match [build, out, other] -> log")
	}
	if mixed1.Matches([]scope.Tags{build, other, out}, logTag) {
		t.Fatal("build > out log must not match [build, other, out] -> log")
	}

	// Mixed: build out > log
	mixed2 := scope.Has("build").Descendant(scope.Has("out")).Child(scope.Has("log"))
	if !mixed2.Matches([]scope.Tags{build, other, out}, logTag) {
		t.Fatal("build out > log should match [build, other, out] -> log")
	}
	if mixed2.Matches([]scope.Tags{build, out, other}, logTag) {
		t.Fatal("build out > log must not match when other is immediate parent")
	}

	// Explicit wildcard opt-in: build * and build > *
	if !scope.Has("build").Descendant(scope.Any()).Matches([]scope.Tags{build, other}, scope.Tags{}) {
		t.Fatal("build * should match untagged deep descendant")
	}
	if scope.Has("build").Child(scope.Any()).Matches([]scope.Tags{build, other}, scope.Tags{}) {
		t.Fatal("build > * should not match grandchild")
	}
}

func TestBooleanCombinatorsAndBuildSystemQuery(t *testing.T) {
	query := scope.Or(
		scope.Has("build").Descendant(scope.Has("log")),
		scope.Has("validation"),
		scope.Has("manifest"),
	)
	if err := query.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}

	build := mustTags(t, "build")
	out := mustTags(t, "out")
	logTag := mustTags(t, "log")
	val := mustTags(t, "validation")
	man := mustTags(t, "manifest")
	gen := mustTags(t, "generated")

	if !query.Matches([]scope.Tags{build, out}, logTag) {
		t.Fatal("missed build output log")
	}
	if query.Matches([]scope.Tags{out}, logTag) {
		t.Fatal("matched non-build log")
	}
	if !query.Matches(nil, val) || !query.Matches([]scope.Tags{build}, man) {
		t.Fatal("missed validation or manifest")
	}
	if query.Matches([]scope.Tags{build}, gen) {
		t.Fatal("matched unrelated generated node")
	}

	// And + Not: everything under build except generated
	noGen := scope.And(
		scope.Has("build").Descendant(scope.Any()),
		scope.Not(scope.Has("generated")),
	)
	if !noGen.Matches([]scope.Tags{build}, logTag) {
		t.Fatal("And+Not missed non-generated build descendant")
	}
	if noGen.Matches([]scope.Tags{build}, gen) {
		t.Fatal("And+Not matched excluded generated node")
	}
	if noGen.Matches(nil, logTag) {
		t.Fatal("And+Not matched node outside build")
	}
}

func TestSelectorValidationRejectsMalformedConfigurations(t *testing.T) {
	var zero scope.Selector
	ok := scope.Has("ok")
	bad := scope.Has("bad name")

	cases := []struct {
		name string
		sel  scope.Selector
		want string
	}{
		{"empty Has", scope.Has(), "at least one"},
		{"invalid name in Has", scope.Has("ok", "a b"), "invalid scope name"},
		{"zero parent Descendant", zero.Descendant(ok), "non-zero parent"},
		{"zero target Descendant", ok.Descendant(zero), "non-zero target"},
		{"bad parent Descendant", bad.Descendant(ok), "Descendant parent"},
		{"bad target Descendant", ok.Descendant(bad), "Descendant target"},
		{"zero parent Child", zero.Child(ok), "non-zero parent"},
		{"zero target Child", ok.Child(zero), "non-zero target"},
		{"bad parent Child", bad.Child(ok), "Child parent"},
		{"bad target Child", ok.Child(bad), "Child target"},
		{"empty Or", scope.Or(), "at least one"},
		{"zero in Or", scope.Or(ok, zero), "selector 2 must not be zero"},
		{"bad in Or", scope.Or(ok, bad), "selector 2"},
		{"empty And", scope.And(), "at least one"},
		{"zero in And", scope.And(ok, zero), "selector 2 must not be zero"},
		{"bad in And", scope.And(ok, bad), "selector 2"},
		{"zero in Not", scope.Not(zero), "non-zero"},
		{"bad in Not", scope.Not(bad), "scope.Not"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.sel.Validate()
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Validate() = %v, want substring %q", err, tc.want)
			}
			if tc.sel.Matches(nil, mustTags(t, "ok")) {
				t.Fatal("invalid Selector matched")
			}
		})
	}
}
