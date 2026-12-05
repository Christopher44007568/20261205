package items

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSeedBoardHasExpandableRows(t *testing.T) {
	s := NewStore(nil)
	all := s.List()
	if len(all) < 40 {
		t.Fatalf("seed board too small: %d", len(all))
	}
	if all[0].ID != "T-1001" {
		t.Fatalf("first seed id = %s", all[0].ID)
	}
	for _, it := range all {
		if len(it.SubTasks) < 2 {
			t.Fatalf("item %s lacks subtasks", it.ID)
		}
		if it.Title == "" || it.Status == "" || it.Priority == "" {
			t.Fatalf("item %s missing fields", it.ID)
		}
	}
}

func TestInsertTopPrependsAndKeepsOrder(t *testing.T) {
	s := NewStore(nil)
	before := len(s.List())
	res := s.Insert(3, "top")
	if len(res.Inserted) != 3 || res.Total != before+3 {
		t.Fatalf("insert result wrong: %+v before=%d", res, before)
	}
	all := s.List()
	// Top insertion is reversed generation order; newest batch entry on top.
	if all[0].ID != res.Inserted[2].ID {
		t.Fatalf("top row %s want %s", all[0].ID, res.Inserted[2].ID)
	}
	if all[1].ID != res.Inserted[1].ID || all[2].ID != res.Inserted[0].ID {
		t.Fatalf("batch order wrong at top: %s %s %s", all[0].ID, all[1].ID, all[2].ID)
	}
	// Original first row now follows the batch.
	if all[3].ID != "T-1001" {
		t.Fatalf("original first row displaced: %s", all[3].ID)
	}
}

func TestInsertDefaultAndClamp(t *testing.T) {
	s := NewStore(nil)
	res := s.Insert(0, "")
	if len(res.Inserted) != 1 {
		t.Fatalf("zero count should default to 1, got %d", len(res.Inserted))
	}
	res = s.Insert(999, "bottom")
	if len(res.Inserted) != 20 {
		t.Fatalf("count should clamp to 20, got %d", len(res.Inserted))
	}
	all := s.List()
	if all[len(all)-1].ID != res.Inserted[len(res.Inserted)-1].ID {
		t.Fatalf("bottom insertion should append in order")
	}
}

func TestItemsHTTPHandlers(t *testing.T) {
	s := NewStore(nil)
	h := HTTPHandler(s)

	req := httptest.NewRequest(http.MethodGet, "/api/items", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/items status %d", rec.Code)
	}
	var listResp struct {
		OK    bool   `json:"ok"`
		Total int    `json:"total"`
		Items []Item `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listResp); err != nil {
		t.Fatal(err)
	}
	if !listResp.OK || listResp.Total != len(listResp.Items) || listResp.Total < 40 {
		t.Fatalf("list response wrong: %+v", listResp)
	}

	body := strings.NewReader(`{"count":2,"position":"top"}`)
	req = httptest.NewRequest(http.MethodPost, "/api/items/insert", body)
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("insert status %d body %s", rec.Code, rec.Body.String())
	}
	var insResp struct {
		OK       bool   `json:"ok"`
		Inserted []Item `json:"inserted"`
		Total    int    `json:"total"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &insResp); err != nil {
		t.Fatal(err)
	}
	if !insResp.OK || len(insResp.Inserted) != 2 {
		t.Fatalf("insert response wrong: %+v", insResp)
	}
}
