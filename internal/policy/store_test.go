package policy

import (
	"os"
	"path/filepath"
	"testing"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	dir := t.TempDir()
	s, err := NewStore(filepath.Join(dir, "policy.json"), DefaultThemes())
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	return s
}

func TestDefaultPolicyIsValid(t *testing.T) {
	if issues := Validate(DefaultPolicy()); len(issues) != 0 {
		t.Fatalf("default policy invalid: %+v", issues)
	}
}

func TestImportFailureRetainsOldStrategy(t *testing.T) {
	s := newTestStore(t)
	before := s.Active()

	cases := map[string][]byte{
		"malformed json":        []byte("{not json"),
		"missing required name": []byte(`{"version":1,"default":{"color":"#1d4ed8","width":3,"offset":2,"opacity":100,"style":"solid","contrastMin":3}}`),
		"bad color":             []byte(`{"version":1,"name":"x","default":{"color":"red","width":3,"offset":2,"opacity":100,"style":"solid","contrastMin":3},"keyboard":{"color":"#fff","width":3,"offset":2,"opacity":100,"style":"solid","contrastMin":3},"mouse":{"color":"#fff","width":2,"offset":2,"opacity":80,"style":"solid","contrastMin":3},"touch":{"color":"#fff","width":4,"offset":4,"opacity":100,"style":"solid","contrastMin":3},"highContrast":{"color":"#fff","width":3,"offset":2,"opacity":100,"style":"solid","contrastMin":7},"previewOnly":false}`),
		"width out of range":    []byte(`{"version":1,"name":"x","default":{"color":"#fff","width":99,"offset":2,"opacity":100,"style":"solid","contrastMin":3},"keyboard":{"color":"#fff","width":3,"offset":2,"opacity":100,"style":"solid","contrastMin":3},"mouse":{"color":"#fff","width":2,"offset":2,"opacity":80,"style":"solid","contrastMin":3},"touch":{"color":"#fff","width":4,"offset":4,"opacity":100,"style":"solid","contrastMin":3},"highContrast":{"color":"#fff","width":3,"offset":2,"opacity":100,"style":"solid","contrastMin":7},"previewOnly":false}`),
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			if _, _, err := s.Import(raw); err == nil {
				t.Fatal("expected import error")
			}
			got := s.Active()
			if got != before {
				t.Fatalf("policy changed after failed import:\nbefore=%+v\nafter=%+v", before, got)
			}
			onDisk, err := os.ReadFile(s.path)
			if err != nil {
				t.Fatalf("read disk: %v", err)
			}
			if len(onDisk) == 0 {
				t.Fatal("policy file emptied after failed import")
			}
		})
	}
}

func TestSuccessfulImportAppliesAtomically(t *testing.T) {
	s := newTestStore(t)
	next := DefaultPolicy()
	next.Name = "imported"
	next.Keyboard.Color = "#00ff00"
	applied, issues, err := s.Import(mustJSON(t, next))
	if err != nil || len(issues) != 0 {
		t.Fatalf("import: err=%v issues=%v", err, issues)
	}
	if applied.Name != "imported" || applied.Version != 2 {
		t.Fatalf("unexpected applied policy: %+v", applied)
	}
	if s.Active().Keyboard.Color != "#00ff00" {
		t.Fatal("imported color not stored")
	}
}

func TestReplaceRejectsInvalidWithoutMutation(t *testing.T) {
	s := newTestStore(t)
	before := s.Active()
	bad := before
	bad.Mouse.Width = -5
	_, issues, err := s.Replace(bad)
	if err == nil || len(issues) == 0 {
		t.Fatal("expected validation rejection")
	}
	if s.Active() != before {
		t.Fatal("invalid replace mutated active policy")
	}
}

func TestResetRestoresStartupPolicy(t *testing.T) {
	s := newTestStore(t)
	next := DefaultPolicy()
	next.Name = "changed"
	if _, _, err := s.Replace(next); err != nil {
		t.Fatal(err)
	}
	got, err := s.Reset()
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != DefaultPolicy().Name {
		t.Fatalf("reset gave %q", got.Name)
	}
	if got.Version != 3 {
		t.Fatalf("reset version = %d, want 3", got.Version)
	}
}
