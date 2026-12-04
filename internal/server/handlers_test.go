package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func themeReq(t *testing.T, method, owner, body string) *http.Request {
	t.Helper()
	var r *http.Request
	if body == "" {
		r = httptest.NewRequest(method, "/api/theme", nil)
	} else {
		r = httptest.NewRequest(method, "/api/theme", strings.NewReader(body))
	}
	r.Header.Set(HeaderOwnerID, owner)
	return r
}

func TestThemeRoundTripPerOwner(t *testing.T) {
	s := newTestServer(t, 0)
	good := `{"foreground":"#ffffff","background":"#000000","border":"#ff00ff","focusOutline":"#00ffff"}`

	rr := do(t, s, themeReq(t, http.MethodPut, "owner-a", good))
	if rr.Code != http.StatusOK {
		t.Fatalf("put: %d %s", rr.Code, rr.Body)
	}
	rr = do(t, s, themeReq(t, http.MethodGet, "owner-a", ""))
	if rr.Code != http.StatusOK {
		t.Fatalf("get: %d", rr.Code)
	}
	// 归属隔离：owner-b 不应读到 owner-a 的主题。
	rr = do(t, s, themeReq(t, http.MethodGet, "owner-b", ""))
	if rr.Code != http.StatusNotFound {
		t.Fatalf("owner isolation broken: %d", rr.Code)
	}
}

func TestThemeRejectsInvalidColors(t *testing.T) {
	s := newTestServer(t, 0)
	bad := `{"foreground":"not-a-color","background":"#000","border":"#fff","focusOutline":"#0ff"}`
	rr := do(t, s, themeReq(t, http.MethodPut, "owner-a", bad))
	if rr.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d", rr.Code)
	}
}

func TestDraftOwnershipAndResume(t *testing.T) {
	s := newTestServer(t, 0)
	body := `{"ownerId":"spoofed","theme":{"foreground":"#fff","background":"#000","border":"#f0f","focusOutline":"#0ff"}}`

	req := httptest.NewRequest(http.MethodPut, "/api/draft", strings.NewReader(body))
	req.Header.Set(HeaderOwnerID, "owner-a")
	rr := do(t, s, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("put draft: %d %s", rr.Code, rr.Body)
	}
	var resp struct {
		Data Draft `json:"data"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	// 草稿归属必须以来源身份为准，忽略伪造的 ownerId。
	if resp.Data.OwnerID != "owner-a" {
		t.Fatalf("draft owner spoofed: %q", resp.Data.OwnerID)
	}
	// 继续处理：同一归属可找回草稿。
	req = httptest.NewRequest(http.MethodGet, "/api/draft", nil)
	req.Header.Set(HeaderOwnerID, "owner-a")
	rr = do(t, s, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("resume draft: %d", rr.Code)
	}
	// 主题落盘后草稿清除。
	good := `{"foreground":"#ffffff","background":"#000000","border":"#ff00ff","focusOutline":"#00ffff"}`
	do(t, s, themeReq(t, http.MethodPut, "owner-a", good))
	req = httptest.NewRequest(http.MethodGet, "/api/draft", nil)
	req.Header.Set(HeaderOwnerID, "owner-a")
	rr = do(t, s, req)
	if rr.Code != http.StatusNotFound {
		t.Fatalf("draft should be cleared after commit: %d", rr.Code)
	}
}
