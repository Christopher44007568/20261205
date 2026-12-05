package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func newTestServer() (*httptest.Server, *stubStore) {
	store := newStubStore()
	mux := http.NewServeMux()
	mux.HandleFunc("/api/stub/mode", store.handleMode)
	mux.HandleFunc("/api/session", store.handleSession)
	mux.HandleFunc("/api/health", store.handleHealth)
	return httptest.NewServer(mux), store
}

func decodeEnvelope(t *testing.T, body *bytes.Buffer) envelope {
	t.Helper()
	var env envelope
	if err := json.Unmarshal(body.Bytes(), &env); err != nil {
		t.Fatalf("decode envelope: %v, body=%s", err, body.String())
	}
	return env
}

func TestModeSwitchAndMetadata(t *testing.T) {
	server, _ := newTestServer()
	defer server.Close()

	for _, mode := range []StubMode{ModeSuccess, ModeOffline, ModeTimeout} {
		req, _ := http.NewRequest(http.MethodPut, server.URL+"/api/stub/mode",
			bytes.NewBufferString(`{"mode":"`+string(mode)+`"}`))
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("put mode %s: %v", mode, err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("mode %s status = %d", mode, resp.StatusCode)
		}
		var buf bytes.Buffer
		_, _ = buf.ReadFrom(resp.Body)
		env := decodeEnvelope(t, &buf)
		resp.Body.Close()
		if !env.OK || env.Mode != mode {
			t.Fatalf("unexpected envelope: %+v", env)
		}
		if env.Metadata.RequestID == "" || env.Metadata.ServerTime == "" || env.Metadata.Mode != string(mode) {
			t.Fatalf("metadata missing required fields: %+v", env.Metadata)
		}
	}
}

func TestSessionReflectsStubModes(t *testing.T) {
	server, _ := newTestServer()
	defer server.Close()

	cases := []struct {
		mode       StubMode
		wantStatus int
		wantCode   string
		wantOK     bool
	}{
		{ModeSuccess, http.StatusOK, "", true},
		{ModeOffline, http.StatusServiceUnavailable, "OFFLINE", false},
		{ModeTimeout, http.StatusGatewayTimeout, "TIMEOUT", false},
	}

	for _, tc := range cases {
		setMode(t, server, tc.mode)
		resp, err := http.Get(server.URL + "/api/session")
		if err != nil {
			t.Fatalf("get session in %s: %v", tc.mode, err)
		}
		var buf bytes.Buffer
		_, _ = buf.ReadFrom(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != tc.wantStatus {
			t.Fatalf("mode %s status = %d, want %d", tc.mode, resp.StatusCode, tc.wantStatus)
		}
		env := decodeEnvelope(t, &buf)
		if env.OK != tc.wantOK {
			t.Fatalf("mode %s ok = %v", tc.mode, env.OK)
		}
		if env.Metadata.Mode != string(tc.mode) || env.Metadata.RequestID == "" {
			t.Fatalf("mode %s metadata wrong: %+v", tc.mode, env.Metadata)
		}
		if !tc.wantOK && (env.Error == nil || env.Error.Code != tc.wantCode) {
			t.Fatalf("mode %s error = %+v", tc.mode, env.Error)
		}
	}
}

func TestSessionPersistsIndependentFields(t *testing.T) {
	server, _ := newTestServer()
	defer server.Close()

	body := `{"lastPage":3,"notesOpen":true,"timerPaused":true,"elapsedMs":12500,"fullscreen":false}`
	req, _ := http.NewRequest(http.MethodPut, server.URL+"/api/session", bytes.NewBufferString(body))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("put session status = %d", resp.StatusCode)
	}
	resp.Body.Close()

	resp2, err := http.Get(server.URL + "/api/session")
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	_, _ = buf.ReadFrom(resp2.Body)
	resp2.Body.Close()
	env := decodeEnvelope(t, &buf)
	var session SessionDoc
	if err := json.Unmarshal(env.Data, &session); err != nil {
		t.Fatal(err)
	}
	// 计时器暂停与全屏状态独立保存：paused=true 同时 fullscreen=false。
	if session.LastPage != 3 || !session.TimerPaused || session.Fullscreen || session.ElapsedMs != 12500 {
		t.Fatalf("session fields wrong: %+v", session)
	}
	if session.UpdatedAt == "" {
		t.Fatal("updatedAt should be populated")
	}
}

func TestInvalidModeRejected(t *testing.T) {
	server, _ := newTestServer()
	defer server.Close()

	req, _ := http.NewRequest(http.MethodPut, server.URL+"/api/stub/mode",
		bytes.NewBufferString(`{"mode":"broken"}`))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", resp.StatusCode)
	}
}

func TestHealthStaysUpInOfflineMode(t *testing.T) {
	server, _ := newTestServer()
	defer server.Close()
	setMode(t, server, ModeOffline)

	resp, err := http.Get(server.URL + "/api/health")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("health status = %d", resp.StatusCode)
	}
}

func setMode(t *testing.T, server *httptest.Server, mode StubMode) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPut, server.URL+"/api/stub/mode",
		bytes.NewBufferString(`{"mode":"`+string(mode)+`"}`))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
}
