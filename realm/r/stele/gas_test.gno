package stele

import (
	"encoding/hex"
	"testing"

	"gno.land/p/stele/attest"
)

// Compare identical setup with one, two and three successful checks.
// See docs/GAS.md for the subtraction and fee calculation.
func TestGasEd1(t *testing.T)     { measureGas(t, 1, 0) }
func TestGasEd2(t *testing.T)     { measureGas(t, 2, 0) }
func TestGasEd3(t *testing.T)     { measureGas(t, 3, 0) }
func TestGasQuorum1(t *testing.T) { measureGas(t, 0, 1) }
func TestGasQuorum2(t *testing.T) { measureGas(t, 0, 2) }
func TestGasQuorum3(t *testing.T) { measureGas(t, 0, 3) }

func measureGas(t *testing.T, ed, quorum int) {
	digest, err := attest.Digest(registrationChainID, registrationRealm, 42, 1796126400, 2, "1", [32]byte{})
	if err != nil {
		t.Fatal(err)
	}
	var keys [5][32]byte
	var sigs [5][64]byte
	var bundle []byte
	for i, encoded := range witnessVectors() {
		raw, err := hex.DecodeString(encoded)
		if err != nil || len(raw) != 160 {
			t.Fatal("invalid fixture")
		}
		copy(keys[i][:], raw[:32])
		copy(sigs[i][:], raw[96:])
		witnesses[keys[i]] = Witness{Owner: witnessOwner, Bond: witnessBond}
		defer delete(witnesses, keys[i])
		if i < 3 {
			bundle = append(bundle, keys[i][:]...)
			bundle = append(bundle, sigs[i][:]...)
		}
	}
	for i := 0; i < ed; i++ {
		if !attest.Verify(keys[0], digest, sigs[0]) || !attest.Verify(keys[1], digest, sigs[1]) || !attest.Verify(keys[2], digest, sigs[2]) {
			t.Fatal("invalid signature")
		}
	}
	for i := 0; i < quorum; i++ {
		if !verifyQuorum(digest, bundle) {
			t.Fatal("quorum rejected")
		}
	}
}
