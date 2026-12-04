package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCorpusIsolation(t *testing.T) {
	first := Corpus()
	original := first[0].Text
	first[0].Text = "mutated by caller"

	again := Corpus()
	if again[0].Text != original {
		t.Fatalf("corpus data was mutated through a returned slice: got %q", again[0].Text)
	}
}

func TestParagraphsEndpoint(t *testing.T) {
	srv := httptest.NewServer(NewMux(""))
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/paragraphs")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/json; charset=utf-8" {
		t.Fatalf("content-type = %q", ct)
	}

	var payload struct {
		Version    string      `json:"version"`
		Paragraphs []Paragraph `json:"paragraphs"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Paragraphs) == 0 {
		t.Fatal("expected at least one test paragraph")
	}
	for _, p := range payload.Paragraphs {
		if p.ID == "" || p.Text == "" {
			t.Fatalf("paragraph missing id/text: %+v", p)
		}
		if p.Language == "" {
			t.Fatalf("paragraph %q missing language tag", p.ID)
		}
		if p.Dir != "ltr" && p.Dir != "rtl" {
			t.Fatalf("paragraph %q has invalid dir %q", p.ID, p.Dir)
		}
	}
}

func TestHealthEndpoint(t *testing.T) {
	srv := httptest.NewServer(NewMux(""))
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/health")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
}

func TestParagraphsContainMixedDirectionContent(t *testing.T) {
	foundArabic := false
	foundLatin := false
	foundDigits := false
	for _, p := range Corpus() {
		for _, r := range p.Text {
			switch {
			case r >= 0x0600 && r <= 0x06ff:
				foundArabic = true
			case (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z'):
				foundLatin = true
			case r >= '0' && r <= '9':
				foundDigits = true
			}
		}
	}
	if !foundArabic || !foundLatin || !foundDigits {
		t.Fatalf("corpus missing script coverage: arabic=%v latin=%v digits=%v",
			foundArabic, foundLatin, foundDigits)
	}
}
