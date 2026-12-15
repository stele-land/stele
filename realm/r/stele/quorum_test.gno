package stele

import "testing"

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
