package attest

import "testing"

func TestVersion(t *testing.T) {
    if Version != "stele/v1" {
	t.Fatalf("unexpected version %q", Version)
    }
}
