// Package copy provides safe recursive file and directory copying built on internal/fsys.
package copy

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/qlustra/conduit/internal/fsys"
)

// SymlinkPolicy controls how symlinks encountered in the source tree are handled.
type SymlinkPolicy uint8

const (
	SymlinkPreserve SymlinkPolicy = iota
	SymlinkFollow
	SymlinkReject
)

// OverwritePolicy controls behavior when the destination path already exists.
type OverwritePolicy uint8

const (
	OverwriteFail OverwritePolicy = iota
	OverwriteReplace
)

// Options configures file and directory copy execution.
type Options struct {
	Overwrite       OverwritePolicy
	Symlinks        SymlinkPolicy
	Safety          fsys.Safety
	PreserveMode    bool
	FileMode        os.FileMode
	DirMode         os.FileMode
	DefaultFileMode os.FileMode
	DefaultDirMode  os.FileMode
}

// Validate rejects invalid safety or symlink policies.
func (opts Options) Validate() error {
	if err := opts.Safety.Validate(); err != nil {
		return err
	}
	switch opts.Symlinks {
	case SymlinkPreserve, SymlinkFollow, SymlinkReject:
		return nil
	default:
		return fmt.Errorf("unsupported symlink policy %d", opts.Symlinks)
	}
}

// File copies a single file (or symlink per policy) from src onto dst.
func File(src, dst string, opts Options) error {
	if err := opts.Validate(); err != nil {
		return err
	}
	dst = filepath.Clean(dst)
	if fsys.SamePath(src, dst) {
		return fmt.Errorf("source and destination must differ: %s", src)
	}
	if err := fsys.GuardKind(src, fsys.KindFile); err != nil {
		return err
	}
	return newCopier(opts).copyFile(src, dst)
}

// Dir copies a directory tree from src onto dst.
func Dir(src, dst string, opts Options) error {
	if err := opts.Validate(); err != nil {
		return err
	}
	dst = filepath.Clean(dst)
	if fsys.SamePath(src, dst) {
		return fmt.Errorf("source and destination must differ: %s", src)
	}
	if fsys.PathWithin(dst, src) {
		return fmt.Errorf("destination path %s must not be inside source directory %s", dst, src)
	}
	if err := fsys.GuardKind(src, fsys.KindDir); err != nil {
		return err
	}
	return newCopier(opts).copyDir(src, dst)
}

type copier struct {
	opts           Options
	activeRealDirs map[string]struct{}
}

func newCopier(opts Options) copier {
	return copier{
		opts:           opts.normalized(),
		activeRealDirs: make(map[string]struct{}),
	}
}

type sourceKind uint8

const (
	fileKind sourceKind = iota + 1
	dirKind
)

func (c copier) copyFile(src, dst string) error {
	info, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if info.IsDir() {
		return fmt.Errorf("source path %s is a directory", src)
	}
	if fsys.KindLink.Matches(info.Mode()) {
		return c.copySymlink(src, dst, fileKind)
	}
	return c.copyRegularFile(src, dst, info)
}

func (c copier) copyDir(src, dst string) error {
	info, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if fsys.KindLink.Matches(info.Mode()) {
		return c.copySymlink(src, dst, dirKind)
	}
	if !info.IsDir() {
		return fmt.Errorf("source path %s is not a directory", src)
	}
	return c.copyDirectoryTree(src, dst, info)
}

func (c copier) copySymlink(src, dst string, kind sourceKind) error {
	switch c.opts.Symlinks {
	case SymlinkPreserve:
		target, err := os.Readlink(src)
		if err != nil {
			return err
		}
		if err := fsys.GuardParents(dst, c.opts.Safety); err != nil {
			return err
		}
		if err := c.prepareDestination(dst); err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(dst), c.opts.dirMode()); err != nil {
			return err
		}
		return os.Symlink(target, dst)

	case SymlinkFollow:
		info, err := os.Stat(src)
		if err != nil {
			return err
		}
		if kind == fileKind {
			if info.IsDir() {
				return fmt.Errorf("source path %s resolves to a directory", src)
			}
			return c.copyRegularFile(src, dst, info)
		}
		if !info.IsDir() {
			return fmt.Errorf("source path %s does not resolve to a directory", src)
		}
		return c.copyDirectoryTree(src, dst, info)

	case SymlinkReject:
		return fmt.Errorf("source path %s contains a symlink", src)

	default:
		return fmt.Errorf("unsupported symlink policy %d", c.opts.Symlinks)
	}
}

