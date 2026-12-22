package traversal

import (
	"errors"
	"strings"
	"testing"

	"github.com/qlustra/conduit/internal/carrier"
)

func TestMemberSelectionAndEngineReuse(t *testing.T) {
	engine, err := New()
	if err != nil {
		t.Fatal(err)
	}
	var events []string
	rootPtr := &bareCollection{}
	initBareCollection(rootPtr, &file{}, &events)
	var hooks Hooks
	var calls, outcomes, visited int
	hooks.OnHandler().Match[testDefaulter]("member", func(HandlerVisit[testDefaulter]) error { visited++; return nil })
	hooks.OnMember[carrier.Collection]("select", func(c carrier.Collection, name string) (bool, error) {
		calls++
		if c != rootPtr || name != "member" {
			t.Fatalf("wrong selection subject %v %q", c, name)
		}
		return false, nil
	}).Outcome(func(c carrier.Collection, name string, err error) {
		outcomes++
		if c != rootPtr || name != "member" || err != nil {
			t.Fatalf("wrong outcome %v %q %v", c, name, err)
		}
	})
	if err := engine.Run(rootPtr, hooks); err != nil || calls != 1 || outcomes != 1 || visited != 0 {
		t.Fatalf("selection: %v calls=%d outcomes=%d visits=%d", err, calls, outcomes, visited)
	}
	var nonmatch Hooks
	nonmatch.OnHandler().Match[testDefaulter]("member", func(HandlerVisit[testDefaulter]) error { visited++; return nil })
	nonmatch.OnMember[marker]("unmatched", func(marker, string) (bool, error) { t.Fatal("unmatched selector invoked"); return false, nil })
	if err := engine.Run(rootPtr, nonmatch); err != nil || visited != 1 {
		t.Fatalf("nonmatch descent: %v visits=%d", err, visited)
	}
	var selected Hooks
	selected.OnHandler().Match[testDefaulter]("member", func(HandlerVisit[testDefaulter]) error { visited++; return nil })
	selected.OnMember[carrier.Collection]("select", func(carrier.Collection, string) (bool, error) { return true, nil })
	if err := engine.Run(rootPtr, selected); err != nil || visited != 2 {
		t.Fatalf("selected descent: %v visits=%d", err, visited)
	}
	var plain Hooks
	plain.OnHandler().Match[testDefaulter]("member", func(HandlerVisit[testDefaulter]) error { visited++; return nil })
	if err := engine.Run(rootPtr, plain); err != nil || visited != 3 {
		t.Fatalf("default descent: %v visits=%d", err, visited)
	}
}

func TestMemberSelectionFailureAndValidation(t *testing.T) {
	engine, err := New()
	if err != nil {
		t.Fatal(err)
	}
	var events []string
	root := &bareCollection{}
	initBareCollection(root, &file{}, &events)
	sentinel := errors.New("selector error")
	for _, panicCase := range []bool{false, true} {
		var hooks Hooks
		var outcome error
		hooks.OnMember[carrier.Collection]("select", func(carrier.Collection, string) (bool, error) {
			if panicCase {
				panic("selector panic")
			}
			return false, sentinel
		}).Outcome(func(_ carrier.Collection, _ string, err error) { outcome = err })
		err := engine.Run(root, hooks)
		if panicCase {
			if err == nil || outcome == nil || !strings.Contains(outcome.Error(), "selector panic") {
				t.Fatalf("panic %v / %v", err, outcome)
			}
		} else if !errors.Is(err, sentinel) || !errors.Is(outcome, sentinel) {
			t.Fatalf("error %v / %v", err, outcome)
		}
	}
	var invalid Hooks
	invalid.OnMember[int]("invalid", func(int, string) (bool, error) { t.Fatal("invalid selector invoked"); return true, nil })
	if err := engine.Run(root, invalid); err == nil || !strings.Contains(err.Error(), "member configuration") {
		t.Fatalf("validation: %v", err)
	}
	if err := engine.Run(root, Hooks{}); err != nil {
		t.Fatalf("engine reuse after errors: %v", err)
	}
}
