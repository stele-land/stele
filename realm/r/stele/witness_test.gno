package stele

import (
	"chain"
	"chain/banker"
	"crypto/ed25519"
	"encoding/hex"
	"strings"
	"testing"
	"time"
)

const (
	witnessOwner = address("g1wdjkuer9wgc47h6lta047h6lta047h6l56jtjc")
	otherWallet  = address("g1wfjkx6tsd9jkuap3ta047h6lta047h6lkk20gv")

	registrationChainID  = "dev"
	registrationRealm    = "gno.land/r/stele/stele"
	registrationOperator = "témoin"
)

func TestRegisterWitnessWithProof(cur realm, t *testing.T) {
	if cur.PkgPath() != registrationRealm {
		t.Skip("the registration proof vector is signed for " + registrationRealm)
	}
	key, proof := registrationProofFixture(t)
	defer delete(witnesses, key)
	defer func() { activeWitnessCount = 0 }()

	const deposit = 100_000_000
	ctx := testing.GetContext()
	ctx.ChainID = registrationChainID
	oldAdmin := committeeAdmin
	defer func() { committeeAdmin = oldAdmin }()
	committeeAdmin = otherWallet
	testing.SetContext(ctx)
	testing.SetOriginCaller(witnessOwner)
	testing.SetOriginSend(chain.NewCoins(chain.NewCoin("ugnot", deposit)))

	requireWitnessAbort(t, revive(func() {
		RegisterWitness(cross(cur), key, registrationOperator, proof)
	}), "witness key is not admitted")
	testing.SetOriginCaller(committeeAdmin)
	testing.SetOriginSend(nil)
	AdmitWitness(cross(cur), key)
	testing.SetOriginCaller(witnessOwner)
	testing.SetOriginSend(chain.NewCoins(chain.NewCoin("ugnot", deposit)))
	RegisterWitness(cross(cur), key, registrationOperator, proof)
	if admissions[key] {
		t.Fatal("registration did not consume admission")
	}
	if activeWitnessCount != 1 {
		t.Fatal("registration did not occupy a committee seat")
	}

	want := Witness{Owner: witnessOwner, Operator: registrationOperator, Bond: deposit}
	if got, exists := GetWitness(key); !exists || got != want {
		t.Fatalf("GetWitness: got %v (exists: %v), want %v", got, exists, want)
	}
}

func TestGetWitnessAndRejectDuplicate(cur realm, t *testing.T) {
	key := [32]byte{0x17, 0xaa}
	operator := strings.Repeat("é", 64)
	witnesses[key] = Witness{Owner: witnessOwner, Operator: operator, Bond: 100_000_000}
	defer delete(witnesses, key)

	witness, exists := GetWitness(key)
	if !exists || witness != (Witness{Owner: witnessOwner, Operator: operator, Bond: 100_000_000}) {
		t.Fatalf("unexpected witness: %v, registered: %v", witness, exists)
	}

	testing.SetOriginCaller(otherWallet)
	testing.SetOriginSend(chain.NewCoins(chain.NewCoin("ugnot", 100_000_000)))
	requireWitnessAbort(t, revive(func() {
		RegisterWitness(cross(cur), key, "replacement", [64]byte{})
	}), "witness key is already registered")
	if registered, _ := GetWitness(key); registered != witness {
		t.Fatal("duplicate registration changed the original entry")
	}
}

func TestRegisterWitnessRejectsInvalidCalls(cur realm, t *testing.T) {
	key := [32]byte{0x29, 0xbb}
	admissions[key] = true
	defer delete(admissions, key)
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
			RegisterWitness(cross(cur), key, "operator", [64]byte{})
		}), "send the exact witness bond in ugnot")
	}
	testing.SetOriginSend(chain.NewCoins(chain.NewCoin("ugnot", 100_000_000)))
	for _, operator := range []string{strings.Repeat("é", 65), "\xff"} {
		requireWitnessAbort(t, revive(func() {
			RegisterWitness(cross(cur), key, operator, [64]byte{})
		}), "operator must be valid UTF-8 and at most 64 characters")
	}
	requireWitnessAbort(t, revive(func() {
		RegisterWitness(cross(cur), key, "operator", [64]byte{})
	}), "invalid witness registration proof")
	testing.SetRealm(testing.NewCodeRealm("gno.land/r/test/another"))
	requireWitnessAbort(t, revive(func() {
		RegisterWitness(cross(cur), key, "operator", [64]byte{})
	}), "witness registration requires a direct wallet call")
	if _, exists := GetWitness(key); exists {
		t.Fatal("an invalid call registered a witness")
	}
}

func TestRegistrationProofVector(t *testing.T) {
	key, proof := registrationProofFixture(t)
	digest := registrationDigest(registrationChainID, registrationRealm, witnessOwner.String(), registrationOperator, key)
	if got := hex.EncodeToString(digest[:]); got != "aea765155b8148dc790f7559094af50212883831ee25a1f6a044fe999c365bd9" {
		t.Fatalf("unexpected registration digest: %s", got)
	}
	if !ed25519.Verify(key[:], digest[:], proof[:]) {
		t.Fatal("reference proof rejected")
	}
	for _, changed := range [][32]byte{
		registrationDigest("onyx-1", registrationRealm, witnessOwner.String(), registrationOperator, key),
		registrationDigest(registrationChainID, registrationRealm+"/v2", witnessOwner.String(), registrationOperator, key),
		registrationDigest(registrationChainID, registrationRealm, otherWallet.String(), registrationOperator, key),
		registrationDigest(registrationChainID, registrationRealm, witnessOwner.String(), "another operator", key),
	} {
		if ed25519.Verify(key[:], changed[:], proof[:]) {
			t.Fatal("proof accepted with altered registration fields")
		}
	}
}

func registrationProofFixture(t *testing.T) ([32]byte, [64]byte) {
	t.Helper()
	var key [32]byte
	var proof [64]byte
	keyBytes, err := hex.DecodeString("17aa9dd1f4c17864427106d6e1fb716a405b86b74930d654d6d67c9a7bdf96f8")
	if err != nil || len(keyBytes) != len(key) {
		t.Fatal("invalid public key fixture")
	}
	copy(key[:], keyBytes)
	proofBytes, err := hex.DecodeString("5b6a7a92d040d6024b9b55a356cbce77fd51397990d5f67c4b558d2909c7860cc3dd4ca105c716ba724af6e0634e0158ed66a483b737cc4b75ada0a800e64208")
	if err != nil || len(proofBytes) != len(proof) {
		t.Fatal("invalid proof fixture")
	}
	copy(proof[:], proofBytes)
	return key, proof
}

func TestWitnessExitAndWithdrawal(cur realm, t *testing.T) {
	key := [32]byte{0x38, 0xcc}
	const deposit = 100_000_000
	bond := chain.NewCoins(chain.NewCoin("ugnot", deposit))
	realmAddress := cur.Address()
	testing.SetOriginCaller(witnessOwner)
	// Seed a bonded witness independently of the test package's deployment path.
	witnesses[key] = Witness{Owner: witnessOwner, Operator: "operator", Bond: deposit}
	activeWitnessCount = 1
	testing.IssueCoins(realmAddress, bond)
	bank := banker.NewReadonlyBanker()
	startingBalance := bank.GetCoin(witnessOwner, "ugnot")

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
