package stele

import (
	"chain"
	"chain/banker"
	"testing"
	"time"
)

func TestCommitteeAdministration(cur realm, t *testing.T) {
	key := [32]byte{42}
	realmAddress := cur.Address()
	old := committeeAdmin
	defer func() { committeeAdmin = old }()
	committeeAdmin = otherWallet
	testing.SetOriginCaller(witnessOwner)
	testing.SetOriginSend(nil)
	requireWitnessAbort(t, revive(func() { AdmitWitness(cross(cur), key) }), "committee administration requires the deployer wallet")
	testing.SetOriginCaller(otherWallet)
	testing.SetOriginSend(chain.NewCoins(chain.NewCoin("ugnot", 1)))
	requireWitnessAbort(t, revive(func() { AdmitWitness(cross(cur), key) }), "committee administration does not accept a payment")
	testing.SetOriginCaller(committeeAdmin)
	testing.SetOriginSend(nil)
	AdmitWitness(cross(cur), key)
	EvictWitness(cross(cur), key)
	if admissions[key] {
		t.Fatal("pending admission survived revocation")
	}

	witnesses[key] = Witness{Owner: witnessOwner, Bond: witnessBond}
	activeWitnessCount = 1
	bank := banker.NewReadonlyBanker()
	before := bank.GetCoin(witnessOwner, witnessBondDenom)
	testing.IssueCoins(realmAddress, chain.NewCoins(chain.NewCoin("ugnot", witnessBond)))
	testing.SetOriginCaller(witnessOwner)
	requireWitnessAbort(t, revive(func() { EvictWitness(cross(cur), key) }), "committee administration requires the deployer wallet")
	testing.SetOriginCaller(otherWallet)
	EvictWitness(cross(cur), key)
	w := witnesses[key]
	if activeWitnessCount != 0 || isActiveWitness(key) || w.WithdrawAfter != time.Now().Unix()+witnessExitDelaySeconds || w.Owner != witnessOwner || w.Bond != witnessBond {
		t.Fatal("invalid evicted witness state")
	}
	requireWitnessAbort(t, revive(func() { EvictWitness(cross(cur), key) }), "witness exit already requested")
	requireWitnessAbort(t, revive(func() { WithdrawWitnessBond(cross(cur), key) }), "witness registration is not owned by caller")
	testing.SetOriginCaller(witnessOwner)
	requireWitnessAbort(t, revive(func() { WithdrawWitnessBond(cross(cur), key) }), "witness bond is not withdrawable yet")
	ctx := testing.GetContext()
	ctx.Time = time.Unix(w.WithdrawAfter, 0)
	testing.SetContext(ctx)
	WithdrawWitnessBond(cross(cur), key)
	if bank.GetCoin(witnessOwner, witnessBondDenom) != before+witnessBond {
		t.Fatal("depositor did not receive full bond")
	}
	if _, ok := GetWitness(key); ok || admissions[key] || activeWitnessCount != 0 {
		t.Fatal("eviction did not complete")
	}
}
