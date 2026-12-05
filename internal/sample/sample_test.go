package sample

import (
	"testing"
	"time"
)

func TestGenerateIsDeterministic(t *testing.T) {
	when := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	first := Generate(7, 10, when)
	second := Generate(7, 10, when.Add(time.Hour))

	if first.Metadata.Checksum != second.Metadata.Checksum {
		t.Fatalf("checksum drift for identical seeds: %s != %s",
			first.Metadata.Checksum, second.Metadata.Checksum)
	}
	if len(first.Records) != 10 {
		t.Fatalf("expected 10 records, got %d", len(first.Records))
	}
	if first.Metadata.SchemaVersion != SchemaVersion {
		t.Fatalf("unexpected schema version %q", first.Metadata.SchemaVersion)
	}

	other := Generate(8, 10, when)
	if other.Metadata.Checksum == first.Metadata.Checksum {
		t.Fatal("different seeds must produce different checksums")
	}
}

func TestRecordsCarryContainerAndCause(t *testing.T) {
	payload := Generate(1, 20, time.Now())
	seenCauses := map[string]bool{}
	for _, rec := range payload.Records {
		if rec.ContainerID == "" || rec.ContainerPath == "" {
			t.Fatalf("record %s missing container attribution", rec.ID)
		}
		if rec.Selector == "" || rec.TargetID == "" {
			t.Fatalf("record %s missing target identity", rec.ID)
		}
		seenCauses[rec.Cause] = true
	}
	for _, cause := range knownCauses {
		if !seenCauses[cause] {
			t.Fatalf("expected sample to cover cause %q", cause)
		}
	}
}

func TestChecksumStableAcrossTimestamps(t *testing.T) {
	rec := Generate(3, 5, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)).Records
	got := Checksum(rec)
	if got == "" || len(got) != 64 {
		t.Fatalf("unexpected checksum %q", got)
	}
	if Checksum(rec) != got {
		t.Fatal("checksum must be stable for identical records")
	}
}
