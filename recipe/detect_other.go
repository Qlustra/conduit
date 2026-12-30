//go:build !unix

package recipe

type deviceTracker struct{}

func (*deviceTracker) step(string) (bool, error) {
	return false, nil
}
