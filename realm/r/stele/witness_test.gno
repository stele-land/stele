package stele

import (
	"chain"
	"strings"
	"testing"
)

const (
	witnessOwner = address("g1wdjkuer9wgc47h6lta047h6lta047h6l56jtjc")
	otherWallet  = address("g1wfjkx6tsd9jkuap3ta047h6lta047h6lkk20gv")
)

func TestRegisterWitness(cur realm, t *testing.T) {
	key := [32]byte{0x17, 0xaa}
	operator := strings.Repeat("é", 64)
	testing.SetOriginCaller(witnessOwner)
	testing.SetOriginSend(chain.NewCoins(chain.NewCoin("ugnot", 100_000_000)))
	RegisterWitness(cross(cur), key, operator)

	witness, exists := GetWitness(key)
	if !exists || witness != (Witness{Owner: witnessOwner, Operator: operator, Bond: 100_000_000}) {
		t.Fatalf("unexpected witness: %v, registered: %v", witness, exists)
	}

	testing.SetOriginCaller(otherWallet)
	requireWitnessAbort(t, revive(func() {
		RegisterWitness(cross(cur), key, "replacement")
	}), "witness key is already registered")
	if registered, _ := GetWitness(key); registered != witness {
		t.Fatal("duplicate registration changed the original entry")
	}
}

func TestRegisterWitnessRejectsInvalidCalls(cur realm, t *testing.T) {
	key := [32]byte{0x29, 0xbb}
	testing.SetOriginCaller(witnessOwner)
	for _, payment := range []chain.Coins{
		nil,
		chain.NewCoins(chain.NewCoin("ugnot", 99_999_999)),
		chain.NewCoins(chain.NewCoin("ugnot", 100_000_001)),
		chain.NewCoins(chain.NewCoin("ufoo", 100_000_000)),
		chain.NewCoins(chain.NewCoin("ufoo", 1), chain.NewCoin("ugnot", 100_000_000)),
	} {
		testing.SetOriginSend(payment)
		requireWitnessAbort(t, revive(func() {
			RegisterWitness(cross(cur), key, "operator")
		}), "send the exact witness bond in ugnot")
	}
	testing.SetOriginSend(chain.NewCoins(chain.NewCoin("ugnot", 100_000_000)))
	for _, operator := range []string{strings.Repeat("é", 65), "\xff"} {
		requireWitnessAbort(t, revive(func() {
			RegisterWitness(cross(cur), key, operator)
		}), "operator must be valid UTF-8 and at most 64 characters")
	}
	testing.SetRealm(testing.NewCodeRealm("gno.land/r/test/another"))
	requireWitnessAbort(t, revive(func() {
		RegisterWitness(cross(cur), key, "operator")
	}), "witness registration requires a direct wallet call")
	if _, exists := GetWitness(key); exists {
		t.Fatal("an invalid call registered a witness")
	}
}

func requireWitnessAbort(t *testing.T, reason any, want string) {
	t.Helper()
	if reason != want {
		t.Fatalf("abort: got %v, want %q", reason, want)
	}
}
