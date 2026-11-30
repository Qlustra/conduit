package layout

import (
	"path/filepath"
	"strings"
)

func splitBaseExt(base string) (stem string, ext string) {
	switch base {
	case "", ".", "..":
		return base, ""
	}

	if strings.HasPrefix(base, ".") && strings.Count(base, ".") == 1 {
		return base, ""
	}

	ext = filepath.Ext(base)
	return base[:len(base)-len(ext)], ext
}
