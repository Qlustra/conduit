package grammar

import "testing"

func TestCarrierMembership(t *testing.T) {
	values := []any{
		Directory{}, &Directory{}, File{}, &File{}, Exec{}, &Exec{},
		Format{}, &Format{}, Template{}, &Template{}, Link{}, &Link{},
		FileLink{}, &FileLink{}, DirLink{}, &DirLink{}, Slot{}, &Slot{},
		FileSlot{}, &FileSlot{}, LinkSlot{}, &LinkSlot{},
	}
	for _, value := range values {
		if _, ok := value.(Carrier); !ok {
			t.Errorf("%T does not implement Carrier", value)
		}
	}
	for _, value := range []any{Junction{}, &Junction{}} {
		if _, ok := value.(Carrier); ok {
			t.Errorf("%T unexpectedly implements Carrier", value)
		}
	}
}

func TestNavigatorReturnsSharedCompiledInstance(t *testing.T) {
	first, err := Navigator()
	if err != nil {
		t.Fatalf("first Navigator() error = %v", err)
	}
	second, err := Navigator()
	if err != nil {
		t.Fatalf("second Navigator() error = %v", err)
	}
	if first == nil || first != second {
		t.Fatalf("Navigator() returned %p and %p, want identical non-nil instance", first, second)
	}
}
