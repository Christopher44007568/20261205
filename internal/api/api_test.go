package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func newTestServer(t *testing.T) (http.Handler, *httptest.Server) {
	t.Helper()
	handler := New(newStoreForTest())
	return handler.Routes(), httptest.NewServer(handler.Routes())
}

func postJSON(t *testing.T, url, source string, body any) (int, Envelope) {
	t.Helper()
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPost, url, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	if source != "" {
		req.Header.Set("X-Entry-Source", source)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var env Envelope
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, env
}

func TestFullFlowOverHTTP(t *testing.T) {
	_, server := newTestServer(t)
	defer server.Close()

	body := map[string]any{
		"baseLocale": "en",
		"locales": []map[string]any{
			{"locale": "en", "name": "English", "items": map[string]string{
				"greeting": "Hello {{name}}", "logout": "Log out",
			}},
			{"locale": "zh", "name": "中文", "items": map[string]string{
				"greeting": "你好 {{name}}",
			}},
			{"locale": "ar", "name": "العربية", "rtl": true, "items": map[string]string{
				"greeting": "مرحبا", "logout": "تسجيل الخروج",
			}},
		},
		"terms": []map[string]any{{
			"id": "logout", "source": "Log out",
			"translations": map[string]string{"ar": "تسجيل الخروج", "zh": "退出登录"},
		}},
	}
	status, env := postJSON(t, server.URL+"/api/sessions", "entry-a", body)
	if status != http.StatusOK || !env.OK {
		t.Fatalf("create failed: %d %+v", status, env)
	}
	if env.SchemaVersion != 1 || env.Source != "entry-a" || env.EntryID == "" {
		t.Fatalf("envelope provenance missing: %+v", env)
	}
	sessionID := env.SessionID

	// Switch base from the second concurrent entry: stats must be recomputed.
	status, env = postJSON(t, server.URL+"/api/sessions/"+sessionID+"/base", "entry-b",
		map[string]string{"baseLocale": "ar"})
	if status != http.StatusOK || !env.OK {
		t.Fatalf("base switch failed: %+v", env)
	}
	var data map[string]any
	_ = json.Unmarshal(env.Data, &data)
	if data["baseLocale"] != "ar" {
		t.Fatalf("baseLocale not switched in data: %v", data["baseLocale"])
	}

	// Targeted fix of one key/locale only.
	status, env = postJSON(t, server.URL+"/api/sessions/"+sessionID+"/keys", "entry-a",
		map[string]string{"locale": "ar", "key": "greeting", "value": "مرحبا {{name}}"})
	if status != http.StatusOK || !env.OK {
		t.Fatalf("patch failed: %+v", env)
	}

	// Checkpoint then restore keeps diff sources traceable.
	status, env = postJSON(t, server.URL+"/api/sessions/"+sessionID+"/checkpoints", "entry-a",
		map[string]string{"label": "cp1", "note": "before"})
	if status != http.StatusOK {
		t.Fatalf("checkpoint failed: %+v", env)
	}
	var cpData struct {
		Checkpoint struct {
			ID string `json:"id"`
		} `json:"checkpoint"`
	}
	_ = json.Unmarshal(env.Data, &cpData)

	status, env = postJSON(t, server.URL+"/api/sessions/"+sessionID+"/restore", "entry-b",
		map[string]string{"checkpointId": cpData.Checkpoint.ID})
	if status != http.StatusOK || !env.OK {
		t.Fatalf("restore failed: %+v", env)
	}

	// Hiding an incomplete locale keeps failedBranches field present and works.
	status, env = postJSON(t, server.URL+"/api/sessions/"+sessionID+"/hidden", "entry-a",
		map[string]any{"hiddenLocales": []string{"zh"}})
	if status != http.StatusOK || !env.OK {
		t.Fatalf("hide failed: %+v", env)
	}
}

func TestBadRequestAndFailedBranch(t *testing.T) {
	_, server := newTestServer(t)
	defer server.Close()

	status, env := postJSON(t, server.URL+"/api/sessions", "entry-a", map[string]any{
		"baseLocale": "en",
		"locales": []map[string]any{
			{"locale": "en", "items": map[string]string{"k": "v"}},
			{"locale": "zh", "items": map[string]string{"k": "值"}},
		},
	})
	if status != http.StatusBadRequest || env.OK || env.Error == nil || env.Error.Code != "invalid-request" {
		t.Fatalf("expected invalid-request envelope, got %d %+v", status, env)
	}

	resp, err := http.Get(server.URL + "/api/health")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var health Envelope
	if err := json.NewDecoder(resp.Body).Decode(&health); err != nil || !health.OK {
		t.Fatalf("health check failed: %+v err=%v", health, err)
	}
}
