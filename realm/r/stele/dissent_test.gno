package stele

import (
	"chain"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

const otherText = "Nous relèverons la TVA en 2027."

// deletedAtAvailableBlocks are pubkey || signature of the five test witnesses
// for capture 42, window 1796040000, status deleted, normVersion "1".
func deletedAtAvailableBlocks() []string {
	return []string{
		"17aa9dd1f4c17864427106d6e1fb716a405b86b74930d654d6d67c9a7bdf96f8362550e5c7c0e14e64458cf372c44f24e78feeb52fd83afc89a527d1c8f199a932fd48c213371a0af879d72927f0a31ed1da0c4bfaed3d60b6eb527cb70ae70c",
		"c4b5c7985e192f04f709a0f47e1a8b5c65743da6f6ecaf6022c025fd3b91140254403c927790df77bcbc58f5963b1cda0d300cc450d03936656e186d242b44aaa05f694d363cb4bb7c75feefc2b0dacb8d3187aa3ce8245e0531817f9e2b3704",
		"cd46e09cae6cd6619038ac218da44048c560b1e37c58f6f353e72a0aec656d09858379811cc74ed581007aaabddd1ee9044f55439bf7779f5065527d62c68c3d240cf96672fe93c6c58b8110a768c46cbafb5eef61aa2ee825304568bccb9609",
		"357724fcfc63b37be7fb4b5c627c85e8f4c5156e91f48e6224cb0ea0e27457cb340f4e974d193c3f66d893080b3716547f46b600a6ce9705e6f200d375bd05b8c913e12c8390a5cd1e43a13036fb19161bc0c260eca3a7567ae27983ec1f9f01",
		"c56449010e979eab303a7a8d57aba879834d593bb0b05d81d09b3cfd3d6078302be0e9e1074b4d4618831e175a045cded73bff636b69f2db64ded5f282829492dd886fc5d5885c31823fe74b8dd56a19dbf01d7d4b575533f71f6a9de0bc4600",
	}
}

// otherTextBlocks are the same witnesses signing otherText as available in
// that window.
func otherTextBlocks() []string {
	return []string{
		"17aa9dd1f4c17864427106d6e1fb716a405b86b74930d654d6d67c9a7bdf96f829dfb55ccbd407de3cd800ae596572c3885ce3d9cf2565a9747bba69ef88ec1955d15d1f5edceccf81ea38819589b3a1adeb20fa55dbecd8da9bce885971030a",
		"c4b5c7985e192f04f709a0f47e1a8b5c65743da6f6ecaf6022c025fd3b911402a268d3bccb3ad99295f2c86bf76c7e983a3e342e2100379ff59b5acab892ce9d18d8e9039d3a3f6a01257668df22bdf6bc920c92a7cbb1e5a5fd30bcd5fefe0e",
		"cd46e09cae6cd6619038ac218da44048c560b1e37c58f6f353e72a0aec656d094dd312797004ccdbe92d9142e977bf54897f747124cbad77e2d8264b8d4aa7ef2499c5dc0353b956ebc6cb6b69059dbb386ab3a80004a1551596eabe919f7005",
		"357724fcfc63b37be7fb4b5c627c85e8f4c5156e91f48e6224cb0ea0e27457cb5c04374426917e3c329135b1a90f4e38b3b6b3ba900050714377f9cd1d8763cf223f711e5fa85563a881a925ed9e3ea2b8ea36a889f300c0999d6f288c658c09",
		"c56449010e979eab303a7a8d57aba879834d593bb0b05d81d09b3cfd3d6078303e8dd2a717673dd714d8ea8020775b3a6b3e975ca92428202dff3b9c5c2c3aca556fb52bb44a90b9cfbd9496edbcacca817bc7e3995f5bec1ac505b459b04a0d",
	}
}

func TestSubmitAttestationRecordsDissents(cur realm, t *testing.T) {
	defer setupReceipts(cur, t, "page")()
	setCaptureTime(t, availableWindow)
	SubmitReceipt(cross(cur), receiptCaptureID, availableWindow, 1, "1", availableHash(), "", bundle(t, availableBlocks()[:3]))
	if Dissents(receiptCaptureID, availableWindow) != "" {
		t.Fatal("a new receipt has dissents")
	}

	setCaptureTime(t, availableWindow+dissentPeriod-1)
	deleted := bundle(t, deletedAtAvailableBlocks()[3:4])
	other := bundle(t, otherTextBlocks()[4:5])
	SubmitAttestation(cross(cur), receiptCaptureID, availableWindow, 2, "1", [32]byte{}, deleted)
	SubmitAttestation(cross(cur), receiptCaptureID, availableWindow, 1, "1", sha256.Sum256([]byte(otherText)), other)

	want := "2 1 " + strings.Repeat("00", 32) + " " + deletedAtAvailableBlocks()[3] + "\n" +
		"1 1 " + hexHash(otherText) + " " + otherTextBlocks()[4] + "\n"
	if got := Dissents(receiptCaptureID, availableWindow); got != want {
		t.Fatalf("Dissents:\n%s\nwant:\n%s", got, want)
	}
	requireWitnessAbort(t, revive(func() {
		SubmitAttestation(cross(cur), receiptCaptureID, availableWindow, 1, "1", sha256.Sum256([]byte(otherText)), bundle(t, otherTextBlocks()[3:4]))
	}), "witness already dissented on this receipt")
	if !strings.HasPrefix(Receipts(receiptCaptureID, 0, 100), "1796040000 1 1 ") || strings.Count(Receipts(receiptCaptureID, 0, 100), "\n") != 1 {
		t.Fatal("a dissent changed the receipts")
	}
}

func TestSubmitAttestationRejectsInvalidDissents(cur realm, t *testing.T) {
	defer setupReceipts(cur, t, "page")()
	setCaptureTime(t, availableWindow)
	SubmitReceipt(cross(cur), receiptCaptureID, availableWindow, 1, "1", availableHash(), "", bundle(t, availableBlocks()[:3]))
	deleted := bundle(t, deletedAtAvailableBlocks()[3:4])

	for _, tc := range []struct {
		id     uint64
		window int64
		status uint8
		hash   [32]byte
		block  []byte
		want   string
	}{
		{7, availableWindow, 2, [32]byte{}, deleted, "unknown capture"},
		{receiptCaptureID, availableWindow + captureWindow, 2, [32]byte{}, deleted, "unknown receipt"},
		{receiptCaptureID, availableWindow, 4, [32]byte{}, deleted, "invalid receipt status"},
		{receiptCaptureID, availableWindow, 2, availableHash(), deleted, "text hash must be set only for an available text"},
		{receiptCaptureID, availableWindow, 1, availableHash(), bundle(t, availableBlocks()[3:4]), "attestation agrees with the certified receipt"},
		{receiptCaptureID, availableWindow, 2, [32]byte{}, deleted[:95], "attestation must be one 96-byte block"},
		{receiptCaptureID, availableWindow, 2, [32]byte{}, append(append([]byte(nil), deleted...), deleted...), "attestation must be one 96-byte block"},
		{receiptCaptureID, availableWindow, 2, [32]byte{}, bundle(t, deletedAtAvailableBlocks()[0:1]), "witness signed the certified receipt"},
		{receiptCaptureID, availableWindow, 3, [32]byte{}, deleted, "invalid attestation signature"},
	} {
		requireWitnessAbort(t, revive(func() {
			SubmitAttestation(cross(cur), tc.id, tc.window, tc.status, "1", tc.hash, tc.block)
		}), tc.want)
	}

	stranger := append([]byte(nil), deleted...)
	stranger[0] ^= 1
	requireWitnessAbort(t, revive(func() {
		SubmitAttestation(cross(cur), receiptCaptureID, availableWindow, 2, "1", [32]byte{}, stranger)
	}), "attestation is not from an active witness")
	var key [32]byte
	copy(key[:], deleted[:32])
	exited := witnesses[key]
	exited.WithdrawAfter = availableWindow + 86400
	witnesses[key] = exited
	requireWitnessAbort(t, revive(func() {
		SubmitAttestation(cross(cur), receiptCaptureID, availableWindow, 2, "1", [32]byte{}, deleted)
	}), "attestation is not from an active witness")
	exited.WithdrawAfter = 0
	witnesses[key] = exited

	setCaptureTime(t, availableWindow+dissentPeriod)
	requireWitnessAbort(t, revive(func() {
		SubmitAttestation(cross(cur), receiptCaptureID, availableWindow, 2, "1", [32]byte{}, deleted)
	}), "dissent period of this window is over")
	setCaptureTime(t, availableWindow)

	testing.SetOriginSend(chain.NewCoins(chain.NewCoin("ugnot", 1)))
	requireWitnessAbort(t, revive(func() {
		SubmitAttestation(cross(cur), receiptCaptureID, availableWindow, 2, "1", [32]byte{}, deleted)
	}), "attestation submission does not accept a payment")
	testing.SetOriginSend(nil)

	testing.SetRealm(testing.NewCodeRealm("gno.land/r/test/another"))
	requireWitnessAbort(t, revive(func() {
		SubmitAttestation(cross(cur), receiptCaptureID, availableWindow, 2, "1", [32]byte{}, deleted)
	}), "attestation submission requires a direct wallet call")

	if Dissents(receiptCaptureID, availableWindow) != "" {
		t.Fatal("an invalid dissent was stored")
	}
	requirePanic(t, func() { Dissents(7, availableWindow) }, "unknown capture")
	requirePanic(t, func() { Dissents(receiptCaptureID, deletedWindow) }, "unknown receipt")
}

func hexHash(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}
