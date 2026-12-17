package stele

// WitnessRecord is what a witness key did: the receipts it signed, the
// dissents it filed and what it earned. It outlives the registration, so a
// slashed witness keeps its record.
type WitnessRecord struct {
	Receipts      int
	Dissents      int
	Earned        int64 // ugnot paid from capture escrows.
	LastCaptureID uint64
	LastWindow    int64 // the last receipt it signed, or zero.
}

var witnessRecords = make(map[[32]byte]*WitnessRecord)

func witnessRecord(key [32]byte) *WitnessRecord {
	record, ok := witnessRecords[key]
	if !ok {
		record = &WitnessRecord{}
		witnessRecords[key] = record
	}
	return record
}

// recordSigners counts a certified receipt for each of its signers.
func recordSigners(captureID uint64, windowStart int64, attestations []byte) {
	for i := 0; i+96 <= len(attestations); i += 96 {
		var key [32]byte
		copy(key[:], attestations[i:i+32])
		record := witnessRecord(key)
		record.Receipts++
		record.LastCaptureID, record.LastWindow = captureID, windowStart
	}
}
