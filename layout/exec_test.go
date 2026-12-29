package layout

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/qlustra/conduit/policy"
)

func TestExecEnsureAppliesExecutableMode(t *testing.T) {
	execFile := NewExec(filepath.Join(t.TempDir(), "bin", "tool"))

	if err := os.MkdirAll(filepath.Dir(execFile.Path()), 0o755); err != nil {
		t.Fatalf("os.MkdirAll() error = %v", err)
	}
	if err := os.WriteFile(execFile.Path(), []byte("#!/bin/sh\n"), 0o644); err != nil {
		t.Fatalf("os.WriteFile() error = %v", err)
	}

	ctx := DefaultContext
	ctx.ExecMode = 0o750
	if err := execFile.Ensure(ctx); err != nil {
		t.Fatalf("Ensure() error = %v", err)
	}

	info, err := os.Stat(execFile.Path())
	if err != nil {
		t.Fatalf("os.Stat() error = %v", err)
	}
	if got := info.Mode().Perm(); got != 0o750 {
		t.Fatalf("mode = %v, want %v", got, os.FileMode(0o750))
	}
	if !execFile.IsExecutable() {
		t.Fatalf("IsExecutable() = false, want true")
	}
}

func TestExecEnsureWithResultUsesExecModeForExistingFiles(t *testing.T) {
	execFile := NewExec(filepath.Join(t.TempDir(), "bin", "tool"))
	if err := os.MkdirAll(filepath.Dir(execFile.Path()), 0o755); err != nil {
		t.Fatalf("os.MkdirAll() error = %v", err)
	}
	if err := os.WriteFile(execFile.Path(), []byte("#!/bin/sh\n"), 0o644); err != nil {
		t.Fatalf("os.WriteFile() error = %v", err)
	}
	ctx := DefaultContext
	ctx.ExecMode = 0o751
	result, err := execFile.EnsureWithResult(ctx)
	if err != nil || result != EffectAlreadySatisfied {
		t.Fatalf("EnsureWithResult() = %v, %v; want ensured, nil", result, err)
	}
	info, err := os.Stat(execFile.Path())
	if err != nil {
		t.Fatalf("os.Stat() error = %v", err)
	}
	if got := info.Mode().Perm(); got != 0o751 {
		t.Fatalf("mode = %v, want %v", got, os.FileMode(0o751))
	}
	if !execFile.IsExecutable() {
		t.Fatalf("IsExecutable() = false, want true")
	}
}

func TestExecOutputWithInterpreter(t *testing.T) {
	execFile := NewExec(filepath.Join(t.TempDir(), "script.sh"))

	if err := os.WriteFile(execFile.Path(), []byte("printf '%s|%s' \"$GREETING\" \"$1\""), 0o644); err != nil {
		t.Fatalf("os.WriteFile() error = %v", err)
	}

	out, err := execFile.Output(context.Background(), RunOptions{
		Args:             []string{"world"},
		Env:              []string{"GREETING=hello"},
		Interpreter:      []string{"sh"},
		PathSafetyPolicy: policy.RejectSymlinkParents,
	})
	if err != nil {
		t.Fatalf("Output() error = %v", err)
	}
	if got := string(out); got != "hello|world" {
		t.Fatalf("Output() = %q, want %q", got, "hello|world")
	}
}

func TestExecOutputRejectsExplicitWriters(t *testing.T) {
	execFile := NewExec(filepath.Join(t.TempDir(), "script.sh"))

	if _, err := execFile.Output(context.Background(), RunOptions{Stdout: io.Discard, PathSafetyPolicy: policy.RejectSymlinkParents}); err == nil {
		t.Fatal("Output() error = nil, want non-nil")
	}
	if _, err := execFile.CombinedOutput(context.Background(), RunOptions{Stderr: io.Discard, PathSafetyPolicy: policy.RejectSymlinkParents}); err == nil {
		t.Fatal("CombinedOutput() error = nil, want non-nil")
	}
}

