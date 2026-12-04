package main

import (
	"errors"
	"fmt"
)

// FlowName 是本桩服务的唯一流程名。
const FlowName = "本地格式实验流程"

// Inputs 描述实验台的一组输入。
type Inputs struct {
	Date     string  `json:"date"`
	Number   float64 `json:"number"`
	Amount   float64 `json:"amount"`
	Currency string  `json:"currency"`
}

// Config 描述一组 locale + 时区对比配置。
type Config struct {
	Locale   string `json:"locale"`
	TimeZone string `json:"timeZone"`
}

// BoundaryCase 是一条边界用例：输入 + 建议对比配置 + 关注点。
type BoundaryCase struct {
	Name   string   `json:"name"`
	Note   string   `json:"note"`
	Inputs Inputs   `json:"inputs"`
	Configs []Config `json:"configs"`
}

// BoundaryData 是写入 boundary-data.json 的顶层结构。
type BoundaryData struct {
	Flow  string         `json:"flow"`
	Cases []BoundaryCase `json:"cases"`
}

// BoundaryProvider 是“本地格式实验流程”的边界数据接口桩。
// 实现方可以替换为远程服务；本地默认实现是 StaticProvider。
type BoundaryProvider interface {
	BoundaryCases(flow string) ([]BoundaryCase, error)
}

// StaticProvider 本地静态实现：确定性输出，便于本地重试与比对。
type StaticProvider struct{}

// ErrUnknownFlow 在流程名不匹配时返回。
var ErrUnknownFlow = errors.New("未知流程名")

func (StaticProvider) BoundaryCases(flow string) ([]BoundaryCase, error) {
	if flow != FlowName {
		return nil, fmt.Errorf("%w: %q（期望 %q）", ErrUnknownFlow, flow, FlowName)
	}
	return []BoundaryCase{
		{
			Name: "跨日边界",
			Note: "UTC 23:30 在 Asia/Shanghai 已是次日，验证切换时区后跨日日期正确变化",
			Inputs: Inputs{
				Date:     "2026-12-05T23:30:00Z",
				Number:   1234567.891,
				Amount:   1234.5,
				Currency: "USD",
			},
			Configs: []Config{
				{Locale: "en-US", TimeZone: "UTC"},
				{Locale: "zh-CN", TimeZone: "Asia/Shanghai"},
				{Locale: "en-US", TimeZone: "America/New_York"},
			},
		},
		{
			Name: "货币小数位",
			Note: "JPY=0 位、USD=2 位、BHD=3 位小数，分别验证",
			Inputs: Inputs{
				Date:     "2026-01-01T00:00:00Z",
				Number:   0.5,
				Amount:   1234.567,
				Currency: "BHD",
			},
			Configs: []Config{
				{Locale: "ar-BH", TimeZone: "Asia/Bahrain"},
				{Locale: "ja-JP", TimeZone: "Asia/Tokyo"},
			},
		},
		{
			Name: "负数格式",
			Note: "负金额在不同 locale 下的符号位置与括号记法",
			Inputs: Inputs{
				Date:     "2026-06-15T12:00:00Z",
				Number:   -987654.321,
				Amount:   -1234.5,
				Currency: "EUR",
			},
			Configs: []Config{
				{Locale: "de-DE", TimeZone: "Europe/Berlin"},
				{Locale: "en-US", TimeZone: "America/Chicago"},
			},
		},
		{
			Name: "不支持 locale 回退",
			Note: "xx-INVALID 不受支持，应明确回退并标明来源，而不是抛错退出",
			Inputs: Inputs{
				Date:     "2026-03-10T07:30:00Z",
				Number:   42,
				Amount:   9.99,
				Currency: "JPY",
			},
			Configs: []Config{
				{Locale: "xx-INVALID", TimeZone: "Asia/Shanghai"},
				{Locale: "zh-CN", TimeZone: "Mars/Olympus_Mons"},
			},
		},
	}, nil
}
