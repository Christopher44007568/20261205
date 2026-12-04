package form

// DemoForms returns the built-in sample forms used to exercise the simulator.
func DemoForms() []*FormDef {
	return []*FormDef{
		demoHealthy(),
		demoCycle(),
		demoContradiction(),
		demoUnreachable(),
	}
}

// demoHealthy is a four-step form covering visibility, required rules,
// validation and both forward and backward step jumps.
func demoHealthy() *FormDef {
	return &FormDef{
		ID:    "demo-healthy",
		Title: "活动报名（正常示例）",
		Steps: []Step{
			{ID: "s1", Title: "基本信息", NextStepID: "s2"},
			{ID: "s2", Title: "参会方式", NextStepID: "s3"},
			{ID: "s3", Title: "发票信息", NextStepID: "s4"},
			{ID: "s4", Title: "确认提交"},
		},
		Fields: []Field{
			{ID: "name", StepID: "s1", Label: "姓名", Type: FieldText, Initial: ""},
			{ID: "age", StepID: "s1", Label: "年龄", Type: FieldNumber, Initial: float64(0)},
			{ID: "attend", StepID: "s2", Label: "是否线下参会", Type: FieldBool, Initial: false},
			{ID: "transport", StepID: "s2", Label: "接驳车需求", Type: FieldSelect,
				Options: []string{"none", "station", "airport"}, Initial: "none"},
			{ID: "invoice", StepID: "s3", Label: "是否需要发票", Type: FieldBool, Initial: false},
			{ID: "taxNo", StepID: "s3", Label: "税号", Type: FieldText, Initial: ""},
			{ID: "confirm", StepID: "s4", Label: "确认信息无误", Type: FieldBool, Initial: false},
		},
		Rules: []Rule{
			{ID: "r-show-transport", Kind: RuleVisible, FieldID: "transport",
				When: Ref("attend"), Value: true},
			{ID: "r-hide-transport", Kind: RuleVisible, FieldID: "transport",
				When: Not(Ref("attend")), Value: false},
			{ID: "r-req-taxno", Kind: RuleRequired, FieldID: "taxNo",
				When: Ref("invoice"), Value: true},
			{ID: "r-age-min", Kind: RuleValidate, FieldID: "age",
				When:    Or(Gt(Ref("age"), Lit(float64(120))), Gt(Lit(float64(0)), Ref("age"))),
				Message: "年龄需在 0-120 之间"},
			// Cross-field validation: offline attendance requires a name.
			{ID: "r-name-for-transport", Kind: RuleValidate, FieldID: "name",
				When:    And(Ref("attend"), Eq(Ref("name"), Lit(""))),
				Message: "线下参会需填写姓名"},
			{ID: "r-jump-skip-invoice", Kind: RuleJump, StepID: "s2", ToStepID: "s4",
				When: Not(Ref("invoice"))},
			{ID: "r-jump-back", Kind: RuleJump, StepID: "s4", ToStepID: "s1",
				When: Not(Ref("confirm"))},
		},
	}
}

// demoCycle contains a visibility dependency loop: a depends on b and b on a.
func demoCycle() *FormDef {
	return &FormDef{
		ID:    "demo-cycle",
		Title: "循环规则（阻断示例）",
		Steps: []Step{{ID: "s1", Title: "第一步"}},
		Fields: []Field{
			{ID: "a", StepID: "s1", Label: "字段 A", Type: FieldBool},
			{ID: "b", StepID: "s1", Label: "字段 B", Type: FieldBool},
		},
		Rules: []Rule{
			{ID: "r-a", Kind: RuleVisible, FieldID: "a", When: Ref("b"), Value: true},
			{ID: "r-b", Kind: RuleVisible, FieldID: "b", When: Ref("a"), Value: true},
		},
	}
}

// demoContradiction demands required=true and required=false under mutually
// exclusive conditions on the same field.
func demoContradiction() *FormDef {
	return &FormDef{
		ID:    "demo-contradiction",
		Title: "矛盾必填（阻断示例）",
		Steps: []Step{{ID: "s1", Title: "第一步"}},
		Fields: []Field{
			{ID: "vip", StepID: "s1", Label: "VIP", Type: FieldBool},
			{ID: "code", StepID: "s1", Label: "邀请码", Type: FieldText},
		},
		Rules: []Rule{
			{ID: "r-req-on", Kind: RuleRequired, FieldID: "code",
				When: Ref("vip"), Value: true},
			{ID: "r-req-off", Kind: RuleRequired, FieldID: "code",
				When: Lit(true), Value: false},
		},
	}
}

// demoUnreachable has a step no edge reaches and a permanently hidden field.
func demoUnreachable() *FormDef {
	return &FormDef{
		ID:    "demo-unreachable",
		Title: "不可达字段（告警示例）",
		Steps: []Step{
			{ID: "s1", Title: "第一步", NextStepID: "s2"},
			{ID: "s2", Title: "第二步"},
			{ID: "s3", Title: "孤儿步骤"},
		},
		Fields: []Field{
			{ID: "q1", StepID: "s1", Label: "问题 1", Type: FieldBool},
			{ID: "q2", StepID: "s2", Label: "永远隐藏", Type: FieldText},
			{ID: "q3", StepID: "s3", Label: "孤儿字段", Type: FieldText},
		},
		Rules: []Rule{
			{ID: "r-hide-forever", Kind: RuleVisible, FieldID: "q2",
				When: Lit(true), Value: false},
		},
	}
}
