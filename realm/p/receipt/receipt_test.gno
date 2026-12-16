package receipt

import (
	"crypto/sha256"
	"testing"
)

func TestStatusName(t *testing.T) {
	for status, want := range map[uint8]string{0: "unknown", 1: "available", 2: "deleted", 3: "account unavailable", 4: "unknown"} {
		if got := (Receipt{Status: status}).StatusName(); got != want {
			t.Fatalf("status %d: %q", status, got)
		}
	}
}

func TestTextCID(t *testing.T) {
	r := Receipt{Status: Available, TextHash: sha256.Sum256([]byte("Nous ne relèverons pas la TVA en 2027."))}
	// ipfs add --cid-version 1 --raw-leaves of the same text.
	if got := r.TextCID(); got != "bafkreibp6ujlnqzbetcb3stvqag7hmnsf3m255hyeu6yoayoumxfiw3veq" {
		t.Fatalf("TextCID: %s", got)
	}
	if (Receipt{Status: Deleted}).TextCID() != "" {
		t.Fatal("a deleted receipt has a text CID")
	}
}
