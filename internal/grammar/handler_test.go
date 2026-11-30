package grammar

import "testing"

func TestHandlerMembership(t *testing.T) {
	values := []any{
		Directory{}, &Directory{}, File{}, &File{}, Exec{}, &Exec{},
		Format{}, &Format{}, Template{}, &Template{}, Link{}, &Link{},
		FileLink{}, &FileLink{}, DirLink{}, &DirLink{}, Slot{}, &Slot{},
		FileSlot{}, &FileSlot{}, LinkSlot{}, &LinkSlot{},
	}
	for _, value := range values {
		if _, ok := value.(Handler); !ok {
			t.Errorf("%T does not implement Handler", value)
		}
	}
	for _, value := range []any{Junction{}, &Junction{}} {
		if _, ok := value.(Handler); ok {
			t.Errorf("%T unexpectedly implements Handler", value)
		}
	}
}
