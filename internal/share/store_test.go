package share

import (
	"errors"
	"testing"
)

func sampleReq(key string) ConstructRequest {
	return ConstructRequest{
		CardID:         "card-1",
		Title:          "周末读书会",
		Summary:        "一起讨论产品设计",
		Link:           "https://example.com/e/1",
		IdempotencyKey: key,
	}
}

func TestCreateTaskIdempotent(t *testing.T) {
	s := NewStore()
	first, reused, err := s.CreateTask(sampleReq("key-1"))
	if err != nil || reused {
		t.Fatalf("first create: reused=%v err=%v", reused, err)
	}
	second, reused, err := s.CreateTask(sampleReq("key-1"))
	if err != nil || !reused {
		t.Fatalf("second create should reuse: reused=%v err=%v", reused, err)
	}
	if first.ID != second.ID {
		t.Fatalf("重复点击产生了第二个任务: %s != %s", first.ID, second.ID)
	}

	other, reused, _ := s.CreateTask(sampleReq("key-2"))
	if reused || other.ID == first.ID {
		t.Fatal("不同幂等键应创建新任务")
	}
}

func TestUpdateOptimisticConcurrency(t *testing.T) {
	s := NewStore()
	task, _, _ := s.CreateTask(sampleReq("k"))

	title := "新标题"
	updated, err := s.UpdateTask(task.ID, UpdateRequest{Title: &title, Version: task.Version})
	if err != nil {
		t.Fatalf("首次更新失败: %v", err)
	}
	if updated.Version != task.Version+1 {
		t.Fatalf("版本应递增，得到 %d", updated.Version)
	}

	// 两处同时改动：旧版本的写入必须被拒绝，当前操作仍可基于新版本继续。
	staleTitle := "过期写入"
	_, err = s.UpdateTask(task.ID, UpdateRequest{Title: &staleTitle, Version: task.Version})
	if !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("应返回版本冲突，得到 %v", err)
	}

	latest, _ := s.GetTask(task.ID)
	if latest.Title != "新标题" {
		t.Fatalf("冲突写入不应覆盖当前草稿，得到 %q", latest.Title)
	}
}

func TestRollbackRestoresDraftFields(t *testing.T) {
	s := NewStore()
	task, _, _ := s.CreateTask(sampleReq("k"))
	cp, err := s.AddCheckpoint(task.ID, "初始检查点")
	if err != nil {
		t.Fatal(err)
	}

	summary := "被改动的临时稿"
	if _, err := s.UpdateTask(task.ID, UpdateRequest{Summary: &summary, Version: task.Version}); err != nil {
		t.Fatal(err)
	}
	latest, _ := s.GetTask(task.ID)
	if latest.Summary != summary {
		t.Fatal("前置更新未生效")
	}

	restored, err := s.Rollback(task.ID, cp.ID)
	if err != nil {
		t.Fatalf("回退失败: %v", err)
	}
	if restored.Summary != "一起讨论产品设计" {
		t.Fatalf("回退后临时稿必须随原任务恢复，得到 %q", restored.Summary)
	}
	if restored.Title != task.Title || restored.Link != task.Link {
		t.Fatal("回退应整体恢复标题与链接")
	}
	if restored.Version != latest.Version+1 {
		t.Fatal("回退也应产生新版本，保留可继续操作的当前态")
	}
}

func TestHistoryIsAppendOnly(t *testing.T) {
	s := NewStore()
	task, _, _ := s.CreateTask(sampleReq("k"))
	title := "改一下"
	_, _ = s.UpdateTask(task.ID, UpdateRequest{Title: &title, Version: task.Version})

	events, err := s.ListHistory(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 {
		t.Fatalf("历史应记录 create 与 update 两条，得到 %d", len(events))
	}
	if events[0].Kind != "create" || events[1].Kind != "update" {
		t.Fatalf("历史顺序异常: %+v", events)
	}
}
