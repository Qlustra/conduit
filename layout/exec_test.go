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
	ctx := DefaultContext()
	ctx.ExecMode = 0o750

	// Missing file is created with ctx.ExecMode directly.
	created := NewExec(filepath.Join(t.TempDir(), "bin", "fresh"))
	if err := created.Ensure(ctx); err != nil {
		t.Fatalf("Ensure(fresh) error = %v", err)
	}
	info, err := os.Stat(created.Path())
	if err != nil {
		t.Fatalf("os.Stat(fresh) error = %v", err)
	}
	if got := info.Mode().Perm(); got != 0o750 {
		t.Fatalf("fresh mode = %#o, want %#o", got, os.FileMode(0o750))
	}
	if ok, err := created.IsExecutable(ctx); err != nil || !ok {
		t.Fatalf("fresh IsExecutable() = %v, %v; want true, nil", ok, err)
	}

	// Existing non-executable file preserves read/write bits and only adds
	// execute bits permitted by both its read bits and ctx.ExecMode.
	existing := NewExec(filepath.Join(t.TempDir(), "bin", "tool"))
	if err := os.MkdirAll(filepath.Dir(existing.Path()), 0o755); err != nil {
		t.Fatalf("os.MkdirAll() error = %v", err)
	}
	if err := os.WriteFile(existing.Path(), []byte("#!/bin/sh\n"), 0o644); err != nil {
		t.Fatalf("os.WriteFile() error = %v", err)
	}
	if err := os.Chmod(existing.Path(), 0o644); err != nil {
		t.Fatalf("os.Chmod() error = %v", err)
	}
	if err := existing.Ensure(ctx); err != nil {
		t.Fatalf("Ensure(existing) error = %v", err)
	}
	info, err = os.Stat(existing.Path())
	if err != nil {
		t.Fatalf("os.Stat(existing) error = %v", err)
	}
	if got := info.Mode().Perm(); got != 0o754 {
		t.Fatalf("existing mode = %#o, want %#o", got, os.FileMode(0o754))
	}
	if ok, err := existing.IsExecutable(ctx); err != nil || !ok {
		t.Fatalf("existing IsExecutable() = %v, %v; want true, nil", ok, err)
	}
}

func TestExecEnsureWithResultAddsBoundedExecuteBitsForExistingFiles(t *testing.T) {
	for _, tc := range []struct {
		name     string
		initial  os.FileMode
		fileMode os.FileMode
		execMode os.FileMode
		want     os.FileMode
	}{
		{"private 0600 with default 0755", 0o600, 0o644, 0o755, 0o700},
		{"group-readable 0640 with default 0755", 0o640, 0o644, 0o755, 0o750},
		{"world-readable 0644 with default 0755", 0o644, 0o644, 0o755, 0o755},
		{"world-readable 0644 bounded by 0750", 0o644, 0o644, 0o750, 0o754},
		{"world-readable 0644 bounded by 0700", 0o644, 0o644, 0o700, 0o744},
		{"world-readable 0644 with 0751 keeps o+r and adds all x", 0o644, 0o644, 0o751, 0o755},
		{"group-writable 0660 preserves g+w", 0o660, 0o644, 0o755, 0o770},
		{"read-only 0400 does not add owner write", 0o400, 0o644, 0o755, 0o500},
		{"write-only 0200 falls back to owner exec", 0o200, 0o644, 0o755, 0o300},
		{"disjoint 0040 with 0700 falls back to owner exec", 0o040, 0o644, 0o700, 0o140},
		{"private 0600 with derived FileMode 0644", 0o600, 0o644, 0, 0o700},
	} {
		t.Run(tc.name, func(t *testing.T) {
			execFile := NewExec(filepath.Join(t.TempDir(), "bin", "tool"))
			if err := os.MkdirAll(filepath.Dir(execFile.Path()), 0o755); err != nil {
				t.Fatalf("os.MkdirAll() error = %v", err)
			}
			if err := os.WriteFile(execFile.Path(), []byte("#!/bin/sh\n"), 0o600); err != nil {
				t.Fatalf("os.WriteFile() error = %v", err)
			}
			if err := os.Chmod(execFile.Path(), tc.initial); err != nil {
				t.Fatalf("os.Chmod(%#o) error = %v", tc.initial, err)
			}

			ctx := DefaultContext()
			ctx.FileMode = tc.fileMode
			ctx.ExecMode = tc.execMode
			result, err := execFile.EnsureWithResult(ctx)
			if err != nil || result != EffectAlreadySatisfied {
				t.Fatalf("EnsureWithResult() = %v, %v; want EffectAlreadySatisfied, nil", result, err)
			}
			info, err := os.Stat(execFile.Path())
			if err != nil {
				t.Fatalf("os.Stat() error = %v", err)
			}
			if got := info.Mode().Perm(); got != tc.want {
				t.Fatalf("mode = %#o, want %#o", got, tc.want)
			}
			if ok, err := execFile.IsExecutable(ctx); err != nil || !ok {
				t.Fatalf("IsExecutable() = %v, %v; want true, nil", ok, err)
			}
		})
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

	if err := execFile.Run(nil, DefaultRunOptions()); !errors.Is(err, errExecNilContext) {
		t.Fatalf("Run(nil) error = %v, want %v", err, errExecNilContext)
	}

	if err := execFile.Run(context.Background(), RunOptions{}); err == nil || !strings.Contains(err.Error(), "PathSafetyPolicy") {
		t.Fatalf("Run(zero PathSafetyPolicy) error = %v, want PathSafetyPolicy error", err)
	}

	opts := DefaultRunOptions()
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
	opts := DefaultRunOptions()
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
	interpOpts := DefaultRunOptions()
	interpOpts.Dir = dir
	interpOpts.Interpreter = []string{"sh"}
	interpOpts.Args = []string{"echo INJECTED"}
	out, err = NewExec("-c").Output(context.Background(), interpOpts)
	if err != nil || string(out) != "dash-file" {
		t.Fatalf("Output(-c with sh) = %q, %v; want dash-file, nil", string(out), err)
	}

	// Dash-prefixed nested relative path must also be prefixed with ./.
	nestedOpts := DefaultRunOptions()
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
	followOpts := DefaultRunOptions()
	followOpts.PathSafetyPolicy = policy.FollowSymlinks
	if _, err := NewExec(leafLink).Output(context.Background(), DefaultRunOptions()); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("Output(symlink leaf) = %v, want symlink error", err)
	}
	if _, err := NewExec(leafLink).Output(context.Background(), followOpts); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("Output(symlink leaf, FollowSymlinks) = %v, want symlink error", err)
	}

	// Rejects symlink parent under DefaultRunOptions, allows under FollowSymlinks.
	if _, err := NewExec(filepath.Join(aliasDir, "run.sh")).Output(context.Background(), DefaultRunOptions()); err == nil || !strings.Contains(err.Error(), "symlink") {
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
	result, err := execFile.EnsureWithResult(DefaultContext())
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
