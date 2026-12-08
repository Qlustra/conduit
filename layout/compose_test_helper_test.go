package layout

import (
	"testing"

	"github.com/qlustra/conduit/internal/composition"
)

func composeTest(t *testing.T, path string, target any) {
	t.Helper()
	if err := composition.Compose(path, target); err != nil {
		t.Fatal(err)
	}
}
