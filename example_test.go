package conduit_test

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/qlustra/conduit"
	"github.com/qlustra/conduit/formats"
	"github.com/qlustra/conduit/layout"
)

func ExampleComposeLayout() {
	tmp, err := os.MkdirTemp("", "conduit-example-*")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(tmp)
	if resolved, err := filepath.EvalSymlinks(tmp); err == nil {
		tmp = resolved
	}

	type AppConfig struct {
		Name string `yaml:"name"`
	}
	type App struct {
		Root   layout.Dir                  `conduit:"dir" path:"."`
		Config formats.YAMLFile[AppConfig] `conduit:"format" path:"app.yaml"`
	}

	var app App
	if err := conduit.ComposeLayout(tmp, &app); err != nil {
		panic(err)
	}
	app.Config.Set(AppConfig{Name: "billing"})

	ctx := layout.DefaultContext()
	if _, err := conduit.Ensure(&app, ctx); err != nil {
		panic(err)
	}

	rel, _ := app.Config.ComposedRelativePath()
	cfg, err := app.Config.Read(ctx)
	if err != nil {
		panic(err)
	}
	fmt.Println(rel, cfg.Name)
	// Output:
	// app.yaml billing
}
