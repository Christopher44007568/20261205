package main

// Record is a single data row. ID is the stable identity used for
// selection, sorting and focus mapping across layouts.
type Record struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Email   string `json:"email"`
	Role    string `json:"role"`
	Status  string `json:"status"`
	Updated string `json:"updated"`
}

// Column describes a field with a display priority. Lower priority
// values are more important: they survive longest when space shrinks
// and lead the field order inside cards. Hiding a column never
// reorders records.
type Column struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Priority int    `json:"priority"`
}

func columns() []Column {
	return []Column{
		{Key: "name", Label: "姓名", Priority: 1},
		{Key: "status", Label: "状态", Priority: 2},
		{Key: "role", Label: "角色", Priority: 3},
		{Key: "updated", Label: "更新时间", Priority: 4},
		{Key: "email", Label: "邮箱", Priority: 5},
	}
}

func dataset() []Record {
	return []Record{
		{ID: "r-001", Name: "林晓雨", Email: "xiaoyu.lin@example.com", Role: "管理员", Status: "活跃", Updated: "2026-12-01 09:12"},
		{ID: "r-002", Name: "陈志远", Email: "zhiyuan.chen@example.com", Role: "编辑", Status: "活跃", Updated: "2026-11-30 18:40"},
		{ID: "r-003", Name: "王梦琪", Email: "mengqi.wang@example.com", Role: "查看者", Status: "停用", Updated: "2026-11-28 14:05"},
		{ID: "r-004", Name: "赵子昂", Email: "ziang.zhao@example.com", Role: "编辑", Status: "活跃", Updated: "2026-12-02 11:27"},
		{ID: "r-005", Name: "孙可欣", Email: "kexin.sun@example.com", Role: "查看者", Status: "待审核", Updated: "2026-12-03 08:55"},
		{ID: "r-006", Name: "周文博", Email: "wenbo.zhou@example.com", Role: "管理员", Status: "活跃", Updated: "2026-12-04 16:31"},
		{ID: "r-007", Name: "吴雅静", Email: "yajing.wu@example.com", Role: "编辑", Status: "停用", Updated: "2026-11-25 10:02"},
		{ID: "r-008", Name: "郑浩然", Email: "haoran.zheng@example.com", Role: "查看者", Status: "活跃", Updated: "2026-12-04 20:18"},
		{ID: "r-009", Name: "冯思彤", Email: "sitong.feng@example.com", Role: "编辑", Status: "待审核", Updated: "2026-12-02 07:44"},
		{ID: "r-010", Name: "何俊杰", Email: "junjie.he@example.com", Role: "管理员", Status: "活跃", Updated: "2026-12-05 09:03"},
		{ID: "r-011", Name: "郭芷若", Email: "zhiruo.guo@example.com", Role: "查看者", Status: "活跃", Updated: "2026-12-01 22:56"},
		{ID: "r-012", Name: "高启航", Email: "qihang.gao@example.com", Role: "编辑", Status: "停用", Updated: "2026-11-29 13:37"},
	}
}
