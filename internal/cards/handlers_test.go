package cards

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newTestHandler(t *testing.T) *Handler {
	t.Helper()
	return NewHandler(NewStore())
}

func doRequest(t *testing.T, h http.Handler, method, target string, body string) *httptest.ResponseRecorder {
	t.Helper()
	var reader *strings.Reader
	if body != "" {
		reader = strings.NewReader(body)
	} else {
		reader = strings.NewReader("")
	}
	req := httptest.NewRequest(method, target, reader)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestTargetsContract(t *testing.T) {
	h := newTestHandler(t)
	rec := doRequest(t, h, http.MethodGet, "/api/container-cards/targets", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("X-Container-Card-Schema"); got != Schema {
		t.Fatalf("schema header = %q", got)
	}
	var resp TargetsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(resp.Targets) != 3 {
		t.Fatalf("targets = %d, want 3", len(resp.Targets))
	}
	if resp.Selection != nil {
		t.Fatalf("targets response must not carry selection, got %#v", resp.Selection)
	}
	if resp.Policy.CompactMaxWidth != 560 || resp.Policy.StandardMaxWidth != 920 {
		t.Fatalf("unexpected policy: %+v", resp.Policy)
	}
	for _, target := range resp.Targets {
		if target.ContainerSelector != `[data-card-grid="primary"]` {
			t.Fatalf("unexpected container selector for %s: %q", target.ID, target.ContainerSelector)
		}
	}
}

func TestCardsContractPerTarget(t *testing.T) {
	h := newTestHandler(t)
	for _, targetID := range []string{"projects", "materials", "teams"} {
		rec := doRequest(t, h, http.MethodGet, "/api/container-cards?target="+targetID, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d body=%s", targetID, rec.Code, rec.Body.String())
		}
		var resp CardResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("%s decode: %v", targetID, err)
		}
		if len(resp.Cards) != 12 {
			t.Fatalf("%s cards = %d, want 12", targetID, len(resp.Cards))
		}
		if resp.Selection != nil {
			t.Fatalf("%s response must keep selection null", targetID)
		}
		if resp.RecordLock.State != "snapshot-locked" || !resp.RecordLock.Immutable || resp.RecordLock.Revision != 1 {
			t.Fatalf("%s bad record lock: %+v", targetID, resp.RecordLock)
		}
		if resp.Context.Density != "comfortable" || resp.Context.TargetID != targetID {
			t.Fatalf("%s bad context: %+v", targetID, resp.Context)
		}
		if len(resp.Structure.Regions) != 5 {
			t.Fatalf("%s regions = %d, want 5", targetID, len(resp.Structure.Regions))
		}
		seenIDs := map[string]bool{}
		for i, card := range resp.Cards {
			wantID := fmt.Sprintf("%s-card-%02d", targetID, i+1)
			if card.ID != wantID {
				t.Fatalf("%s card %d id = %q, want %q", targetID, i, card.ID, wantID)
			}
			if seenIDs[card.ID] {
				t.Fatalf("duplicate stable id %s", card.ID)
			}
			seenIDs[card.ID] = true
			if card.TargetID != targetID || card.Order != i+1 {
				t.Fatalf("%s bad identity fields: %+v", card.ID, card)
			}
			wantSrc := "/api/card-image?target=" + targetID + "&id=" + card.ID + "&width=640&height=360"
			if card.Image.Src != wantSrc {
				t.Fatalf("%s image src = %q, want %q", card.ID, card.Image.Src, wantSrc)
			}
			if card.Image.Width != 640 || card.Image.Height != 360 || card.Image.Ratio != "16 / 9" {
				t.Fatalf("%s bad image geometry: %+v", card.ID, card.Image)
			}
			if len(card.Metrics) != 3 || len(card.Tags) < 2 || card.Title == "" || card.Summary == "" {
				t.Fatalf("%s incomplete card payload", card.ID)
			}
		}
	}
}

func TestCardsValidation(t *testing.T) {
	h := newTestHandler(t)

	rec := doRequest(t, h, http.MethodGet, "/api/container-cards?target=nope", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown target status = %d, want 404", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "unknown target: nope") {
		t.Fatalf("unexpected body: %s", rec.Body.String())
	}

	rec = doRequest(t, h, http.MethodGet, "/api/container-cards?target=teams&density=compact", "")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid density status = %d, want 400", rec.Code)
	}

	for _, density := range []string{"spacious", "comfortable", "dense"} {
		rec = doRequest(t, h, http.MethodGet, "/api/container-cards?target=teams&density="+density, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("density %s status = %d", density, rec.Code)
		}
	}
}

func TestRefreshBumpsRevisionWithoutSelection(t *testing.T) {
	h := newTestHandler(t)
	rec := doRequest(t, h, http.MethodPost, "/api/container-cards/refresh", `{"target":"projects"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("refresh status = %d body=%s", rec.Code, rec.Body.String())
	}
	var refreshed RefreshResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &refreshed); err != nil {
		t.Fatalf("decode refresh: %v", err)
	}
	if refreshed.Revision != 2 || refreshed.RecordLock.Revision != 2 {
		t.Fatalf("revision after refresh = %+v", refreshed)
	}

	rec = doRequest(t, h, http.MethodGet, "/api/container-cards?target=projects", "")
	var resp CardResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode cards: %v", err)
	}
	if resp.RecordLock.Revision != 2 {
		t.Fatalf("cards revision = %d, want 2", resp.RecordLock.Revision)
	}
	if resp.Selection != nil {
		t.Fatalf("refresh must not introduce selection")
	}

	rec = doRequest(t, h, http.MethodPost, "/api/container-cards/refresh", `{"target":"ghost"}`)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("refresh unknown target status = %d, want 404", rec.Code)
	}
}

func TestCardImageSVG(t *testing.T) {
	h := newTestHandler(t)
	rec := doRequest(t, h, http.MethodGet, "/api/card-image?target=projects&id=projects-card-07&width=640&height=360", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("image status = %d body=%s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "image/svg+xml") {
		t.Fatalf("content-type = %q", ct)
	}
	body := rec.Body.String()
	for _, want := range []string{`<svg`, `viewBox="0 0 640 360"`, "projects-card-07", "滚动锚点"} {
		if !strings.Contains(body, want) {
			t.Fatalf("svg missing %q\nbody: %s", want, body)
		}
	}

	rec = doRequest(t, h, http.MethodGet, "/api/card-image?target=projects&id=projects-card-99", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing image status = %d, want 404", rec.Code)
	}
}
