package stele

import (
	"chain"
	"chain/banker"
	"strings"
	"testing"
	"time"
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

func TestWitnessExitAndWithdrawal(cur realm, t *testing.T) {
	key := [32]byte{0x38, 0xcc}
	const deposit = 100_000_000
	bond := chain.NewCoins(chain.NewCoin("ugnot", deposit))
	realmAddress := cur.Address()
	testing.SetOriginCaller(witnessOwner)
	testing.SetOriginSend(bond)
	// A real MsgCall credits -send to the realm before entering RegisterWitness.
	testing.IssueCoins(realmAddress, bond)
	bank := banker.NewReadonlyBanker()
	startingBalance := bank.GetCoin(witnessOwner, "ugnot")
	RegisterWitness(cross(cur), key, "operator")
	testing.SetOriginSend(nil)

	requireWitnessAbort(t, revive(func() {
		WithdrawWitnessBond(cross(cur), key)
	}), "witness bond is not withdrawable yet")
	testing.SetOriginCaller(otherWallet)
	requireWitnessAbort(t, revive(func() {
		RequestWitnessExit(cross(cur), key)
	}), "witness registration is not owned by caller")

	testing.SetOriginCaller(witnessOwner)
	exitTime := time.Now().Unix()
	RequestWitnessExit(cross(cur), key)
	exiting, exists := GetWitness(key)
	if !exists || exiting.WithdrawAfter != exitTime+24*60*60 || exiting.Bond != deposit {
		t.Fatalf("unexpected exiting witness: %v", exiting)
	}
	requireWitnessAbort(t, revive(func() {
		RequestWitnessExit(cross(cur), key)
	}), "witness exit already requested")

	ctx := testing.GetContext()
	ctx.Time = time.Unix(exiting.WithdrawAfter-1, 0)
	testing.SetContext(ctx)
	requireWitnessAbort(t, revive(func() {
		WithdrawWitnessBond(cross(cur), key)
	}), "witness bond is not withdrawable yet")
	ctx.Time = time.Unix(exiting.WithdrawAfter, 0)
	testing.SetContext(ctx)
	testing.SetOriginCaller(otherWallet)
	requireWitnessAbort(t, revive(func() {
		WithdrawWitnessBond(cross(cur), key)
	}), "witness registration is not owned by caller")

	testing.SetOriginCaller(witnessOwner)
	defer func() { witnessBond = deposit }()
	witnessBond = deposit * 2
	WithdrawWitnessBond(cross(cur), key)
	if _, exists := GetWitness(key); exists {
		t.Fatal("withdrawal left an entry in the registry")
	}
	requireWitnessAbort(t, revive(func() {
		WithdrawWitnessBond(cross(cur), key)
	}), "witness registration is not owned by caller")
	if balance := bank.GetCoin(witnessOwner, "ugnot"); balance != startingBalance+deposit {
		t.Fatalf("owner balance: got %d, want %d", balance, startingBalance+deposit)
	}
	if balance := bank.GetCoin(realmAddress, "ugnot"); balance != 0 {
		t.Fatalf("realm still holds %d ugnot after withdrawal", balance)
	}
}

func requireWitnessAbort(t *testing.T, reason any, want string) {
	t.Helper()
	if reason != want {
		t.Fatalf("abort: got %v, want %q", reason, want)
	}
}