func TestExecRunRejectsInvalidConfiguration(t *testing.T) {
	execFile := NewExec(filepath.Join(t.TempDir(), "script.sh"))

	if err := execFile.Run(nil, DefaultRunOptions); !errors.Is(err, errExecNilContext) {
		t.Fatalf("Run(nil) error = %v, want %v", err, errExecNilContext)
	}

	if err := execFile.Run(context.Background(), RunOptions{}); err == nil || !strings.Contains(err.Error(), "PathSafetyPolicy") {
		t.Fatalf("Run(zero PathSafetyPolicy) error = %v, want PathSafetyPolicy error", err)
	}

	opts := DefaultRunOptions
	opts.Interpreter = []string{""}
	err := execFile.Run(context.Background(), opts)
	if !errors.Is(err, errExecInterpreterEmpty) {
		t.Fatalf("Run(empty interpreter) error = %v, want %v", err, errExecInterpreterEmpty)
	}
}

func TestExecCommandNormalizesBareAndDashRelativePaths(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "hook.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nprintf ok\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	dashScript := filepath.Join(dir, "-c")
	if err := os.WriteFile(dashScript, []byte("printf dash-file\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Bare relative path must be prefixed with ./ so os/exec never searches $PATH.
	opts := DefaultRunOptions
	opts.Dir = dir
	cmd := NewExec("hook.sh").Command(context.Background(), opts)
	if cmd.Err != nil {
		t.Fatalf("Command(hook.sh) err = %v", cmd.Err)
	}
	wantRel := "." + string(filepath.Separator) + "hook.sh"
	if cmd.Path != wantRel {
		t.Fatalf("cmd.Path = %q, want %q", cmd.Path, wantRel)
	}
	out, err := NewExec("hook.sh").Output(context.Background(), opts)
	if err != nil || string(out) != "ok" {
		t.Fatalf("Output(hook.sh) = %q, %v; want ok, nil", string(out), err)
	}

	// Dash-prefixed relative path under an interpreter must be prefixed with ./
	// so the interpreter executes the file instead of parsing it as a flag.
	interpOpts := DefaultRunOptions
	interpOpts.Dir = dir
	interpOpts.Interpreter = []string{"sh"}
	interpOpts.Args = []string{"echo INJECTED"}
	out, err = NewExec("-c").Output(context.Background(), interpOpts)
	if err != nil || string(out) != "dash-file" {
		t.Fatalf("Output(-c with sh) = %q, %v; want dash-file, nil", string(out), err)
	}

	// Dash-prefixed nested relative path must also be prefixed with ./.
	nestedOpts := DefaultRunOptions
	nestedOpts.Interpreter = []string{"sh"}
	nested := NewExec(filepath.Join("-dir", "run.sh")).Command(context.Background(), nestedOpts)
	wantNested := "." + string(filepath.Separator) + filepath.Join("-dir", "run.sh")
	if len(nested.Args) < 2 || nested.Args[1] != wantNested {
		t.Fatalf("nested interpreter args = %q, want arg[1]=%q", nested.Args, wantNested)
	}
}

func TestExecRunEnforcesPathSafetyAndRejectsSymlinkLeaf(t *testing.T) {
	base := t.TempDir()
	realDir := filepath.Join(base, "real")
	if err := os.Mkdir(realDir, 0o755); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(realDir, "run.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nprintf ok\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	aliasDir := filepath.Join(base, "alias")
	if err := os.Symlink(realDir, aliasDir); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	leafLink := filepath.Join(realDir, "link.sh")
	if err := os.Symlink(script, leafLink); err != nil {
		t.Fatal(err)
	}

	// Rejects symlink leaf even under FollowSymlinks.
	followOpts := DefaultRunOptions
	followOpts.PathSafetyPolicy = policy.FollowSymlinks
	if _, err := NewExec(leafLink).Output(context.Background(), DefaultRunOptions); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("Output(symlink leaf) = %v, want symlink error", err)
	}
	if _, err := NewExec(leafLink).Output(context.Background(), followOpts); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("Output(symlink leaf, FollowSymlinks) = %v, want symlink error", err)
	}

	// Rejects symlink parent under DefaultRunOptions, allows under FollowSymlinks.
	if _, err := NewExec(filepath.Join(aliasDir, "run.sh")).Output(context.Background(), DefaultRunOptions); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("Output(symlink parent) = %v, want symlink-parent error", err)
	}
	out, err := NewExec(filepath.Join(aliasDir, "run.sh")).Output(context.Background(), followOpts)
	if err != nil || string(out) != "ok" {
		t.Fatalf("Output(symlink parent, FollowSymlinks) = %q, %v; want ok, nil", string(out), err)
	}
}

