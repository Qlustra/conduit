package layout

import (
	"github.com/qlustra/conduit/internal/fsys"
	"github.com/qlustra/conduit/policy"
)

type expectedNodeKind = fsys.Kind

const (
	expectFile = fsys.KindFile
	expectDir  = fsys.KindDir
	expectLink = fsys.KindLink
)

func guardPathMutation(path string, safety policy.PathSafety, kind expectedNodeKind) error {
	_, err := fsys.Inspect(path, kind, safety)
	return err
}

func guardPathParents(path string, safety policy.PathSafety) error {
	return fsys.GuardParents(path, safety)
}

func guardNodeKind(path string, kind expectedNodeKind) error {
	return fsys.GuardKind(path, kind)
}
