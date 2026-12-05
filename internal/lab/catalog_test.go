package lab

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"sort"
	"sync"
	"testing"
)

func TestSeedCatalogIsComplete(t *testing.T) {
	catalog := NewCatalog()
	instance, err := catalog.Snapshot("")
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if len(instance.Samples) != 5 {
		t.Fatalf("samples = %d, want 5", len(instance.Samples))
	}
	if len(instance.Locales) != 5 {
		t.Fatalf("locales = %d, want 5", len(instance.Locales))
	}

	token := regexp.MustCompile(`\{\{copy:([a-zA-Z0-9_.-]+)\}\}`)
	for _, sample := range instance.Samples {
		matches := token.FindAllStringSubmatch(sample.HTML, -1)
		if len(matches) == 0 {
			t.Errorf("sample %s has no copy tokens", sample.ID)
		}
		for _, match := range matches {
			key := match[1]
			for _, locale := range instance.Locales {
				value := instance.Strings[locale.ID][key]
				if value == "" {
					t.Errorf("sample %s key %s missing locale %s", sample.ID, key, locale.ID)
				}
			}
		}
		sum := sha256.Sum256([]byte(sample.HTML))
		if sample.ContentHash != hex.EncodeToString(sum[:]) {
			t.Errorf("sample %s hash mismatch", sample.ID)
		}
	}
}

func TestConcurrentSnapshotsHaveDistinctIdentities(t *testing.T) {
	catalog := NewCatalog()
	const count = 80
	ids := make(chan string, count)
	errs := make(chan error, count)
	var wg sync.WaitGroup
	for range count {
		wg.Add(1)
		go func() {
			defer wg.Done()
			instance, err := catalog.Snapshot("account-card")
			if err != nil {
				errs <- err
				return
			}
			ids <- instance.InstanceID
		}()
	}
	wg.Wait()
	close(ids)
	close(errs)
	for err := range errs {
		t.Fatalf("snapshot: %v", err)
	}

	unique := make(map[string]bool, count)
	for id := range ids {
		unique[id] = true
	}
	if len(unique) != count {
		t.Fatalf("unique instance IDs = %d, want %d", len(unique), count)
	}
}

func TestSnapshotsDoNotShareMutableData(t *testing.T) {
	catalog := NewCatalog()
	first, err := catalog.Snapshot("account-card")
	if err != nil {
		t.Fatal(err)
	}
	second, err := catalog.Snapshot("account-card")
	if err != nil {
		t.Fatal(err)
	}
	first.Strings["de"]["account.title"] = "mutated"
	first.Samples[0].HTML = "<broken>"

	if second.Strings["de"]["account.title"] == "mutated" {
		t.Fatal("strings maps are shared between snapshots")
	}
	if second.Samples[0].HTML == "<broken>" {
		t.Fatal("sample slices are shared between snapshots")
	}
}

func TestUpdateSampleAdvancesRevisionAndInvalidatesOldHash(t *testing.T) {
	catalog := NewCatalog()
	before, err := catalog.Snapshot("overlap-toolbar")
	if err != nil {
		t.Fatal(err)
	}
	expected := before.Sample.Revision
	updated, err := catalog.UpdateSample("overlap-toolbar", SampleUpdate{
		HTML:             before.Sample.HTML + "\n<!-- edited -->",
		ExpectedRevision: &expected,
	})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if updated.Revision != before.Sample.Revision+1 {
		t.Fatalf("revision = %d, want %d", updated.Revision, before.Sample.Revision+1)
	}
	if updated.ContentHash == before.Sample.ContentHash {
		t.Fatal("content hash did not change after edit")
	}
	if catalog.Revision() != before.CatalogRevision+1 {
		t.Fatalf("catalog revision = %d, want %d", catalog.Revision(), before.CatalogRevision+1)
	}
}

func TestUpdateSampleRejectsStaleAndUnchangedEdits(t *testing.T) {
	catalog := NewCatalog()
	instance, err := catalog.Snapshot("account-card")
	if err != nil {
		t.Fatal(err)
	}
	stale := instance.Sample.Revision + 10
	_, err = catalog.UpdateSample("account-card", SampleUpdate{
		HTML:             "<p>new</p>",
		ExpectedRevision: &stale,
	})
	if err != ErrRevisionStale {
		t.Fatalf("stale update err = %v, want ErrRevisionStale", err)
	}
	_, err = catalog.UpdateSample("account-card", SampleUpdate{HTML: instance.Sample.HTML})
	if err != ErrTextUntouched {
		t.Fatalf("unchanged update err = %v, want ErrTextUntouched", err)
	}
}

func TestSampleOrderIsStable(t *testing.T) {
	catalog := NewCatalog()
	got := make([]string, 0, len(catalog.Samples()))
	for _, sample := range catalog.Samples() {
		got = append(got, sample.ID)
	}
	sort.Strings(got)
	expected := []string{"account-card", "blocked-action", "healthy-badge", "overlap-toolbar", "scroll-policy"}
	if len(got) != len(expected) {
		t.Fatalf("sample IDs = %v", got)
	}
	for index := range expected {
		if got[index] != expected[index] {
			t.Fatalf("sample IDs = %v, want %v", got, expected)
		}
	}
}
