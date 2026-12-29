//go:build !unix

package fsys

func isCrossDeviceError(error) bool {
	return false
}
