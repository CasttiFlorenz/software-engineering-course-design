package migrations

import "testing"

func TestVerifyLedger(t *testing.T) {
	entries, err := scripts.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	applied := map[string]string{}
	if verifyLedger(applied) == nil {
		t.Fatal("empty ledger reported ready")
	}
	for _, entry := range entries {
		version, _, checksum, err := readScript(entry.Name())
		if err != nil {
			t.Fatal(err)
		}
		applied[version] = checksum
	}
	if err := verifyLedger(applied); err != nil {
		t.Fatal(err)
	}
	for version := range applied {
		applied[version] = "changed"
		break
	}
	if verifyLedger(applied) == nil {
		t.Fatal("changed checksum reported ready")
	}
}
