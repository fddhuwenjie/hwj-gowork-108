package service_test

import (
	"context"
	"testing"

	"hwj-gowork-108/internal/domain"
	"hwj-gowork-108/internal/service"
)

// TestBatchCannotBeInTwoCages 同一鱼群批次不得同时出现在两个网箱。
func TestBatchCannotBeInTwoCages(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	farm, area, cage, batch := e.setupStockedChain()
	_ = area

	cage2 := must[*domain.Cage](e.Cage.Deploy(ctx, service.DeployCageInput{FarmID: farm.ID, SeaAreaID: area.ID, Code: "CAGE-99", Capacity: 5000}))
	// 批次已 stocked，再次入场：状态机拒绝
	_, err := e.Batch.Stock(ctx, batch.ID, service.StockBatchInput{CageID: cage2.ID, Quantity: 100})
	assertErrCode(t, err, "state_conflict")
	_ = cage
}

// TestTransferInventoryConservation 转场数量必须与源网箱余量守恒。
func TestTransferInventoryConservation(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	_, _, cage, batch := e.setupStockedChain() // 5000 尾
	e.setupPlan(cage, batch)

	destArea := must[*domain.SeaArea](e.SeaArea.Create(ctx, service.CreateSeaAreaInput{Code: "SA-03", Name: "三号海域"}))

	// 申请量超过在箱余量 → 拒绝
	_, err := e.Transfer.Create(ctx, service.CreateTransferInput{
		BatchID: batch.ID, SourceCageID: cage.ID, DestSeaAreaID: destArea.ID, Quantity: 6000,
		ScheduledAt: e.nowMs() + 72*3600_000, Deadline: e.nowMs() + 96*3600_000,
	})
	assertErrCode(t, err, "inventory_violation")

	transfer := must[*domain.TransferRequest](e.Transfer.Create(ctx, service.CreateTransferInput{
		BatchID: batch.ID, SourceCageID: cage.ID, DestSeaAreaID: destArea.ID, Quantity: 4000,
		ScheduledAt: e.nowMs() + 72*3600_000, Deadline: e.nowMs() + 96*3600_000,
	}))
	transfer = must[*domain.TransferRequest](e.Transfer.Approve(ctx, transfer.ID, service.VersionInput{Version: 1}))

	// 第一棒 1500，账本与网箱同步扣减
	must[*domain.TransferHandover](e.Transfer.AddHandover(ctx, transfer.ID, service.TransferHandoverInput{FromParty: "场方", ToParty: "船", Quantity: 1500}))
	stock, err := e.activeStock(batch.ID)
	mustOK(e, err)
	if stock.Quantity != 3500 {
		t.Fatalf("账本余量应为 3500: %d", stock.Quantity)
	}
	cage = must[*domain.Cage](e.Cage.Get(ctx, cage.ID))
	if cage.CurrentQuantity != 3500 {
		t.Fatalf("网箱余量应为 3500: %d", cage.CurrentQuantity)
	}

	// 累计超申请量 → 守恒拒绝
	_, err = e.Transfer.AddHandover(ctx, transfer.ID, service.TransferHandoverInput{FromParty: "船", ToParty: "港", Quantity: 2501})
	assertErrCode(t, err, "inventory_violation")

	// 断链拒绝
	_, err = e.Transfer.AddHandover(ctx, transfer.ID, service.TransferHandoverInput{FromParty: "场方", ToParty: "港", Quantity: 100})
	assertErrCode(t, err, "handover_chain_broken")

	// 守恒审计为空
	violations := must[[]domain.InventoryViolation](e.Query.InventoryAudit(ctx))
	if len(violations) != 0 {
		t.Fatalf("不应存在守恒违规: %+v", violations)
	}
}

// TestTransferFreezesSnapshots 转场冻结鱼群批次、库存、规则与目的海域风险版本。
func TestTransferFreezesSnapshots(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	_, _, cage, batch := e.setupStockedChain()
	rv, plan := e.setupPlan(cage, batch)
	_ = plan

	destArea := must[*domain.SeaArea](e.SeaArea.Create(ctx, service.CreateSeaAreaInput{Code: "SA-04", Name: "四号海域", RiskLevel: "low"}))
	transfer := must[*domain.TransferRequest](e.Transfer.Create(ctx, service.CreateTransferInput{
		BatchID: batch.ID, SourceCageID: cage.ID, DestSeaAreaID: destArea.ID, Quantity: 1000,
		ScheduledAt: e.nowMs() + 72*3600_000, Deadline: e.nowMs() + 96*3600_000,
	}))
	if transfer.FrozenRuleVersionID != rv.ID {
		t.Fatalf("冻结规则版本错误")
	}
	if transfer.FrozenDestRiskLevel != "low" {
		t.Fatalf("冻结风险等级错误: %s", transfer.FrozenDestRiskLevel)
	}

	// 调整目的海域风险 → 在途转场快照不受影响
	destArea = must[*domain.SeaArea](e.SeaArea.UpdateRisk(ctx, destArea.ID, service.UpdateRiskInput{RiskLevel: "critical", Version: destArea.Version}))
	transfer = must[*domain.TransferRequest](e.Transfer.Get(ctx, transfer.ID))
	if transfer.FrozenDestRiskLevel != "low" {
		t.Fatalf("冻结风险等级被后续调整污染: %s", transfer.FrozenDestRiskLevel)
	}
	if destArea.RiskLevel != "critical" {
		t.Fatalf("海域风险应已调整")
	}
}

// TestVersionIsolationForRules 判定规则版本隔离：样本签收绑定计划冻结的版本，
// 即使同编码规则已启用新版本。
func TestVersionIsolationForRules(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	_, _, cage, batch := e.setupStockedChain()
	rv1, plan := e.setupPlan(cage, batch)

	// 启用同编码新版本
	rv2 := must[*domain.RuleVersion](e.Rule.Create(ctx, service.CreateRuleInput{Code: "WATER-STD", MinDissolvedOxygen: 6.0}))
	must[*domain.RuleVersion](e.Rule.Activate(ctx, rv2.ID))

	// 采样签收：轮次绑定计划冻结的旧版本
	_, round := e.collectToRound(plan, "V-1")
	if round.RuleVersionID != rv1.ID {
		t.Fatalf("轮次应绑定冻结版本 rv1: got %s", round.RuleVersionID)
	}

	// 旧版本应已退役
	old := must[string](e.ruleStatus(rv1.ID))
	if old != "retired" {
		t.Fatalf("旧规则版本应退役: %s", old)
	}
}
