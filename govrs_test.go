package govrs

import (
	"strings"
	"testing"
)

// TestVersionLinks verifies the native bridge is linked and callable.
func TestVersionLinks(t *testing.T) {
	v := Version()
	if !strings.Contains(v, "govrs") {
		t.Fatalf("unexpected version string %q", v)
	}
}

// TestOpenMissingFile exercises the reader path against the real vrs library:
// opening a nonexistent file must fail with a non-nil error.
func TestOpenMissingFile(t *testing.T) {
	r, err := Open("/definitely/not/a/real/file.vrs")
	if err == nil {
		r.Close()
		t.Fatal("expected an error opening a missing file, got nil")
	}
}
