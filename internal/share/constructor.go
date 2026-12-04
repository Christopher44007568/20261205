package share

import (
	"context"
	"time"
)

// ConstructDelay 是接口桩模拟的构造延迟。
// 延迟期间任务保持 construct 状态，客户端可轮询明确状态。
const ConstructDelay = 600 * time.Millisecond

// Constructor 负责把草稿构造成可分享的载荷。
// 它是接口桩：不调用外部服务，只模拟延迟并给出明确状态。
type Constructor struct {
	store *Store
	delay time.Duration
}

func NewConstructor(store *Store) *Constructor {
	return &Constructor{store: store, delay: ConstructDelay}
}

// Construct 标记任务进入 construct，等待延迟后产出 ready 载荷。
// 返回的任务始终带明确状态，调用方不需要猜测进度。
func (c *Constructor) Construct(ctx context.Context, taskID string) (*Task, error) {
	task, err := c.store.GetTask(taskID)
	if err != nil {
		return nil, err
	}

	status := StatusConstruct
	if _, err := c.store.UpdateTask(taskID, UpdateRequest{
		Status:  &status,
		Version: task.Version,
	}); err != nil {
		return nil, err
	}

	select {
	case <-time.After(c.delay):
	case <-ctx.Done():
		failed := StatusFailed
		latest, _ := c.store.GetTask(taskID)
		if latest != nil {
			_, _ = c.store.UpdateTask(taskID, UpdateRequest{
				Status:  &failed,
				Version: latest.Version,
			})
		}
		return nil, ctx.Err()
	}

	latest, err := c.store.GetTask(taskID)
	if err != nil {
		return nil, err
	}
	ready := StatusReady
	return c.store.UpdateTask(taskID, UpdateRequest{
		Status:  &ready,
		Version: latest.Version,
	})
}

// Payload 是构造完成后的分享载荷，标题/摘要/链接彼此独立。
type Payload struct {
	Title   string `json:"title"`
	Summary string `json:"summary"`
	Link    string `json:"link"`
	Text    string `json:"text"`
	Status  string `json:"status"`
}

// BuildPayload 按统一规则生成纯文本。
// 复制摘要与下载纯文本都调用同一函数，保证两者内容完全一致。
func BuildPayload(t *Task) Payload {
	return Payload{
		Title:   t.Title,
		Summary: t.Summary,
		Link:    t.Link,
		Text:    ComposePlainText(t.Title, t.Summary, t.Link),
		Status:  t.Status,
	}
}

// ComposePlainText 生成标题、摘要、链接分段的纯文本。
func ComposePlainText(title, summary, link string) string {
	out := "标题：" + title + "\n\n摘要：" + summary
	if link != "" {
		out += "\n\n链接：" + link
	}
	return out
}
