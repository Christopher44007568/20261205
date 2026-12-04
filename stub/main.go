package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// withRetry 本地可重试包装：失败按退避重试，成功后结果幂等。
func withRetry[T any](attempts int, baseDelay time.Duration, fn func() (T, error)) (T, error) {
	var zero T
	if attempts < 1 {
		attempts = 1
	}
	var err error
	for i := 0; i < attempts; i++ {
		var v T
		v, err = fn()
		if err == nil {
			return v, nil
		}
		if i < attempts-1 {
			time.Sleep(baseDelay << i)
		}
	}
	return zero, err
}

// writeAtomic 先写临时文件再 rename，保证本地重试不会留下半截文件。
func writeAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".boundary-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func run(provider BoundaryProvider, out string, retry int) error {
	cases, err := withRetry(retry, 100*time.Millisecond, func() ([]BoundaryCase, error) {
		return provider.BoundaryCases(FlowName)
	})
	if err != nil {
		return fmt.Errorf("生成边界数据失败（已重试 %d 次）: %w", retry, err)
	}

	payload, err := json.MarshalIndent(BoundaryData{Flow: FlowName, Cases: cases}, "", "  ")
	if err != nil {
		return err
	}
	payload = append(payload, '\n')

	if out == "" || out == "-" {
		_, err = os.Stdout.Write(payload)
		return err
	}
	if err := writeAtomic(out, payload); err != nil {
		return fmt.Errorf("写入 %s 失败: %w", out, err)
	}
	fmt.Fprintf(os.Stderr, "已生成 %d 条边界用例 → %s\n", len(cases), out)
	return nil
}

func main() {
	out := flag.String("out", "web/boundary-data.json", "输出路径（- 表示 stdout）")
	retry := flag.Int("retry", 3, "失败时的本地重试次数")
	flag.Parse()

	if err := run(StaticProvider{}, *out, *retry); err != nil {
		fmt.Fprintln(os.Stderr, "错误:", err)
		os.Exit(1)
	}
}
