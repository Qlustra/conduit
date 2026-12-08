package layout

import (
	"errors"
	"testing"

	"github.com/qlustra/conduit/internal/composition/binding"
)

func TestSlotMemberConstructionFailureRacingSuccess(t *testing.T) {
	var slot Slot[File]
	started := make(chan struct{})
	release := make(chan struct{})
	want := errors.New("construction failed")
	composer := func(_ string, _ string, target any) error {
		close(started)
		<-release
		return want
	}
	binding.Bind(&slot, binding.Binding{Path: t.TempDir(), Base: t.TempDir(), MemberComposer: composer})
	type result struct {
		item *File
		err  error
	}
	done := make(chan result, 1)
	go func() { item, err := slot.At("x"); done <- result{item, err} }()
	<-started
	inserted := new(File)
	if err := slot.Put("x", inserted); err != nil {
		t.Fatal(err)
	}
	close(release)
	got := <-done
	if got.item != nil || !errors.Is(got.err, want) {
		t.Fatalf("got %p, %v", got.item, got.err)
	}
	if item, err := slot.At("x"); err != nil || item != inserted {
		t.Fatalf("cached item %p, %v", item, err)
	}
}

func TestSlotComposerResetOnComposePath(t *testing.T) {
	var slot Slot[File]
	called := false
	binding.Bind(&slot, binding.Binding{Path: t.TempDir(), Base: t.TempDir(), MemberComposer: func(_, _ string, _ any) error { called = true; return nil }})
	slot.ComposePath(t.TempDir())
	if _, err := slot.At("x"); err == nil {
		t.Fatal("unconfigured slot accepted cold construction")
	}
	if called {
		t.Fatal("raw rebind retained old composer")
	}
}
