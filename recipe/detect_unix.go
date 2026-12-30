//go:build unix

package recipe

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

type deviceTracker struct {
	initialized bool
	startDev    uint64
}

var pathDevice = defaultPathDevice

func defaultPathDevice(path string) (uint64, bool, error) {
	info, err := os.Lstat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return 0, false, nil
		}
		return 0, false, err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, false, nil
	}
	return uint64(st.Dev), true, nil
}

func (d *deviceTracker) step(path string) (crossed bool, err error) {
	dev, ok, err := pathDevice(path)
	if err != nil {
		return false, fmt.Errorf("inspect filesystem boundary at %s: %w", path, err)
	}
	if !ok {
		return false, nil
	}
	if !d.initialized {
		d.startDev = dev
		d.initialized = true
		return false, nil
	}
	return dev != d.startDev, nil
}
