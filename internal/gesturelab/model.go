package gesturelab

// PlanStep 描述指针手势冲突协调的一个步骤。
type PlanStep struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Detail string `json:"detail"`
	Kind   string `json:"kind"`
}

// RegionDescriptor 与前端 DOM 中的 [data-gesture-region] 一一对应。
type RegionDescriptor struct {
	ID       string   `json:"id"`
	Type     string   `json:"type"`
	Axis     string   `json:"axis"` // x / y / xy
	Depth    int      `json:"depth"`
	Supports []string `json:"supports"`
	Label    string   `json:"label"`
}

// Thresholds 是前后端共享的手势判定常量（前端 kernel 持有同值副本）。
type Thresholds struct {
	MoveThresholdPx int `json:"moveThresholdPx"`
	LongPressMS     int `json:"longPressMs"`
	LongPressSlopPx int `json:"longPressSlopPx"`
}

// DefaultPlan 返回协调台的五步计划。
func DefaultPlan() []PlanStep {
	return []PlanStep{
		{
			ID:     "capture-begin",
			Title:  "记录指针与候选区域链",
			Detail: "pointerdown 后只记录起点，不接管、不捕获。",
			Kind:   "record",
		},
		{
			ID:     "threshold",
			Title:  "达到移动阈值才判定",
			Detail: "位移超过 8px 后才计算主导轴，此前不抢占手势。",
			Kind:   "threshold",
		},
		{
			ID:     "direction",
			Title:  "按方向与层级协商",
			Detail: "从最内层候选开始，选择支持主导轴的区域。",
			Kind:   "arbitration",
		},
		{
			ID:     "capture-claim",
			Title:  "协商 Pointer Capture",
			Detail: "胜者调用 setPointerCapture，其余区域不再收到该手势。",
			Kind:   "capture",
		},
		{
			ID:     "cleanup",
			Title:  "结束清理与状态恢复",
			Detail: "pointerup/cancel 释放捕获、清理定时器并恢复快照。",
			Kind:   "cleanup",
		},
	}
}

// DefaultRegions 描述页面中的嵌套手势区域（6 个列表项各含一个横向轮播）。
func DefaultRegions() []RegionDescriptor {
	regions := []RegionDescriptor{
		{ID: "tab-strip", Type: "h-tabs", Axis: "x", Depth: 1, Supports: []string{"panX", "keyboard-x"}, Label: "顶部横向标签条"},
		{ID: "vertical-scroller", Type: "v-scroll", Axis: "y", Depth: 1, Supports: []string{"panY", "wheel", "keyboard-y"}, Label: "外层纵向滚动区"},
		{ID: "drag-list", Type: "drag-list", Axis: "y", Depth: 2, Supports: []string{"long-press-drag", "handle-drag", "keyboard-reorder"}, Label: "长按拖拽排序列表"},
	}
	for i := 1; i <= 6; i++ {
		regions = append(regions, RegionDescriptor{
			ID:       "h-carousel-" + itoa(i),
			Type:     "h-carousel",
			Axis:     "x",
			Depth:    3,
			Supports: []string{"panX", "keyboard-x", "buttons"},
			Label:    "列表项 " + itoa(i) + " 内嵌套横向轮播",
		})
	}
	return regions
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
