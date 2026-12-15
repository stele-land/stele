package witness

import "testing"

func TestSignedPrefix(t *testing.T) {
	if SignedPrefix != "stele/v2" {
		t.Fatalf("unexpected prefix %q", SignedPrefix)
	}
}
