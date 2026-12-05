package service

import (
	"errors"
	"testing"

	"termbench/internal/seed"
	"termbench/internal/store"
)

func newTestStore(t *testing.T) *store.Store {
	t.Helper()
	st := store.New()
	if err := seed.Load(st); err != nil {
		t.Fatalf("seed: %v", err)
	}
	return st
}

// 裁决成功后模块译法必须保持不变，只能显式采纳。
func TestDecideDoesNotSilentlyAdopt(t *testing.T) {
	st := newTestStore(t)
	svc := New(st)

	arb, err := svc.Decide(DecideRequest{
		ConceptID: "c-order-ecom", CandidateID: "cd-1",
		Operator: "alice", Reason: "电商语境统一为订单",
	})
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if arb.Status != store.StatusDecided {
		t.Fatalf("unexpected status %s", arb.Status)
	}
	detail, _ := st.GetConceptDetail("c-order-ecom")
	for _, term := range detail.Terms {
		if term.CurrentTranslation == arb.ChosenTranslation && term.Module == "数据报表" {
			t.Fatalf("裁决不得静默改写模块译法: %+v", term)
		}
	}
	for _, ad := range detail.Adoptions {
		if ad.Status != store.AdoptionPending {
			t.Fatalf("裁决后采纳单应为 pending，实际 %s", ad.Status)
		}
	}

	if _, err := st.ApplyAdoption("c-order-ecom", "数据报表", "bob"); err != nil {
		t.Fatalf("adopt: %v", err)
	}
	detail, _ = st.GetConceptDetail("c-order-ecom")
	for _, term := range detail.Terms {
		if term.Module == "数据报表" && term.CurrentTranslation != "订单" {
			t.Fatalf("显式采纳后译法应为订单，实际 %q", term.CurrentTranslation)
		}
	}
}

// 流水线任意步骤失败都返回错误，且不会产生 decided 裁决。
func TestDecideFailureIsNotDisguised(t *testing.T) {
	for _, step := range Steps() {
		t.Run(step, func(t *testing.T) {
			st := newTestStore(t)
			svc := New(st)
			_, err := svc.Decide(DecideRequest{
				ConceptID: "c-order-ecom", CandidateID: "cd-1",
				Operator: "alice", Reason: "故障演练", FailStep: step,
			})
			var stepErr *ErrStepFailed
			if !errors.As(err, &stepErr) || stepErr.Step != step {
				t.Fatalf("步骤 %s 应返回 ErrStepFailed，实际 %v", step, err)
			}
			if arb, ok := st.GetArbitration("c-order-ecom"); ok && arb.Status == store.StatusDecided {
				t.Fatalf("失败流程不得留下 decided 裁决: %+v", arb)
			}
			detail, _ := st.GetConceptDetail("c-order-ecom")
			for _, term := range detail.Terms {
				if term.CurrentTranslation != seedCurrent(term.Module) {
					t.Fatalf("失败流程不得改写模块译法: %+v", term)
				}
			}
		})
	}
}

func seedCurrent(module string) string {
	switch module {
	case "订单中心", "履约服务":
		return "订单"
	case "数据报表":
		return "下单记录"
	}
	return ""
}

// 撤回裁决：模块恢复旧译法，但理由、操作者与流水保留可查。
func TestWithdrawRestoresAndKeepsHistory(t *testing.T) {
	st := newTestStore(t)
	svc := New(st)
	_, err := svc.Decide(DecideRequest{
		ConceptID: "c-order-ecom", CandidateID: "cd-1",
		Operator: "alice", Reason: "统一为订单",
	})
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if _, err := st.ApplyAdoption("c-order-ecom", "数据报表", "bob"); err != nil {
		t.Fatalf("adopt: %v", err)
	}

	arb, err := st.WithdrawArbitration("c-order-ecom", "carol", "业务方提出异议")
	if err != nil {
		t.Fatalf("withdraw: %v", err)
	}
	if arb.Status != store.StatusWithdrawn || arb.Reason != "统一为订单" {
		t.Fatalf("撤回后状态/理由异常: %+v", arb)
	}
	if arb.Operator != "alice" {
		t.Fatalf("撤回不得抹除原操作者，实际 %s", arb.Operator)
	}
	detail, _ := st.GetConceptDetail("c-order-ecom")
	for _, term := range detail.Terms {
		if term.Module == "数据报表" && term.CurrentTranslation != "下单记录" {
			t.Fatalf("撤回应恢复旧译法，实际 %q", term.CurrentTranslation)
		}
	}
	found := false
	for _, h := range detail.History {
		if h.Action == "withdraw" && h.Operator == "carol" {
			found = true
		}
	}
	if !found {
		t.Fatal("撤回流水缺失")
	}
}

