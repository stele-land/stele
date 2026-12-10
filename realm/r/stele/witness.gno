package stele

import (
	"chain/runtime"
	"chain/runtime/unsafe"
	"unicode/utf8"
)

const (
	witnessBondDenom  = "ugnot"
	maxOperatorLength = 64
)

var witnessBond int64 = 100_000_000
var witnesses = make(map[[32]byte]Witness)

// Witness records an operator and the wallet that deposited its bond.
type Witness struct {
	Owner    address
	Operator string
	Bond     int64
}

// RegisterWitness registers a public key and takes the exact bond in ugnot.
func RegisterWitness(cur realm, pubkey [32]byte, operator string) {
	caller := cur.Previous()
	if !caller.IsUserCall() {
		panic("witness registration requires a direct wallet call")
	}
	if !utf8.ValidString(operator) || utf8.RuneCountInString(operator) > maxOperatorLength {
		panic("operator must be valid UTF-8 and at most 64 characters")
	}
	if _, exists := witnesses[pubkey]; exists {
		panic("witness key is already registered")
	}

	sent := unsafe.OriginSend()
	if len(sent) != 1 || sent[0].Denom != witnessBondDenom || sent[0].Amount != witnessBond {
		panic("send the exact witness bond in ugnot")
	}
	runtime.AssertOriginCall()
	witnesses[pubkey] = Witness{Owner: caller.Address(), Operator: operator, Bond: sent[0].Amount}
}

// GetWitness returns the public registration and whether it exists.
func GetWitness(pubkey [32]byte) (Witness, bool) {
	witness, exists := witnesses[pubkey]
	return witness, exists
}
