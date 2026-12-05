package seed

import (
	"termbench/internal/store"
)

// Load 写入演示数据。两个 "order" 概念同名不同义，必须分开裁决。
func Load(st *store.Store) error {
	concepts := []store.Concept{
		{ID: "c-order-ecom", SourceTerm: "order", Domain: "电商交易", Language: "en", Note: "用户下单产生的交易订单"},
		{ID: "c-order-fin", SourceTerm: "order", Domain: "金融支付", Language: "en", Note: "银行/支付机构的指令与委托"},
		{ID: "c-settle", SourceTerm: "settlement", Domain: "金融支付", Language: "en", Note: "资金清算与结算动作"},
		{ID: "c-refund", SourceTerm: "refund", Domain: "售后客服", Language: "en", Note: "退款流程及状态"},
	}
	for _, c := range concepts {
		if _, err := st.CreateConcept(c); err != nil {
			return err
		}
	}

	terms := []store.ModuleTerm{
		{ID: "t-1", ConceptID: "c-order-ecom", Module: "订单中心", SourceTerm: "order", Domain: "电商交易", Language: "en", Definition: "买家提交的一笔购买请求，含商品、金额、收货信息", CurrentTranslation: "订单"},
		{ID: "t-2", ConceptID: "c-order-ecom", Module: "履约服务", SourceTerm: "order", Domain: "电商交易", Language: "en", Definition: "进入履约流程的交易单据，驱动仓储与配送", CurrentTranslation: "订单"},
		{ID: "t-3", ConceptID: "c-order-ecom", Module: "数据报表", SourceTerm: "order", Domain: "电商交易", Language: "en", Definition: "统计口径中的下单记录，用于 GMV 等指标", CurrentTranslation: "下单记录"},
		{ID: "t-4", ConceptID: "c-order-fin", Module: "支付网关", SourceTerm: "order", Domain: "金融支付", Language: "en", Definition: "支付指令报文，标识一次资金划转请求", CurrentTranslation: "指令"},
		{ID: "t-5", ConceptID: "c-order-fin", Module: "对账平台", SourceTerm: "order", Domain: "金融支付", Language: "en", Definition: "渠道侧的交易委托单，用于对账匹配", CurrentTranslation: "委托单"},
		{ID: "t-6", ConceptID: "c-settle", Module: "支付网关", SourceTerm: "settlement", Domain: "金融支付", Language: "en", Definition: "按清算批次完成的资金结算", CurrentTranslation: "结算"},
		{ID: "t-7", ConceptID: "c-settle", Module: "对账平台", SourceTerm: "settlement", Domain: "金融支付", Language: "en", Definition: "跨机构债权债务的清算轧差过程", CurrentTranslation: "清算"},
		{ID: "t-8", ConceptID: "c-refund", Module: "售后客服", SourceTerm: "refund", Domain: "售后客服", Language: "en", Definition: "客服发起的退款工单及处理状态", CurrentTranslation: "退款"},
		{ID: "t-9", ConceptID: "c-refund", Module: "支付网关", SourceTerm: "refund", Domain: "售后客服", Language: "en", Definition: "原路退回资金的支付侧动作", CurrentTranslation: "退款交易"},
	}
	for _, t := range terms {
		if _, err := st.UpsertModuleTerm(t); err != nil {
			return err
		}
	}

	candidates := []store.Candidate{
		{ID: "cd-1", ConceptID: "c-order-ecom", Translation: "订单", Domain: "电商交易", Context: "下单、履约、报表通用", Evidence: "《电商术语规范 v3》第 2.1 节", SourceModule: "订单中心", CreatedBy: "术语管理员"},
		{ID: "cd-2", ConceptID: "c-order-ecom", Translation: "下单记录", Domain: "电商交易", Context: "仅统计报表语境", Evidence: "数据中台 2026 指标口径评审纪要", SourceModule: "数据报表", CreatedBy: "术语管理员"},
		{ID: "cd-3", ConceptID: "c-order-fin", Translation: "支付指令", Domain: "金融支付", Context: "支付报文与通道交互", Evidence: "支付网关接口文档 glossary", SourceModule: "支付网关", CreatedBy: "术语管理员"},
		{ID: "cd-4", ConceptID: "c-order-fin", Translation: "委托单", Domain: "金融支付", Context: "对账与渠道侧单据", Evidence: "对账平台术语表 2026Q3", SourceModule: "对账平台", CreatedBy: "术语管理员"},
		{ID: "cd-5", ConceptID: "c-settle", Translation: "结算", Domain: "金融支付", Context: "资金最终入账", Evidence: "支付网关交易词典", SourceModule: "支付网关", CreatedBy: "术语管理员"},
		{ID: "cd-6", ConceptID: "c-settle", Translation: "清算", Domain: "金融支付", Context: "轧差与机构间处理", Evidence: "清算业务白皮书第 4 章", SourceModule: "对账平台", CreatedBy: "术语管理员"},
		{ID: "cd-7", ConceptID: "c-refund", Translation: "退款", Domain: "售后客服", Context: "客服工单与用户文案", Evidence: "售后话术规范 v2", SourceModule: "售后客服", CreatedBy: "术语管理员"},
		{ID: "cd-8", ConceptID: "c-refund", Translation: "退款交易", Domain: "售后客服", Context: "支付侧资金动作", Evidence: "网关交易类型枚举说明", SourceModule: "支付网关", CreatedBy: "术语管理员"},
	}
	for _, cand := range candidates {
		if _, err := st.AddCandidate(cand); err != nil {
			return err
		}
	}

	samples := []store.Sample{
		{ID: "sp-1", BizID: "BIZ-1001", Scenario: "checkout", ConceptID: "c-order-ecom", SourceText: "Your order has been placed successfully.", ContextHint: "结算成功页用户提示", OccurredAt: "2026-11-20T08:12:00Z"},
		{ID: "sp-2", BizID: "BIZ-1001", Scenario: "aftersale", ConceptID: "c-refund", SourceText: "Refund will be processed within 3 business days.", ContextHint: "售后工单回复模板", OccurredAt: "2026-11-21T03:40:00Z"},
		{ID: "sp-3", BizID: "BIZ-1002", Scenario: "payment", ConceptID: "c-order-fin", SourceText: "The payment order was rejected by the channel.", ContextHint: "通道拒单日志，金融语境", OccurredAt: "2026-11-22T10:05:00Z"},
		{ID: "sp-4", BizID: "BIZ-1002", Scenario: "reconcile", ConceptID: "c-settle", SourceText: "Settlement batch closed at 23:59.", ContextHint: "日终清算批次报表", OccurredAt: "2026-11-22T16:00:00Z"},
	}
	for _, sample := range samples {
		if _, err := st.AddSample(sample); err != nil {
			return err
		}
	}
	return nil
}
