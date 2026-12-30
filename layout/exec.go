package layout

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/qlustra/conduit/internal/fsys"
	"github.com/qlustra/conduit/policy"
)

var (
	errExecPathEmpty        = errors.New("exec path must not be empty")
	errExecNilContext       = errors.New("context must not be nil")
	errExecInterpreterEmpty = errors.New("interpreter must contain a command")
)

// Exec is a File with executable creation and process-launch helpers.
type Exec struct {
	File
	executableRole
}

// NewExec returns a standalone executable file handle for path.
func NewExec(path string) Exec {
	return Exec{File: NewFile(path)}
}

// ComposePath binds the executable handle to path.
func (e *Exec) ComposePath(path string) {
	e.File = NewFile(path)
}

// Ensure creates the file and ensures executable permissions.
func (e Exec) Ensure(ctx Context) error {
	return e.EnsureExecutable(ctx)
}

// EnsureExecutable creates the file if needed and ensures executable
// permissions. Newly created files receive ctx.ExecMode (or ctx.FileMode with
// execute bits derived from its read bits when ExecMode is zero). Existing
// already-executable files retain their permissions; existing non-executable
// files preserve their read/write permissions and gain execute bits only for
// principals that already have read access and are permitted by the target
// executable mode (falling back to owner execute when none match).
func (e Exec) EnsureExecutable(ctx Context) error {
	_, err := e.EnsureWithResult(ctx)
	return err
}

// IsExecutable reports whether Path currently points to an executable regular
// file under ctx.PathSafetyPolicy.
func (e Exec) IsExecutable(ctx Context) (bool, error) {
	return e.File.IsExecutable(ctx)
}

// RunOptions configures process execution for Exec helpers.
type RunOptions struct {
	// Dir sets the process working directory.
	Dir string

	// Args supplies argv after the executable path.
	Args []string

	// Env appends environment variables to the current process environment.
	Env []string

	// Stdin connects process standard input.
	Stdin io.Reader

	// Stdout connects process standard output.
	Stdout io.Writer

	// Stderr connects process standard error.
	Stderr io.Writer

	// Interpreter, when set, runs the managed file as an argument to the named
	// interpreter command.
	Interpreter []string

	// PathSafetyPolicy controls whether execution rejects symlink parents during
	// pre-execution inspection. Zero is unspecified and is rejected; use
	// DefaultRunOptions() for safe defaults.
	PathSafetyPolicy policy.PathSafety
}

// DefaultRunOptions returns a fresh RunOptions configured with
// policy.RejectSymlinkParents.
func DefaultRunOptions() RunOptions {
	return RunOptions{
		PathSafetyPolicy: policy.RejectSymlinkParents,
	}
}

// Command builds an exec.Cmd for the managed file.
//
// Invalid configuration is reflected in cmd.Err rather than being returned
// separately.
func (e Exec) Command(ctx context.Context, opts RunOptions) *exec.Cmd {
	cmd, err := e.command(ctx, opts)
	if err != nil {
		return &exec.Cmd{Path: e.Path(), Err: err}
	}
	return cmd
}

func (e Exec) command(ctx context.Context, opts RunOptions) (*exec.Cmd, error) {
	if ctx == nil {
		return nil, errExecNilContext
	}
	if e.Path() == "" {
		return nil, errExecPathEmpty
	}
	inspectPath := e.Path()
	if !filepath.IsAbs(inspectPath) && opts.Dir != "" {
		inspectPath = filepath.Join(opts.Dir, inspectPath)
	}
	if _, err := fsys.Inspect(inspectPath, expectFile, opts.PathSafetyPolicy); err != nil {
		return nil, err
	}

	target := execTargetPath(e.Path())
	var cmd *exec.Cmd

	if len(opts.Interpreter) > 0 {
		if opts.Interpreter[0] == "" {
			return nil, errExecInterpreterEmpty
		}
		argv := make([]string, 0, len(opts.Interpreter)+1+len(opts.Args))
		argv = append(argv, opts.Interpreter...)
		argv = append(argv, target)
		argv = append(argv, opts.Args...)
		cmd = exec.CommandContext(ctx, argv[0], argv[1:]...)
	} else {
		cmd = exec.CommandContext(ctx, target, opts.Args...)
	}

	if opts.Dir != "" {
		cmd.Dir = opts.Dir
	}
	if len(opts.Env) > 0 {
		cmd.Env = append(os.Environ(), opts.Env...)
	}
	cmd.Stdin = opts.Stdin
	cmd.Stdout = opts.Stdout
	cmd.Stderr = opts.Stderr

	return cmd, nil
}

