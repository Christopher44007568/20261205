package share

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestConstructDelayedStatus(t *testing.T) {
	s := NewStore()
	c := NewConstructor(s)
	c.delay = 40 * time.Millisecond
	task, _, _ := s.CreateTask(sampleReq("k"))

	done := make(chan struct{})
	go func() {
		_, _ = c.Construct(context.Background(), task.ID)
		close(done)
	}()

	// 延迟窗口内应观察到明确的 construct 状态，而不是无响应。
	time.Sleep(10 * time.Millisecond)
	mid, err := s.GetTask(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if mid.Status != StatusConstruct {
		t.Fatalf("构造期间状态应为 construct，得到 %q", mid.Status)
	}

	<-done
	latest, _ := s.GetTask(task.ID)
	if latest.Status != StatusReady {
		t.Fatalf("构造完成应为 ready，得到 %q", latest.Status)
	}
}

func TestComposePlainTextStable(t *testing.T) {
	text := ComposePlainText("周末读书会", "一起讨论产品设计", "https://example.com/e/1")
	want := "标题：周末读书会\n\n摘要：一起讨论产品设计\n\n链接：https://example.com/e/1"
	if text != want {
		t.Fatalf("纯文本格式不匹配:\n%s", text)
	}

	noLink := ComposePlainText("标题", "摘要", "")
	if strings.Contains(noLink, "链接") {
		t.Fatal("可选链接为空时不应出现链接段")
	}

	task, _, _ := NewStore().CreateTask(sampleReq("k"))
	payload := BuildPayload(task)
	if payload.Text != text {
		t.Fatal("复制与下载共用的载荷文本必须与组合结果一致")
	}
}
