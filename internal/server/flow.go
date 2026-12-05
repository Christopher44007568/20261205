package server

func fixedNodes() []Node {
	return []Node{
		{
			ID: "intake", Kind: "event", Label: "接入请求", Code: "FLOW_INTAKE", Status: "ACTIVE",
			X: 48, Y: 196, Width: 178, Height: 104, Lane: "discovery",
			Description: "接收外部事件并登记请求来源，逻辑坐标从左侧起点开始。",
		},
		{
			ID: "triage", Kind: "process", Label: "分诊评估", Code: "FLOW_TRIAGE", Status: "ACTIVE",
			X: 286, Y: 196, Width: 188, Height: 104, Lane: "discovery",
			Description: "按风险与业务类型分诊；连线始终绑定节点 ID，不绑定屏幕方向。",
		},
		{
			ID: "review", Kind: "decision", Label: "人工复核", Code: "FLOW_REVIEW", Status: "DRAFT",
			X: 548, Y: 72, Width: 190, Height: 104, Lane: "governance",
			Description: "高优先级请求进入人工复核，坐标在 RTL 下只做视觉镜像。",
		},
		{
			ID: "approve", Kind: "process", Label: "快速批准", Code: "FLOW_APPROVE", Status: "ACTIVE",
			X: 548, Y: 322, Width: 190, Height: 104, Lane: "governance",
			Description: "低风险请求直接批准，位置变化后选区和连线继续跟随节点 ID。",
		},
		{
			ID: "publish", Kind: "terminal", Label: "发布结果", Code: "FLOW_PUBLISH", Status: "ARCHIVED",
			X: 778, Y: 196, Width: 154, Height: 104, Lane: "delivery",
			Description: "流程终点。英文状态值以 LTR 隔离显示，不参与视觉镜像。",
		},
	}
}

func fixedEdges() []Edge {
	return []Edge{
		{ID: "edge-intake-triage", Source: "intake", Target: "triage", Label: "登记", Code: "EDGE_INTAKE_TRIAGE", DirectionHint: "logical-forward"},
		{ID: "edge-triage-review", Source: "triage", Target: "review", Label: "高风险", Code: "EDGE_TRIAGE_REVIEW", DirectionHint: "logical-forward"},
		{ID: "edge-triage-approve", Source: "triage", Target: "approve", Label: "低风险", Code: "EDGE_TRIAGE_APPROVE", DirectionHint: "logical-forward"},
		{ID: "edge-review-publish", Source: "review", Target: "publish", Label: "通过", Code: "EDGE_REVIEW_PUBLISH", DirectionHint: "logical-forward"},
		{ID: "edge-approve-publish", Source: "approve", Target: "publish", Label: "通过", Code: "EDGE_APPROVE_PUBLISH", DirectionHint: "logical-forward"},
	}
}

func fixedPanels() []Panel {
	return []Panel{
		{
			ID: "inspector", Side: "inline-end", Title: "节点检查器",
			Fields: []string{"id", "kind", "status", "logicalPosition", "code", "description"},
		},
		{
			ID: "sync", Side: "inline-start", Title: "视图同步",
			Fields: []string{"canvasRevision", "structureRevision", "winner", "archive"},
		},
	}
}

func fixedMenus() []Menu {
	return []Menu{
		{
			ID: "canvas-menu", Trigger: "更多", Align: "inline-start",
			Items: []string{"重新载入骨架", "重置布局", "确认当前结论", "同步两个视图"},
		},
		{
			ID: "node-menu", Trigger: "节点操作", Align: "inline-start",
			Items: []string{"选中节点", "逻辑右移 24", "逻辑左移 24", "删除节点"},
		},
	}
}

func fixedStatuses() []Status {
	return []Status{
		{ID: "status-intake", NodeID: "intake", Value: "ACTIVE", Tone: "positive"},
		{ID: "status-triage", NodeID: "triage", Value: "ACTIVE", Tone: "positive"},
		{ID: "status-review", NodeID: "review", Value: "DRAFT", Tone: "warning"},
		{ID: "status-approve", NodeID: "approve", Value: "ACTIVE", Tone: "positive"},
		{ID: "status-publish", NodeID: "publish", Value: "ARCHIVED", Tone: "neutral"},
	}
}
