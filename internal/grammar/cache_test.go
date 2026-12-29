package grammar_test

import (
	"reflect"
	"sync"
	"testing"

	"github.com/qlustra/conduit/internal/grammar"
	"github.com/qlustra/conduit/layout"
)

func TestLegendCacheReusesPerStructTypeAndSkipsErrors(t *testing.T) {
	type cachedLayout struct {
		Root layout.Dir  `conduit:"dir,marker" path:"."`
		File layout.File `conduit:"file" path:"a.txt" scope:"a"`
	}
	type otherLayout struct {
		Root layout.Dir `conduit:"dir" path:"."`
	}

	m1, err := grammar.Build[cachedLayout]()
	if err != nil {
		t.Fatal(err)
	}
	m2, err := grammar.Populate(reflect.TypeFor[cachedLayout]())
	if err != nil {
		t.Fatal(err)
	}
	if m1 != m2 {
		t.Fatalf("Build and Populate returned distinct legends (%p vs %p)", m1, m2)
	}

	mOther, err := grammar.Build[otherLayout]()
	if err != nil {
		t.Fatal(err)
	}
	if mOther == m1 {
		t.Fatal("distinct struct types returned same legend pointer")
	}

	// Non-struct types fail without polluting cache.
	if _, err := grammar.Build[int](); err == nil {
		t.Fatal("expected non-struct Build[int] to fail")
	}
	if _, err := grammar.Populate(reflect.TypeFor[*cachedLayout]()); err == nil {
		t.Fatal("expected pointer Populate to fail")
	}

	// Concurrent Build/Populate calls return the exact same legend pointer cleanly under -race.
	var wg sync.WaitGroup
	results := make([]*grammar.Layout, 16)
	for i := range results {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			var m *grammar.Layout
			var err error
			if idx%2 == 0 {
				m, err = grammar.Build[cachedLayout]()
			} else {
				m, err = grammar.Populate(reflect.TypeFor[cachedLayout]())
			}
			if err != nil {
				t.Errorf("goroutine %d: %v", idx, err)
			}
			results[idx] = m
		}(i)
	}
	wg.Wait()
	for i, m := range results {
		if m != m1 {
			t.Fatalf("goroutine %d got %p, want %p", i, m, m1)
		}
	}
}
