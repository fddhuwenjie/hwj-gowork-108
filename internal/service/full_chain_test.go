package service_test

import (
	"context"
	"testing"

	"hwj-gowork-108/internal/domain"
	"hwj-gowork-108/internal/service"
)

// TestFullChain 覆盖完整业务链：海域建档 → 网箱投放 → 批次登记 → 环境采集
// → 定时采样 → 样本交接 → 实验判定（阴性）→ 转场申请（冻结版本）→ 审批
// → 运输交接（守恒扣减）→ 许可签发 → 目的网箱放养 → 源网箱联动清空。
func TestFullChain(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	farm, area, cage, batch := e.setupStockedChain()

	// 环境采集
	sensor := must[*domain.Sensor](e.Sensor.RegisterSensor(ctx, cage.ID, service.RegisterSensorInput{Code: "DO-01", Model: "YSI", Metric: domain.MetricDissolvedOxygen}))
	must[*domain.SensorReading](e.Sensor.RecordReading(ctx, sensor.ID, service.RecordReadingInput{Value: 6.8, MeasuredAt: e.nowMs()}))
	feeding := must[*domain.FeedingRecord](e.Feeding.Record(ctx, cage.ID, service.RecordFeedingInput{BatchID: batch.ID, FeedType: "配合饲料", AmountKg: 12.5, Operator: "王工"}))
	if feeding.CageID != cage.ID {
		t.Fatalf("投喂记录网箱不符")
	}

	// 定时采样 → 交接 → 签收 → 阴性判定
	_, plan := e.setupPlan(cage, batch)
	sample, round := e.collectToRound(plan, "SMP-001")
	if sample.Status != domain.SampleResulted && round.Status != domain.RoundPending {
		t.Fatalf("签收前样本/轮次状态异常")
	}
	res := must[*domain.DeterminationResult](e.Determination.SubmitResult(ctx, round.ID, service.SubmitResultInput{Result: domain.ResultNegative, Lab: "中心实验室"}))
	if res.Archived {
		t.Fatalf("首个结果不应归档")
	}

	// 目的海域与目的网箱
	destArea := must[*domain.SeaArea](e.SeaArea.Create(ctx, service.CreateSeaAreaInput{Code: "SA-02", Name: "二号海域", RiskLevel: domain.RiskMedium}))
	destCage := must[*domain.Cage](e.Cage.Deploy(ctx, service.DeployCageInput{FarmID: farm.ID, SeaAreaID: destArea.ID, Code: "CAGE-02", Capacity: 8000}))

	// 转场申请：冻结版本快照
	now := e.nowMs()
	transfer := must[*domain.TransferRequest](e.Transfer.Create(ctx, service.CreateTransferInput{
		BatchID: batch.ID, SourceCageID: cage.ID, DestSeaAreaID: destArea.ID, Quantity: 5000,
		ScheduledAt: now + 72*3600_000, Deadline: now + 96*3600_000, Reason: "海域轮牧",
	}))
	if transfer.FrozenBatchVersion != 2 {
		t.Fatalf("冻结批次版本错误: %d", transfer.FrozenBatchVersion)
	}
	if transfer.FrozenSourceQuantity != 5000 || transfer.FrozenDestRiskLevel != domain.RiskMedium {
		t.Fatalf("冻结快照错误: %+v", transfer)
	}

	// 审批 → 运输交接（守恒） → 许可签发 → 使用
	transfer = must[*domain.TransferRequest](e.Transfer.Approve(ctx, transfer.ID, service.VersionInput{Version: 1}))
	if transfer.Status != domain.TransferApproved {
		t.Fatalf("审批后状态错误: %s", transfer.Status)
	}
	must[*domain.TransferHandover](e.Transfer.AddHandover(ctx, transfer.ID, service.TransferHandoverInput{FromParty: "场方", ToParty: "承运船", Quantity: 3000}))
	_, err := e.Transfer.AddHandover(ctx, transfer.ID, service.TransferHandoverInput{FromParty: "承运船", ToParty: "目的港", Quantity: 3000})
	assertErrCode(t, err, "inventory_violation") // 累计超申请量
	must[*domain.TransferHandover](e.Transfer.AddHandover(ctx, transfer.ID, service.TransferHandoverInput{FromParty: "承运船", ToParty: "目的港", Quantity: 2000}))

	transfer = must[*domain.TransferRequest](e.Transfer.Get(ctx, transfer.ID))
	if transfer.Status != domain.TransferInTransit {
		t.Fatalf("交接完成后状态应为 in_transit: %s", transfer.Status)
	}
	cage = must[*domain.Cage](e.Cage.Get(ctx, cage.ID))
	if cage.CurrentQuantity != 0 {
		t.Fatalf("源网箱余量应为 0: %d", cage.CurrentQuantity)
	}

	permit, _, err := e.Permit.Issue(ctx, transfer.ID, service.IssuePermitInput{DestCageID: destCage.ID, ExpiresAt: e.nowMs() + 48*3600_000})
	mustOK(e, err)
	if permit.Quantity != 5000 {
		t.Fatalf("许可数量错误: %d", permit.Quantity)
	}
	must[*domain.StockingPermit](e.Permit.Use(ctx, permit.ID))

	// 终态断言
	batch = must[*domain.FishBatch](e.Batch.Get(ctx, batch.ID))
	if batch.Status != domain.BatchRestocked {
		t.Fatalf("批次应为 restocked: %s", batch.Status)
	}
	transfer = must[*domain.TransferRequest](e.Transfer.Get(ctx, transfer.ID))
	if transfer.Status != domain.TransferCompleted {
		t.Fatalf("转场应为 completed: %s", transfer.Status)
	}
	src := must[*domain.Cage](e.Cage.Get(ctx, cage.ID))
	if src.Status != domain.CageCleared || src.CurrentQuantity != 0 {
		t.Fatalf("源网箱应联动清空: %+v", src)
	}
	dst := must[*domain.Cage](e.Cage.Get(ctx, destCage.ID))
	if dst.Status != domain.CageStocked || dst.CurrentQuantity != 5000 {
		t.Fatalf("目的网箱应在养 5000: %+v", dst)
	}

	// 守恒审计应为空
	violations := must[[]domain.InventoryViolation](e.Query.InventoryAudit(ctx))
	if len(violations) != 0 {
		t.Fatalf("库存审计应为空: %+v", violations)
	}

	// 审计历史完整（批次关键动作均可查）
	events := must[domain.Paged[domain.AuditEvent]](e.Audit.List(ctx, "batch", batch.ID, domain.Page{Limit: 100}))
	if len(events.Items) < 2 {
		t.Fatalf("批次审计事件应不少于 2 条: %d", len(events.Items))
	}
	_ = area
}

// TestBatchCloseKeepsAudit 批次注销保留审计历史。
func TestBatchCloseKeepsAudit(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	_, _, _, batch := e.setupStockedChain()

	mustOK(e, e.Batch.Close(ctx, batch.ID, service.CloseBatchInput{Reason: "全部出鱼", Version: 2}))
	closed := must[*domain.FishBatch](e.Batch.Get(ctx, batch.ID))
	if closed.Status != domain.BatchClosed || closed.CloseReason != "全部出鱼" {
		t.Fatalf("注销状态错误: %+v", closed)
	}
	// 重复注销 → 409
	err := e.Batch.Close(ctx, batch.ID, service.CloseBatchInput{Reason: "重复", Version: 3})
	assertErrCode(t, err, "state_conflict")
	// 历史仍可查
	events := must[domain.Paged[domain.AuditEvent]](e.Audit.List(ctx, "batch", batch.ID, domain.Page{Limit: 100}))
	found := false
	for _, ev := range events.Items {
		if ev.Action == "batch_closed" {
			found = true
		}
	}
	if !found {
		t.Fatalf("注销审计事件缺失")
	}
}
