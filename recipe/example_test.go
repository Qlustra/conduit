package recipe_test

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/qlustra/conduit"
	"github.com/qlustra/conduit/formats"
	"github.com/qlustra/conduit/layout"
	"github.com/qlustra/conduit/recipe"
)

func ExampleScaffold() {
	tmp, err := os.MkdirTemp("", "conduit-recipe-example-*")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(tmp)
	if resolved, err := filepath.EvalSymlinks(tmp); err == nil {
		tmp = resolved
	}
	root := filepath.Join(tmp, "billing")

	type AppConfig struct {
		Name string `yaml:"name"`
		Port int    `yaml:"port"`
	}
	type RuntimeManifest struct {
		Addr string `json:"addr"`
	}
	type Workspace struct {
		Root     layout.Dir                        `conduit:"dir" path:"."`
		Config   formats.YAMLFile[AppConfig]       `conduit:"format,marker" path:"app.yaml" steward:"seeded"`
		Manifest formats.JSONFile[RuntimeManifest] `conduit:"format" path:".generated/runtime.json" steward:"auto-generated"`
	}

	var ws Workspace
	if err := conduit.ComposeLayout(root, &ws); err != nil {
		panic(err)
	}
	ctx := layout.DefaultContext()

	// 1. Scaffold the normative baseline non-destructively.
	if _, err := recipe.Scaffold(&ws, recipe.ScaffoldOptions[Workspace]{
		Context:   ctx,
		Admission: recipe.AdmitEmptyRootOnly,
		Root:      root,
		Prepare: func(w *Workspace) error {
			w.Config.SetDefault(AppConfig{Name: "billing", Port: 8080})
			cfg := w.Config.MustGet()
			w.Manifest.Set(RuntimeManifest{Addr: fmt.Sprintf("127.0.0.1:%d", cfg.Port)})
			return nil
		},
	}); err != nil {
		panic(err)
	}

	// 2. Discover the workspace root from a nested directory via marker tags.
	found, err := recipe.Detect[Workspace](filepath.Join(root, ".generated"), recipe.DetectOptions{
		Context: ctx,
		Search:  recipe.DetectWalkUpward,
	})
	if err != nil {
		panic(err)
	}

	// 3. Safely update user config and regenerate derived outputs.
	if _, err := recipe.Update(&ws.Config, func(cfg *AppConfig) error {
		cfg.Port = 9000
		return nil
	}, recipe.UpdateOptions[AppConfig]{Context: ctx}); err != nil {
		panic(err)
	}

	if _, err := recipe.Generate(&ws, recipe.GenerateOptions[Workspace]{
		Context: ctx,
		Prepare: func(w *Workspace) error {
			cfg := w.Config.MustGet()
			w.Manifest.Set(RuntimeManifest{Addr: fmt.Sprintf("127.0.0.1:%d", cfg.Port)})
			return nil
		},
	}); err != nil {
		panic(err)
	}

	manifest, err := ws.Manifest.Read(ctx)
	if err != nil {
		panic(err)
	}
	fmt.Println(found.Matched, found.Root == root, manifest.Addr)
	// Output:
	// true true 127.0.0.1:9000
}