// Run executes the managed file using opts.
func (e Exec) Run(ctx context.Context, opts RunOptions) error {
	return e.Command(ctx, opts).Run()
}

// Output executes the managed file and captures standard output.
//
// It returns an error if opts.Stdout or opts.Stderr is already set.
func (e Exec) Output(ctx context.Context, opts RunOptions) ([]byte, error) {
	cmd := e.Command(ctx, opts)
	if opts.Stdout != nil || opts.Stderr != nil {
		return nil, errors.New("Output cannot be used with Stdout or Stderr set")
	}
	return cmd.Output()
}

// CombinedOutput executes the managed file and captures combined standard
// output and standard error.
//
// It returns an error if opts.Stdout or opts.Stderr is already set.
func (e Exec) CombinedOutput(ctx context.Context, opts RunOptions) ([]byte, error) {
	cmd := e.Command(ctx, opts)
	if opts.Stdout != nil || opts.Stderr != nil {
		return nil, errors.New("CombinedOutput cannot be used with Stdout or Stderr set")
	}
	return cmd.CombinedOutput()
}

// Ensure

// EnsureWithResult ensures the executable node and returns its outcome without reporting it.
func (e Exec) EnsureWithResult(ctx Context) (ResultCode, error) {
	return ensureExecutable(e, ctx)
}

func (e Exec) executableMode(ctx Context) os.FileMode {
	mode := ctx.ExecMode
	if mode == 0 {
		mode = ctx.FileMode
	}
	if mode == 0 {
		return 0o700
	}
	if mode&0o111 == 0 {
		mode |= (mode & 0o444) >> 2
		if mode&0o111 == 0 {
			mode |= 0o100
		}
	}
	return mode
}

func existingExecutableMode(existing, desired os.FileMode) os.FileMode {
	perm := existing.Perm()
	execBits := (desired & 0o111) & ((perm & 0o444) >> 2)
	if execBits == 0 {
		execBits = 0o100
	}
	return perm | execBits
}

func execTargetPath(p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	hasSep := strings.ContainsRune(p, filepath.Separator) || strings.ContainsRune(p, '/')
	if !hasSep || strings.HasPrefix(p, "-") {
		return "." + string(filepath.Separator) + p
	}
	return p
}

// Validate

// Validate reports an error when Path is empty, when Path exists but is not an
// executable regular file, or when validation policy rejects the path shape.
func (e Exec) Validate(opts ValidateOptions) error {
	entry, err := fsys.Inspect(e.Path(), expectFile, opts.PathSafetyPolicy)
	if err != nil || !entry.Present {
		return err
	}
	if entry.Info.Mode().Perm()&0o111 == 0 {
		return fmt.Errorf("path %s is not an executable regular file", e.Path())
	}
	return nil
}

func (Exec) ensureKind() policy.Ensure { return policy.EnsureExecs }

func ensureExecutable(e Exec, ctx Context) (ResultCode, error) {
	if err := ctx.EnsurePolicy.Validate(); err != nil {
		return EnsureFailed, err
	}
	if !ctx.EnsurePolicy.Has(e.ensureKind()) {
		return EnsureSkippedPolicy, nil
	}
	ctx.FileMode = e.executableMode(ctx)
	result, err := ensureFile(e.Path(), ctx)
	if err != nil {
		return EnsureFailed, err
	}
	if result == EnsureEnsured {
		if err := os.Chmod(e.Path(), ctx.FileMode); err != nil {
			return EnsureFailed, err
		}
		return result, nil
	}
	// Existing file: when not yet executable, preserve existing read/write
	// permissions and add execute bits only for principals that both already
	// have read access and are permitted by the target executable mode.
	entry, err := fsys.Inspect(e.Path(), expectFile, ctx.PathSafetyPolicy)
	if err != nil {
		return EnsureFailed, err
	}
	if entry.Present && entry.Info.Mode().Perm()&0o111 == 0 {
		mode := existingExecutableMode(entry.Info.Mode(), ctx.FileMode)
		if err := os.Chmod(e.Path(), mode); err != nil {
			return EnsureFailed, err
		}
	}
	return result, nil
}
