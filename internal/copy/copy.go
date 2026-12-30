// Package copy provides safe recursive file and directory copying built on internal/fsys.
package copy

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/qlustra/conduit/internal/fsys"
	"github.com/qlustra/conduit/policy"
)

// Options configures file and directory copy execution.
type Options struct {
	Overwrite       policy.CopyOverwrite
	Symlinks        policy.CopySymlink
	Safety          policy.PathSafety
	PreserveMode    bool
	FileMode        os.FileMode
	DirMode         os.FileMode
	DefaultFileMode os.FileMode
	DefaultDirMode  os.FileMode
}

// Validate rejects invalid safety, overwrite, or symlink policies.
func (opts Options) Validate() error {
	if err := opts.Safety.Validate(); err != nil {
		return err
	}
	if err := opts.Symlinks.Validate(); err != nil {
		return err
	}
	return opts.Overwrite.Validate()
}

// File copies a single file (or symlink per policy) from src onto dst.
func File(src, dst string, opts Options) error {
	if err := opts.Validate(); err != nil {
		return err
	}
	if src == "" {
		return fmt.Errorf("source path must not be empty")
	}
	if dst == "" {
		return fmt.Errorf("destination path must not be empty")
	}
	dst = filepath.Clean(dst)
	if fsys.SamePath(src, dst) {
		return fmt.Errorf("source and destination must differ: %s", src)
	}
	if _, err := fsys.Inspect(src, fsys.KindFile, opts.Safety); err != nil {
		return err
	}
	if srcCanon, dstCanon, err := canonicalPair(src, dst); err == nil && fsys.SamePath(srcCanon, dstCanon) {
		return fmt.Errorf("source and destination must differ: %s", src)
	}
	return newCopier(opts).copyFile(src, dst)
}

// Dir copies a directory tree from src onto dst.
func Dir(src, dst string, opts Options) error {
	if err := opts.Validate(); err != nil {
		return err
	}
	if src == "" {
		return fmt.Errorf("source path must not be empty")
	}
	if dst == "" {
		return fmt.Errorf("destination path must not be empty")
	}
	dst = filepath.Clean(dst)
	if fsys.SamePath(src, dst) {
		return fmt.Errorf("source and destination must differ: %s", src)
	}
	if fsys.PathWithin(dst, src) {
		return fmt.Errorf("destination path %s must not be inside source directory %s", dst, src)
	}
	if _, err := fsys.Inspect(src, fsys.KindDir, opts.Safety); err != nil {
		return err
	}
	srcCanon, dstCanon, err := canonicalPair(src, dst)
	if err != nil {
		return err
	}
	if fsys.SamePath(srcCanon, dstCanon) {
		return fmt.Errorf("source and destination must differ: %s", src)
	}
	if fsys.PathWithin(dstCanon, srcCanon) {
		return fmt.Errorf("destination path %s must not be inside source directory %s", dst, src)
	}
	return newCopier(opts).copyDir(src, dst)
}

func canonicalPair(src, dst string) (string, string, error) {
	srcCanon, err := resolveCanonicalPath(src)
	if err != nil {
		return "", "", err
	}
	dstCanon, err := resolveCanonicalPath(dst)
	if err != nil {
		return "", "", err
	}
	return srcCanon, dstCanon, nil
}

// resolveCanonicalPath returns an absolute path with any symlinks in its
// longest existing prefix resolved, preserving non-existent trailing segments.
func resolveCanonicalPath(p string) (string, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	cur := abs
	var tail []string
	for {
		resolved, err := filepath.EvalSymlinks(cur)
		if err == nil {
			parts := make([]string, 0, len(tail)+1)
			parts = append(parts, resolved)
			for i := len(tail) - 1; i >= 0; i-- {
				parts = append(parts, tail[i])
			}
			return filepath.Clean(filepath.Join(parts...)), nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return abs, nil
		}
		tail = append(tail, filepath.Base(cur))
		cur = parent
	}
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
	case policy.CopySymlinkPreserve:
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

	case policy.CopySymlinkFollow:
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

	case policy.CopySymlinkReject:
		return fmt.Errorf("source path %s contains a symlink", src)

	default:
		return c.opts.Symlinks.Validate()
	}
}

func (c copier) copyRegularFile(src, dst string, info os.FileInfo) (err error) {
	if !info.Mode().IsRegular() {
		return fmt.Errorf("source path %s is not a regular file", src)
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
	flags := os.O_CREATE | os.O_WRONLY | os.O_TRUNC
	if c.opts.Overwrite == policy.CopyOverwriteFail {
		flags = os.O_CREATE | os.O_WRONLY | os.O_EXCL
	}
	out, err := os.OpenFile(dst, flags, mode)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	var chmodErr error
	if copyErr == nil {
		chmodErr = out.Chmod(mode)
	}
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	if chmodErr != nil {
		return chmodErr
	}
	return closeErr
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
			if c.opts.Symlinks == policy.CopySymlinkFollow {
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
		case childInfo.Mode().IsRegular():
			if err := c.copyRegularFile(childSrc, childDst, childInfo); err != nil {
				return err
			}
		default:
			return fmt.Errorf("source path %s is not a regular file, directory, or symlink", childSrc)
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
	case policy.CopyOverwriteFail:
		return fmt.Errorf("destination path %s already exists", dst)
	case policy.CopyOverwriteReplace:
		if info.IsDir() && !fsys.KindLink.Matches(info.Mode()) {
			return os.RemoveAll(dst)
		}
		return os.Remove(dst)
	default:
		return c.opts.Overwrite.Validate()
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
