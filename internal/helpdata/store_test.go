package helpdata

import (
	"errors"
	"testing"
)

func seeded(t *testing.T) *Store {
	t.Helper()
	s, err := Seed()
	if err != nil {
		t.Fatalf("Seed: %v", err)
	}
	return s
}

func TestNextReturnsRecordsInCallOrder(t *testing.T) {
	s := seeded(t)
	want := []string{"retention.window", "archive.policy", "export.format", "notify.threshold"}
	for i, id := range want {
		rec, err := s.Next()
		if err != nil {
			t.Fatalf("第 %d 次调用出错: %v", i+1, err)
		}
		if rec.FieldID != id {
			t.Fatalf("第 %d 次调用得到 %q，期望 %q", i+1, rec.FieldID, id)
		}
	}
	// 队列耗尽后必须给出原因。
	_, err := s.Next()
	var ae *APIError
	if !errors.As(err, &ae) || ae.Reason == "" {
		t.Fatalf("耗尽后应返回带原因的 APIError，得到 %v", err)
	}
	// 调用日志按先后排列且包含失败原因。
	events := s.Events()
	if len(events) != 5 {
		t.Fatalf("应有 5 条调用日志，得到 %d", len(events))
	}
	for i, ev := range events {
		if ev.Seq != i+1 {
			t.Fatalf("日志序号不连续: %+v", ev)
		}
	}
	if events[4].OK || events[4].Reason == "" {
		t.Fatalf("最后一次调用应记录失败原因: %+v", events[4])
	}
}

func TestFieldUnknownGivesReason(t *testing.T) {
	s := seeded(t)
	_, _, err := s.Field("no.such.field", 0)
	var ae *APIError
	if !errors.As(err, &ae) {
		t.Fatalf("应返回 APIError，得到 %v", err)
	}
	if ae.Reason == "" || ae.Op != "field" {
		t.Fatalf("异常缺少原因或操作名: %+v", ae)
	}
}

func TestVersionConflictFetch(t *testing.T) {
	s := seeded(t)
	rec, latest, err := s.Field("retention.window", 0)
	if err != nil {
		t.Fatal(err)
	}
	if latest.Version != 2 {
		t.Fatalf("最新版本应为 2，得到 %d", latest.Version)
	}
	_, old, err := s.Field("retention.window", 1)
	if err != nil {
		t.Fatalf("旧版本应可并列核查: %v", err)
	}
	if old.Version != 1 || old.Summary == latest.Summary {
		t.Fatalf("旧版本内容异常: %+v", old)
	}
	if got := rec.SortedVersions(); got[0] != 1 || got[1] != 2 {
		t.Fatalf("版本列表异常: %v", got)
	}
	// 不存在的版本要给出原因。
	_, _, err = s.Field("retention.window", 99)
	if err == nil {
		t.Fatal("不存在版本应报错")
	}
}

func TestBumpVersionRefreshesIndex(t *testing.T) {
	s := seeded(t)
	before := s.Index()
	err := s.BumpVersion("export.format", RecordVersion{
		Summary: "新摘要：导出格式支持 parquet。",
		Sections: []Section{
			{Kind: "restriction", Title: "限制", Body: "parquet 需要本地编码器。"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	after := s.Index()
	var oldV, newV int
	for _, it := range before {
		if it.FieldID == "export.format" && it.Kind == "summary" {
			oldV = it.Version
		}
	}
	for _, it := range after {
		if it.FieldID == "export.format" && it.Kind == "summary" {
			newV = it.Version
		}
	}
	if newV != oldV+1 {
		t.Fatalf("版本应递增: %d -> %d", oldV, newV)
	}
}
