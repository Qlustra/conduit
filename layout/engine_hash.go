package layout

import (
	"encoding/hex"
	"fmt"
	"hash"
	"io"
)

// HashReader reads src into h and returns the digest bytes.
func HashReader(src io.Reader, h hash.Hash) ([]byte, error) {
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

// HashBytes returns the digest bytes for data.
//
// h must not be nil.
func HashBytes(data []byte, h hash.Hash) []byte {
	h.Reset()
	_, _ = h.Write(data)
	return h.Sum(nil)
}

// HashString returns the digest bytes for data.
//
// h must not be nil.
func HashString(data string, h hash.Hash) []byte {
	return HashBytes([]byte(data), h)
}

// HashHexBytes returns the digest for data as lowercase hex.
//
// h must not be nil.
func HashHexBytes(data []byte, h hash.Hash) string {
	return hex.EncodeToString(HashBytes(data, h))
}

// HashHexString returns the digest for data as lowercase hex.
//
// h must not be nil.
func HashHexString(data string, h hash.Hash) string {
	return HashHexBytes([]byte(data), h)
}

// HashHexReader reads src into h and returns the digest as lowercase hex.
func HashHexReader(src io.Reader, h hash.Hash) (string, error) {
	sum, err := HashReader(src, h)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(sum), nil
}
