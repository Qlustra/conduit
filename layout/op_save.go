package layout

import "errors"

// Saver writes its current content to disk under the supplied operation context.
type Saver interface {
	Save(Context) (ResultCode, error)
}

var (
	ErrSaveConflict     = errors.New("save baseline diverged from disk")
	ErrSaveUnverifiable = errors.New("save baseline lacks selected evidence")
	ErrSaveNoTarget     = errors.New("link has no cached target")
)
