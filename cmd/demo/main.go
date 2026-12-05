// 可复现样例：阅读进度与返回点管理器。
//
// 该程序使用固定时钟与内存存储，按固定脚本演示：
// 脚注/术语/搜索三类返回点 -> 章节内容变化重映射 -> 目标删除回退最近标题 ->
// 恢复提示（差异来源、未处理位置）-> 放弃后刷新不重复恢复 -> 失效清除。
// 输出为确定性 JSON，供多章节阅读页面直接比较。
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"readingreturn/rrm"
)

type step struct {
	Step   int    `json:"step"`
	Title  string `json:"title"`
	Detail any    `json:"detail"`
}

type report struct {
	Scenario string `json:"scenario"`
	BookID   string `json:"bookId"`
	Clock    string `json:"clock"`
	Steps    []step `json:"steps"`
}

func main() {
	outPath := flag.String("out", "demo/output.json", "确定性 JSON 输出路径")
	flag.Parse()

	base := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	clock := newScriptedClock(base)
	mgr, err := rrm.NewManager(rrm.NewMemoryStore(), clock.Now)
	must(err)

	rep := &report{
		Scenario: "阅读进度与返回点管理器可复现样例",
		BookID:   "book-demo",
		Clock:    base.Format(time.RFC3339),
	}
	add := func(title string, detail any) {
		rep.Steps = append(rep.Steps, step{Step: len(rep.Steps) + 1, Title: title, Detail: detail})
	}

	seedContent(mgr, add)
	createReturnPoints(mgr, add)
	updateChapter(mgr, add)
	deleteChapter(mgr, add)
	restoreFlow(mgr, add)
	refreshAfterDismiss(mgr, add)
	clearInvalid(mgr, add)

	data, err := json.MarshalIndent(rep, "", "  ")
	must(err)
	if err := os.MkdirAll(dirOf(*outPath), 0o755); err != nil {
		fail(err)
	}
	must(os.WriteFile(*outPath, append(data, '\n'), 0o644))
	fmt.Printf("demo report written to %s (%d steps)\n", *outPath, len(rep.Steps))
}

type scriptedClock struct {
	t time.Time
}

func newScriptedClock(start time.Time) *scriptedClock {
	return &scriptedClock{t: start}
}

// Now 每次调用推进固定 30 秒，保证输出时间戳完全确定。
func (c *scriptedClock) Now() time.Time {
	c.t = c.t.Add(30 * time.Second)
	return c.t
}

func must(err error) {
	if err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "demo failed:", err)
	os.Exit(1)
}

func dirOf(path string) string {
	for i := len(path) - 1; i >= 0; i-- {
		if path[i] == '/' || path[i] == os.PathSeparator {
			return path[:i]
		}
	}
	return "."
}
