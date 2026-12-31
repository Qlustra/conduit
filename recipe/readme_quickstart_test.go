package recipe_test

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/qlustra/conduit"
	"github.com/qlustra/conduit/formats"
	"github.com/qlustra/conduit/layout"
	"github.com/qlustra/conduit/recipe"
)

type quickstartAppConfig struct {
	Name string `yaml:"name"`
	Port int    `yaml:"port"`
}

type quickstartRuntimeManifest struct {
	AppName string `json:"app_name"`
	Addr    string `json:"addr"`
}

type quickstartService struct {
	Root   layout.Dir                            `conduit:"dir" path:"."`
	Config formats.YAMLFile[quickstartAppConfig] `conduit:"format" path:"service.yaml" steward:"seeded"`
}

type quickstartWorkspace struct {
	Root     layout.Dir                                  `conduit:"dir" path:"."`
	Config   formats.YAMLFile[quickstartAppConfig]       `conduit:"format,marker" path:"app.yaml" steward:"seeded"`
	Manifest formats.JSONFile[quickstartRuntimeManifest] `conduit:"format" path:".generated/runtime.json" steward:"auto-generated"`
	Services layout.Slot[quickstartService]              `conduit:"dir-slot" path:"services"`
}

func TestReadmeQuickStart(t *testing.T) {
	root := filepath.Join(t.TempDir(), "billing")
	ctx := layout.DefaultContext()

	var ws quickstartWorkspace
	if err := conduit.ComposeLayout(root, &ws); err != nil {
		t.Fatalf("ComposeLayout: %v", err)
	}

	out, err := recipe.Scaffold(&ws, recipe.ScaffoldOptions[quickstartWorkspace]{
		Context:   ctx,
		Admission: recipe.AdmitEmptyRootOnly,
		Root:      root,
		Prepare: func(w *quickstartWorkspace) error {
			w.Config.SetDefault(quickstartAppConfig{Name: "billing", Port: 8080})
			cfg := w.Config.MustGet()
			w.Manifest.Set(quickstartRuntimeManifest{
				AppName: cfg.Name,
				Addr:    fmt.Sprintf("127.0.0.1:%d", cfg.Port),
			})
			return nil
		},
	})
	if err != nil || !out.OK() {
		t.Fatalf("Scaffold failed: ok=%v err=%v", out.OK(), err)
	}

	found, err := recipe.Detect[quickstartWorkspace](filepath.Join(root, "services"), recipe.DetectOptions{
		Context: ctx,
		Search:  recipe.DetectWalkUpward,
	})
	if err != nil || !found.Matched || found.Root != root {
		t.Fatalf("Detect = (%+v, %v), want matched root %q", found, err, root)
	}

	svc, out, err := recipe.ScaffoldMember(&ws.Services, "api", recipe.MemberOptions[quickstartService]{
		Scaffold: recipe.ScaffoldOptions[quickstartService]{
			Context: ctx,
			Prepare: func(s *quickstartService) error {
				s.Config.SetDefault(quickstartAppConfig{Name: "api", Port: 9001})
				return nil
			},
		},
	})
	if err != nil || !out.OK() || svc == nil {
		t.Fatalf("ScaffoldMember failed: svc=%v ok=%v err=%v", svc, out.OK(), err)
	}

	out, err = recipe.Update(&ws.Config, func(cfg *quickstartAppConfig) error {
		cfg.Port = 9000
		return nil
	}, recipe.UpdateOptions[quickstartAppConfig]{Context: ctx})
	if err != nil || !out.OK() {
		t.Fatalf("Update failed: ok=%v err=%v", out.OK(), err)
	}

	out, err = recipe.Generate(&ws, recipe.GenerateOptions[quickstartWorkspace]{
		Context: ctx,
		Prepare: func(w *quickstartWorkspace) error {
			cfg := w.Config.MustGet()
			w.Manifest.Set(quickstartRuntimeManifest{
				AppName: cfg.Name,
				Addr:    fmt.Sprintf("127.0.0.1:%d", cfg.Port),
			})
			return nil
		},
	})
	if err != nil || !out.OK() {
		t.Fatalf("Generate failed: ok=%v err=%v", out.OK(), err)
	}

	gotManifest, err := ws.Manifest.Read(ctx)
	if err != nil {
		t.Fatalf("Manifest.Read: %v", err)
	}
	if gotManifest.Addr != "127.0.0.1:9000" {
		t.Fatalf("Manifest.Addr = %q, want %q", gotManifest.Addr, "127.0.0.1:9000")
	}

	gotSvcCfg, err := svc.Config.Read(ctx)
	if err != nil {
		t.Fatalf("svc.Config.Read: %v", err)
	}
	if gotSvcCfg.Name != "api" || gotSvcCfg.Port != 9001 {
		t.Fatalf("svc.Config = %+v, want {Name:api Port:9001}", gotSvcCfg)
	}
}
