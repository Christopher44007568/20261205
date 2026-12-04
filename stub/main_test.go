package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStaticProviderDeterministic(t *testing.T) {
	p := StaticProvider{}
	a, err := p.BoundaryCases(FlowName)
	if err != nil {
		t.Fatalf("首次调用失败: %v", err)
	}
	b, err := p.BoundaryCases(FlowName)
	if err != nil {
		t.Fatalf("二次调用失败: %v", err)
	}
	if len(a) == 0 || len(a) != len(b) {
		t.Fatalf("用例数量不一致: %d vs %d", len(a), len(b))
	}
	for i := range a {
		if a[i].Name != b[i].Name || a[i].Inputs != b[i].Inputs {
			t.Fatalf("用例 %d 不确定: %+v vs %+v", i, a[i], b[i])
		}
	}
}

func TestUnknownFlowRejected(t *testing.T) {
	_, err := StaticProvider{}.BoundaryCases("别的流程")
	if !errors.Is(err, ErrUnknownFlow) {
		t.Fatalf("期望 ErrUnknownFlow，得到 %v", err)
	}
}

func TestWithRetryEventuallySucceeds(t *testing.T) {
	calls := 0
	v, err := withRetry(3, time.Millisecond, func() (int, error) {
		calls++
		if calls < 3 {
			return 0, errors.New("暂时失败")
		}
		return 7, nil
	})
	if err != nil || v != 7 || calls != 3 {
		t.Fatalf("重试语义错误: v=%d calls=%d err=%v", v, calls, err)
	}
}

func TestWriteAtomicRetrySafe(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "boundary-data.json")
	if err := writeAtomic(path, []byte("{}")); err != nil {
		t.Fatalf("首次写入失败: %v", err)
	}
	// 模拟本地重试：重复写入应幂等成功且不残留临时文件
	if err := writeAtomic(path, []byte("{\"ok\":true}")); err != nil {
		t.Fatalf("重试写入失败: %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != "{\"ok\":true}" {
		t.Fatalf("内容不符: %q err=%v", got, err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("存在残留临时文件: %d 个条目", len(entries))
	}
}

func TestRunGeneratesFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.json")
	if err := run(StaticProvider{}, path, 2); err != nil {
		t.Fatalf("run 失败: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取输出失败: %v", err)
	}
	if len(data) == 0 {
		t.Fatal("输出为空")
	}
}