func (c copier) copyRegularFile(src, dst string, info os.FileInfo) (err error) {
	if err := fsys.GuardParents(dst, c.opts.Safety); err != nil {
		return err
	}
	if err := c.prepareDestination(dst); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), c.opts.dirMode()); err != nil {
		return err
	}

	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := in.Close(); err == nil {
			err = closeErr
		}
	}()

	mode := c.opts.fileMode(info.Mode())
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Chmod(dst, mode)
}

func (c copier) copyDirectoryTree(src, dst string, info os.FileInfo) error {
	realPath, err := filepath.EvalSymlinks(src)
	if err != nil {
		return err
	}
	if _, exists := c.activeRealDirs[realPath]; exists {
		return fmt.Errorf("symlink cycle detected at %s", src)
	}
	c.activeRealDirs[realPath] = struct{}{}
	defer delete(c.activeRealDirs, realPath)

	if err := fsys.GuardParents(dst, c.opts.Safety); err != nil {
		return err
	}
	if err := c.prepareDestination(dst); err != nil {
		return err
	}
	if err := os.MkdirAll(dst, c.opts.dirMode(info.Mode())); err != nil {
		return err
	}
	if err := os.Chmod(dst, c.opts.dirMode(info.Mode())); err != nil {
		return err
	}

	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		childSrc := filepath.Join(src, entry.Name())
		childDst := filepath.Join(dst, entry.Name())
		childInfo, err := os.Lstat(childSrc)
		if err != nil {
			return err
		}
		switch {
		case fsys.KindLink.Matches(childInfo.Mode()):
			childKind := fileKind
			if c.opts.Symlinks == SymlinkFollow {
				targetInfo, err := os.Stat(childSrc)
				if err != nil {
					return err
				}
				if targetInfo.IsDir() {
					childKind = dirKind
				}
			}
			if err := c.copySymlink(childSrc, childDst, childKind); err != nil {
				return err
			}
		case childInfo.IsDir():
			if err := c.copyDirectoryTree(childSrc, childDst, childInfo); err != nil {
				return err
			}
		default:
			if err := c.copyRegularFile(childSrc, childDst, childInfo); err != nil {
				return err
			}
		}
	}
	return nil
}

func (c copier) prepareDestination(dst string) error {
	info, err := os.Lstat(dst)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	switch c.opts.Overwrite {
	case OverwriteFail:
		return fmt.Errorf("destination path %s already exists", dst)
	case OverwriteReplace:
		if info.IsDir() && !fsys.KindLink.Matches(info.Mode()) {
			return os.RemoveAll(dst)
		}
		return os.Remove(dst)
	default:
		return fmt.Errorf("unsupported overwrite policy %d", c.opts.Overwrite)
	}
}

func (opts Options) normalized() Options {
	if !opts.PreserveMode {
		if opts.FileMode == 0 {
			opts.FileMode = opts.DefaultFileMode
		}
		if opts.DirMode == 0 {
			opts.DirMode = opts.DefaultDirMode
		}
	}
	return opts
}

func (opts Options) fileMode(src os.FileMode) os.FileMode {
	if opts.PreserveMode {
		return src & os.ModePerm
	}
	return opts.FileMode
}

func (opts Options) dirMode(src ...os.FileMode) os.FileMode {
	if opts.PreserveMode {
		if len(src) != 0 {
			return src[0] & os.ModePerm
		}
		return opts.DefaultDirMode
	}
	return opts.DirMode
}