// 模块更新后，已采纳裁决的模块进入待复核。
func TestModuleUpdateTriggersReview(t *testing.T) {
	st := newTestStore(t)
	svc := New(st)
	if _, err := svc.Decide(DecideRequest{
		ConceptID: "c-order-ecom", CandidateID: "cd-1",
		Operator: "alice", Reason: "统一",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.ApplyAdoption("c-order-ecom", "数据报表", "bob"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertModuleTerm(store.ModuleTerm{
		ConceptID: "c-order-ecom", Module: "数据报表", SourceTerm: "order",
		Domain: "电商交易", Language: "en",
		Definition:         "报表口径调整为实时下单流水",
		CurrentTranslation: "下单流水",
	}); err != nil {
		t.Fatal(err)
	}
	groups := st.ListGroups(store.GroupFilter{Status: store.StatusReview})
	if len(groups) != 1 || groups[0].Concept.ID != "c-order-ecom" {
		t.Fatalf("应出现 1 个待复核分组，实际 %+v", groups)
	}
	if len(groups[0].ReviewModules) != 1 || groups[0].ReviewModules[0] != "数据报表" {
		t.Fatalf("待复核模块异常: %+v", groups[0].ReviewModules)
	}
}

// 同名不同义术语必须是两个独立概念，可分别裁决、独立筛选。
func TestSameNameDifferentMeaningKeptSeparate(t *testing.T) {
	st := newTestStore(t)
	groups := st.ListGroups(store.GroupFilter{Keyword: "order"})
	ids := map[string]bool{}
	for _, g := range groups {
		ids[g.Concept.ID] = true
	}
	if !ids["c-order-ecom"] || !ids["c-order-fin"] {
		t.Fatalf("两个同名概念必须并列存在: %+v", ids)
	}

	svc := New(st)
	if _, err := svc.Decide(DecideRequest{
		ConceptID: "c-order-ecom", CandidateID: "cd-1",
		Operator: "alice", Reason: "电商侧统一",
	}); err != nil {
		t.Fatal(err)
	}
	finDetail, _ := st.GetConceptDetail("c-order-fin")
	if finDetail.Arbitration != nil {
		t.Fatal("裁决一个概念不得影响同名不同义的另一个概念")
	}
}

// 数据服务按业务标识返回样例，并支持场景切换。
func TestSampleQueryByBizAndScenario(t *testing.T) {
	st := newTestStore(t)
	all := st.QuerySamples("BIZ-1001", "")
	if len(all) != 2 {
		t.Fatalf("BIZ-1001 应有 2 条样例，实际 %d", len(all))
	}
	one := st.QuerySamples("BIZ-1001", "aftersale")
	if len(one) != 1 || one[0].ConceptID != "c-refund" {
		t.Fatalf("场景切换过滤异常: %+v", one)
	}
	if got := st.QuerySamples("BIZ-404", ""); len(got) != 0 {
		t.Fatalf("未知业务标识应返回空，实际 %+v", got)
	}
}

// 已裁决概念重复裁决必须被冲突检查拦截。
func TestDoubleDecideRejected(t *testing.T) {
	st := newTestStore(t)
	svc := New(st)
	req := DecideRequest{
		ConceptID: "c-settle", CandidateID: "cd-5",
		Operator: "alice", Reason: "首次裁决",
	}
	if _, err := svc.Decide(req); err != nil {
		t.Fatal(err)
	}
	_, err := svc.Decide(req)
	var stepErr *ErrStepFailed
	if !errors.As(err, &stepErr) || stepErr.Step != StepCheckConflict {
		t.Fatalf("重复裁决应在冲突检查步骤失败，实际 %v", err)
	}
}

// 模块更新进入待复核后撤回：采纳单关闭，模块自身更新的译法不被覆盖。
func TestWithdrawAfterModuleUpdateKeepsModuleTranslation(t *testing.T) {
	st := newTestStore(t)
	svc := New(st)
	if _, err := svc.Decide(DecideRequest{
		ConceptID: "c-order-ecom", CandidateID: "cd-1",
		Operator: "alice", Reason: "统一",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.ApplyAdoption("c-order-ecom", "数据报表", "bob"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertModuleTerm(store.ModuleTerm{
		ConceptID: "c-order-ecom", Module: "数据报表", SourceTerm: "order",
		Domain: "电商交易", Language: "en",
		Definition:         "实时流水",
		CurrentTranslation: "下单流水",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.WithdrawArbitration("c-order-ecom", "carol", "异议"); err != nil {
		t.Fatal(err)
	}
	detail, _ := st.GetConceptDetail("c-order-ecom")
	for _, term := range detail.Terms {
		if term.Module == "数据报表" && term.CurrentTranslation != "下单流水" {
			t.Fatalf("模块自身更新值应保留，实际 %q", term.CurrentTranslation)
		}
	}
	for _, ad := range detail.Adoptions {
		if ad.Status != store.AdoptionReverted {
			t.Fatalf("撤回后全部采纳单应为 reverted，实际 %s", ad.Status)
		}
	}
}
