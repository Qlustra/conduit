package layout

import "github.com/qlustra/conduit/internal/fsys"

// PathSafetyPolicy controls how mutating and observing operations treat
// symlinks encountered while resolving destination paths.
type PathSafetyPolicy uint8

const (
	// PathSafetyRejectSymlinkParents rejects existing symlink parents during
	// path resolution.
	PathSafetyRejectSymlinkParents PathSafetyPolicy = iota + 1

	// PathSafetyFollowSymlinks preserves the library's historical path-following
	// behavior.
	PathSafetyFollowSymlinks
)

type expectedNodeKind = fsys.Kind

const (
	expectFile = fsys.KindFile
	expectDir  = fsys.KindDir
	expectLink = fsys.KindLink
)

func (policy PathSafetyPolicy) toFSYS() fsys.Safety {
	switch policy {
	case PathSafetyRejectSymlinkParents:
		return fsys.RejectSymlinkParents
	case PathSafetyFollowSymlinks:
		return fsys.FollowSymlinks
	default:
		return fsys.Safety(policy)
	}
}

func validatePathSafetyPolicy(policy PathSafetyPolicy) error {
	return policy.toFSYS().Validate()
}

// Validate rejects unspecified and unknown path-safety policies.
func (policy PathSafetyPolicy) Validate() error { return validatePathSafetyPolicy(policy) }

func guardPathMutation(path string, policy PathSafetyPolicy, kind expectedNodeKind) error {
	_, err := fsys.Inspect(path, kind, policy.toFSYS())
	return err
}

func guardPathParents(path string, policy PathSafetyPolicy) error {
	return fsys.GuardParents(path, policy.toFSYS())
}

func guardNodeKind(path string, kind expectedNodeKind) error {
	return fsys.GuardKind(path, kind)
}
