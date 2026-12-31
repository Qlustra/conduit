package formats_test

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/qlustra/conduit/formats"
	"github.com/qlustra/conduit/layout"
)

func ExampleJSONFile() {
	tmp, err := os.MkdirTemp("", "conduit-formats-example-*")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(tmp)
	if resolved, err := filepath.EvalSymlinks(tmp); err == nil {
		tmp = resolved
	}

	type Settings struct {
		Env  string `json:"env"`
		Port int    `json:"port"`
	}

	var f formats.JSONFile[Settings]
	f.ComposePath(filepath.Join(tmp, "settings.json"))
	f.Set(Settings{Env: "local", Port: 8080})

	ctx := layout.DefaultContext()
	if _, err := f.Save(ctx); err != nil {
		panic(err)
	}

	got, err := f.Read(ctx)
	if err != nil {
		panic(err)
	}
	fmt.Println(got.Env, got.Port)
	// Output:
	// local 8080
}
