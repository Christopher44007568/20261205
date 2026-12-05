package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"termbench/internal/seed"
	"termbench/internal/service"
	"termbench/internal/store"
)

func newTestServer(t *testing.T) http.Handler {
	t.Helper()
	st := store.New()
	if err := seed.Load(st); err != nil {
		t.Fatalf("seed: %v", err)
	}
	return New(service.New(st)).Routes()
}

func TestDecideFailureReturns422(t *testing.T) {
	srv := newTestServer(t)
	body := map[string]string{
		"candidateId": "cd-1", "operator": "alice", "reason": "故障演练",
		"failStep": service.StepNotifyModules,
	}
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/api/concepts/c-order-ecom/decide", bytes.NewReader(raw))
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("失败必须返回 422，实际 %d，body=%s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp["ok"] != false || resp["failedStep"] != service.StepNotifyModules {
		t.Fatalf("失败响应必须显式标注失败步骤: %+v", resp)
	}
	if _, exists := resp["arbitration"]; exists {
		t.Fatal("失败响应不得携带伪造的裁决结果")
	}
}

func TestConflictFiltersAndSamples(t *testing.T) {
	srv := newTestServer(t)

	req := httptest.NewRequest(http.MethodGet, "/api/conflicts?domain=金融支付&status=pending", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body=%s", rec.Code, rec.Body.String())
	}
	var list struct {
		Items []struct {
			Concept struct{ Domain string }
			Status  string
		}
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Items) != 2 {
		t.Fatalf("金融支付下应有 2 个待裁决概念，实际 %d", len(list.Items))
	}
	for _, item := range list.Items {
		if item.Concept.Domain != "金融支付" || item.Status != "pending" {
			t.Fatalf("筛选条件未生效: %+v", item)
		}
	}

	req = httptest.NewRequest(http.MethodGet, "/api/samples?bizId=BIZ-1002&scenario=payment", nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	var samples struct {
		Items []store.Sample
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &samples); err != nil {
		t.Fatal(err)
	}
	if len(samples.Items) != 1 || samples.Items[0].ConceptID != "c-order-fin" {
		t.Fatalf("按业务标识+场景查询样例异常: %+v", samples.Items)
	}
}
