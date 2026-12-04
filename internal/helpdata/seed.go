package helpdata

import "time"

func at(day int) time.Time { return time.Date(2026, 11, day, 9, 0, 0, 0, time.UTC) }

// Seed 返回本地帮助内容与配置：每个字段含摘要、示例、限制、关联设置，
// 部分字段保留多个内容版本，用于“冲突版本并列可核查”。
func Seed() (*Store, error) {
	records := []*Record{
		{
			FieldID: "retention.window",
			Label:   "数据保留窗口",
			Versions: []RecordVersion{
				{
					Version: 1, Updated: at(2),
					Summary: "控制历史反馈数据在本地聚合前保留的时间跨度。",
					Sections: []Section{
						{Kind: "example", Title: "示例", Body: "设为 30d 表示仅最近 30 天的记录参与聚合。"},
						{Kind: "restriction", Title: "限制", Body: "最小 1d，最大 365d；缩短窗口不会删除已导出的归档。"},
						{Kind: "related", Title: "关联设置", Body: "与归档策略联动。", Setting: "archive.policy"},
					},
				},
				{
					Version: 2, Updated: at(20),
					Summary: "控制历史反馈数据在本地聚合前保留的时间跨度，支持按渠道分别覆盖。",
					Sections: []Section{
						{Kind: "example", Title: "示例", Body: "全局 30d，可为“移动端”渠道单独覆盖为 14d。"},
						{Kind: "restriction", Title: "限制", Body: "最小 1d，最大 730d；渠道覆盖值必须小于等于全局值。"},
						{Kind: "related", Title: "关联设置", Body: "与归档策略、导出格式联动。", Setting: "archive.policy"},
						{Kind: "related", Title: "关联设置", Body: "导出时按窗口切片。", Setting: "export.format"},
					},
				},
			},
		},
		{
			FieldID: "archive.policy",
			Label:   "归档策略",
			Versions: []RecordVersion{
				{
					Version: 1, Updated: at(5),
					Summary: "决定超出保留窗口的数据是压缩归档还是立即清除。",
					Sections: []Section{
						{Kind: "example", Title: "示例", Body: "选择“压缩归档”后，超窗数据写入本地只读归档。"},
						{Kind: "restriction", Title: "限制", Body: "归档为单向操作，清除后不可恢复。"},
						{Kind: "related", Title: "关联设置", Body: "归档节奏受保留窗口约束。", Setting: "retention.window"},
					},
				},
			},
		},
		{
			FieldID: "export.format",
			Label:   "导出格式",
			Versions: []RecordVersion{
				{
					Version: 1, Updated: at(8),
					Summary: "设置导出文件的序列化格式与编码。",
					Sections: []Section{
						{Kind: "example", Title: "示例", Body: "jsonl 每行一条记录，适合流式处理。"},
						{Kind: "restriction", Title: "限制", Body: "csv 不支持嵌套字段，嵌套内容将被展平。"},
						{Kind: "related", Title: "关联设置", Body: "导出切片大小来自保留窗口。", Setting: "retention.window"},
					},
				},
			},
		},
		{
			FieldID: "notify.threshold",
			Label:   "告警阈值",
			Versions: []RecordVersion{
				{
					Version: 1, Updated: at(11),
					Summary: "当单位时间内新增反馈超过阈值时触发本地通知。",
					Sections: []Section{
						{Kind: "example", Title: "示例", Body: "阈值 100/h 表示一小时内超过 100 条即通知。"},
						{Kind: "restriction", Title: "限制", Body: "阈值过低会造成通知风暴，建议不低于 10/h。"},
						{Kind: "related", Title: "关联设置", Body: "通知渠道在告警策略中配置。", Setting: "archive.policy"},
					},
				},
			},
		},
	}
	// “长说明渐进展开器”按调用先后消费该队列。
	queue := []string{
		"retention.window",
		"archive.policy",
		"export.format",
		"notify.threshold",
	}
	return NewStore(records, queue), nil
}