func TestExecEnsurePreservesAlreadyExecutablePermissions(t *testing.T) {
	execFile := NewExec(filepath.Join(t.TempDir(), "bin", "tool"))
	if err := os.MkdirAll(filepath.Dir(execFile.Path()), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(execFile.Path(), []byte("#!/bin/sh\n"), 0o700); err != nil {
		t.Fatal(err)
	}

	// DefaultContext has ExecMode=0o755, but the file is already executable (0o700):
	// Ensure must preserve 0o700 rather than widening it to 0o755.
	result, err := execFile.EnsureWithResult(DefaultContext)
	if err != nil || result != EffectAlreadySatisfied {
		t.Fatalf("EnsureWithResult() = %v, %v; want EffectAlreadySatisfied, nil", result, err)
	}
	info, err := os.Stat(execFile.Path())
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o700 {
		t.Fatalf("mode = %#o, want preserved 0700", got)
	}
}

func TestExecValidateRequiresPathPolicyEvenWhenEmpty(t *testing.T) {
	var empty Exec
	for _, safety := range []policy.PathSafety{0, 99} {
		err := empty.Validate(ValidateOptions{PathSafetyPolicy: safety})
		if err == nil || !strings.Contains(err.Error(), "PathSafetyPolicy") {
			t.Fatalf("empty Exec.Validate(%d) = %v, want PathSafetyPolicy error", safety, err)
		}
	}
	if err := empty.Validate(ValidateOptions{PathSafetyPolicy: policy.RejectSymlinkParents}); err == nil || !strings.Contains(err.Error(), "empty") {
		t.Fatalf("empty Exec.Validate(valid) = %v, want empty-path error", err)
	}
	bound := NewExec(filepath.Join(t.TempDir(), "missing"))
	if err := bound.Validate(ValidateOptions{PathSafetyPolicy: policy.RejectSymlinkParents}); err != nil {
		t.Fatalf("bound missing Exec.Validate = %v, want nil", err)
	}
}

func TestExecExecutableModeDerivesFromReadBitsWithoutWidening(t *testing.T) {
	var e Exec
	for _, tc := range []struct {
		name     string
		fileMode os.FileMode
		execMode os.FileMode
		want     os.FileMode
	}{
		{"explicit exec mode", 0o600, 0o750, 0o750},
		{"owner-only file mode", 0o600, 0, 0o700},
		{"group-readable file mode", 0o640, 0, 0o750},
		{"world-readable file mode", 0o644, 0, 0o755},
		{"non-executable exec mode", 0o644, 0o600, 0o700},
		{"write-only fallback owner exec", 0o200, 0, 0o300},
		{"both zero defaults owner rwx", 0, 0, 0o700},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := e.executableMode(Context{FileMode: tc.fileMode, ExecMode: tc.execMode})
			if got != tc.want {
				t.Fatalf("executableMode(file=%#o, exec=%#o) = %#o, want %#o", tc.fileMode, tc.execMode, got, tc.want)
			}
		})
	}
}
