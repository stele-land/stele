package stele

import (
	"chain"
	"encoding/hex"
	"gno.land/p/stele/attest"
	"testing"
)

func TestQuorumUsesActiveRegistry(cur realm, t *testing.T) {
	// Reuse a known valid digest/signature pair to isolate registry checks.
	key, proof := registrationProofFixture(t)
	digest := registrationDigest(registrationChainID, registrationRealm, witnessOwner.String(), registrationOperator, key)
	block := append(key[:], proof[:]...)

	if quorumK != 3 || quorumN != 5 {
		t.Fatal("expected a default quorum of 3 out of 5")
	}
	defer func() {
		quorumK = 3
		quorumN = 5
		activeWitnessCount = 0
		delete(witnesses, key)
	}()
	quorumK = 1
	quorumN = 1
	if verifyQuorum(digest, block) {
		t.Fatal("unknown witness counted toward quorum")
	}
	witnesses[key] = Witness{Owner: witnessOwner, Bond: witnessBond}
	activeWitnessCount = 1
	if !verifyQuorum(digest, block) {
		t.Fatal("active witness did not count toward quorum")
	}

	testing.SetOriginCaller(witnessOwner)
	testing.SetOriginSend(nil)
	requireWitnessAbort(t, revive(func() {
		RegisterWitness(cross(cur), [32]byte{1}, "extra", [64]byte{})
	}), "witness committee is full")
	RequestWitnessExit(cross(cur), key)
	if activeWitnessCount != 0 {
		t.Fatal("exit did not free the committee seat")
	}
	if verifyQuorum(digest, block) {
		t.Fatal("exiting witness counted during withdrawal delay")
	}
}

func TestThreeOfFiveRegisteredWitnesses(cur realm, t *testing.T) {
	path := cur.PkgPath()
	if path != registrationRealm {
		t.Skip("registration proofs are bound to " + registrationRealm)
	}
	ctx := testing.GetContext()
	ctx.ChainID = registrationChainID
	oldAdmin := committeeAdmin
	defer func() { committeeAdmin = oldAdmin }()
	committeeAdmin = otherWallet
	testing.SetContext(ctx)
	// One wallet deliberately demonstrates that the threshold counts keys.
	testing.SetOriginCaller(witnessOwner)
	digest, err := attest.Digest(registrationChainID, path, 42, 1796126400, 2, "1", [32]byte{})
	if err != nil {
		t.Fatal(err)
	}
	var bundle []byte
	defer func() { activeWitnessCount = 0 }()
	var first [32]byte
	for i, encoded := range witnessVectors() {
		raw, err := hex.DecodeString(encoded)
		if err != nil || len(raw) != 160 {
			t.Fatal("invalid witness vector")
		}
		var key [32]byte
		var proof [64]byte
		copy(key[:], raw[:32])
		copy(proof[:], raw[32:96])
		testing.SetOriginCaller(committeeAdmin)
		testing.SetOriginSend(nil)
		AdmitWitness(cross(cur), key)
		testing.SetOriginCaller(witnessOwner)
		testing.SetOriginSend(chain.NewCoins(chain.NewCoin("ugnot", witnessBond)))
		RegisterWitness(cross(cur), key, registrationOperator, proof)
		defer delete(witnesses, key)
		if i == 0 {
			first = key
		}
		bundle = append(bundle, key[:]...)
		bundle = append(bundle, raw[96:]...)
	}
	testing.SetOriginSend(nil)
	if activeWitnessCount != 5 {
		t.Fatal("expected five active witnesses")
	}
	if verifyQuorum(digest, bundle[:2*96]) {
		t.Fatal("two witnesses reached quorum")
	}
	if !verifyQuorum(digest, bundle[:3*96]) {
		t.Fatal("three registered witnesses failed quorum")
	}
	RequestWitnessExit(cross(cur), first)
	if verifyQuorum(digest, bundle[:3*96]) {
		t.Fatal("exiting signer still counted")
	}
	if !verifyQuorum(digest, bundle[96:4*96]) {
		t.Fatal("remaining active signers failed quorum")
	}
}

// Go vectors: public key || registration proof || deleted receipt signature.
// Seeds are sha256("stele test witness N"), N = 1..5.
func witnessVectors() []string {
	return []string{
		"17aa9dd1f4c17864427106d6e1fb716a405b86b74930d654d6d67c9a7bdf96f85b6a7a92d040d6024b9b55a356cbce77fd51397990d5f67c4b558d2909c7860cc3dd4ca105c716ba724af6e0634e0158ed66a483b737cc4b75ada0a800e6420881f9dd8f55a4d3765eecf101cf50d206cd347e4f5534f284b085abeba0553d9a65cb033d4d40bea2d8459a6c77ff8d05eeb3d15bbbe7424ce76a39d379ed600d",
		"c4b5c7985e192f04f709a0f47e1a8b5c65743da6f6ecaf6022c025fd3b91140288b1cc9506a2596af0c2cb3a124d7c5e1f8719c26e46b78c8c123cd9501d0e40753f39409a410e66fa5dac4a7350a27268b4748eb4d5c9711cc1f4d76de59d0ef59937a71c5392cbbd04a42017cadedc9a1a9dec1f8abf9c8cedcea4548235ba4095ac6977d7ebbaeb576c975ee071033b9c9518057d988bce6a2e7831301d05",
		"cd46e09cae6cd6619038ac218da44048c560b1e37c58f6f353e72a0aec656d09695cdd756270c3504b4206da8e81479007cd4db0ed494670e3c3193b17ebcc721d3e6e9a513c6b90c15c90de3193ad0acbe9243154ea96d070929d91a30ccb00488f3ef1166e9332ebdba78c8af754fbcaa43f948e461783f3b2b1bebce127d7ab3cb5802e6d37c77db264696aa6a273da4dabbb4a44e02313e49b9413c9d407",
		"357724fcfc63b37be7fb4b5c627c85e8f4c5156e91f48e6224cb0ea0e27457cbf65bdea38129dbb68f98963726ef80d9e3611d68ab236a93eeb9b460d8fb38c53f7620dd25e3dec85a351e449da686ae2d4ddf8b36bca4f93327aac1cd607e04585f4064391a1b8cc384f3ca4963d0cc244c72cdfcb3098c0e1a8c99083a073f102dac683987090caee26537fe3e1bbb80826c0f469fb1cebe04cbd4322c5a04",
		"c56449010e979eab303a7a8d57aba879834d593bb0b05d81d09b3cfd3d6078308a1a7ce85973b83972ec98579aff0ad90aee03db3ba9a71aa9a08bff5e834c34ed614c67a49ff72a7498069f671d915caa61bad02c37346a2d12aa19e4892109c5609fe9bc73dc994a6c7034034c7119e1195ceac062ad748136f52512f47857543dfc3a01997f72a18a6bf4c18a8f3fb38be5c23fc8afe04c82f770c22d7a08",
	}
}
