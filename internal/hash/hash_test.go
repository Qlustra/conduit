package hash

import (
	"crypto/sha256"
	"strings"
	"testing"
)

func TestHashHelpers(t *testing.T) {
	data := "payload"
	wantBytes := sha256.Sum256([]byte(data))
	wantHex := "239f59ed55e737c77147cf55ad0c1b030b6d7ee748a7426952f9b852d5a935e5"

	if got := Bytes([]byte(data), sha256.New()); string(got) != string(wantBytes[:]) {
		t.Fatalf("Bytes() = %x, want %x", got, wantBytes)
	}
	if got := HexBytes([]byte(data), sha256.New()); got != wantHex {
		t.Fatalf("HexBytes() = %q, want %q", got, wantHex)
	}
	gotHex, err := HexReader(strings.NewReader(data), sha256.New())
	if err != nil || gotHex != wantHex {
		t.Fatalf("HexReader() = %q, %v, want %q", gotHex, err, wantHex)
	}
	if _, err := Reader(nil, sha256.New()); err == nil {
		t.Fatal("Reader(nil, h) = nil, want error")
	}
	if _, err := Reader(strings.NewReader(data), nil); err == nil {
		t.Fatal("Reader(r, nil) = nil, want error")
	}
}
