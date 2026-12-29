// Package hash provides tucked-away digest helpers backing domain Handler hash methods.
package hash

import (
	"encoding/hex"
	"fmt"
	"hash"
	"io"
)

// Reader reads src into h and returns the digest bytes.
func Reader(src io.Reader, h hash.Hash) ([]byte, error) {
	if src == nil {
		return nil, fmt.Errorf("hash source must not be nil")
	}
	if h == nil {
		return nil, fmt.Errorf("hash must not be nil")
	}
	h.Reset()
	if _, err := io.Copy(h, src); err != nil {
		return nil, err
	}
	return h.Sum(nil), nil
}

// HexReader reads src into h and returns the lowercase hex digest.
func HexReader(src io.Reader, h hash.Hash) (string, error) {
	sum, err := Reader(src, h)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(sum), nil
}

// Bytes returns the digest bytes for data using non-nil h.
func Bytes(data []byte, h hash.Hash) []byte {
	h.Reset()
	_, _ = h.Write(data)
	return h.Sum(nil)
}

// HexBytes returns the lowercase hex digest for data using non-nil h.
func HexBytes(data []byte, h hash.Hash) string {
	return hex.EncodeToString(Bytes(data, h))
}
