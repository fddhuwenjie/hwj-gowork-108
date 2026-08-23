package service_test

import (
	"context"
	"testing"
	"time"

	"hwj-gowork-108/internal/domain"
	"hwj-gowork-108/internal/service"
)

// TestIdempotentCollect 采样接收幂等：同键重放返回首次结果，同键不同载荷冲突。
func TestIdempotentCollect(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	_, _, cage, batch := e.setupStockedChain()
	_, plan := e.setupPlan(cage, batch)

	in := service.CollectInput{SampleNo: "I-1", Collector: "甲", IdempotencyKey: "collect-key-1"}
	first, replayed, err := e.Sampling.Collect(ctx, plan.ID, in)
	mustOK(e, err)
	if replayed {
		t.Fatalf("首次请求不应为重放")
	}
	second, replayed, err := e.Sampling.Collect(ctx, plan.ID, in)
	mustOK(e, err)
	if !replayed {
		t.Fatalf("重复请求应命中幂等重放")
	}
	if second.ID != first.ID || second.SampleNo != first.SampleNo {
		t.Fatalf("重放响应应与首次一致")
	}

	// 同键不同载荷 → 409 idempotency_conflict
	_, _, err = e.Sampling.Collect(ctx, plan.ID, service.CollectInput{SampleNo: "I-2", Collector: "甲", IdempotencyKey: "collect-key-1"})
	assertErrCode(t, err, "idempotency_conflict")
}

// TestIdempotentHandover 样本交接幂等。
func TestIdempotentHandover(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	_, _, cage, batch := e.setupStockedChain()
	_, plan := e.setupPlan(cage, batch)
	sample, _, err := e.Sampling.Collect(ctx, plan.ID, service.CollectInput{SampleNo: "I-3", Collector: "甲"})
	mustOK(e, err)

	in := service.HandoverInput{FromParty: "甲", ToParty: "乙", IdempotencyKey: "ho-key-1"}
	h1, replayed, err := e.Sampling.AddHandover(ctx, sample.ID, in)
	mustOK(e, err)
	h2, replayed, err := e.Sampling.AddHandover(ctx, sample.ID, in)
	mustOK(e, err)
	if !replayed || h1.ID != h2.ID {
		t.Fatalf("交接幂等重放失败")
	}
	chain := must[[]domain.SampleHandover](e.Sampling.ListHandovers(ctx, sample.ID))
	if len(chain) != 1 {
		t.Fatalf("幂等重放不应产生重复交接: %d", len(chain))
	}
}

// TestIdempotentDisinfectionAndPermit 消毒创建与许可签发幂等。
func TestIdempotentDisinfectionAndPermit(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	farm, area, cage, batch := e.setupStockedChain()
	_, plan := e.setupPlan(cage, batch)
	_, round := e.collectToRound(plan, "I-4")
	must[*domain.DeterminationResult](e.Determination.SubmitResult(ctx, round.ID, service.SubmitResultInput{Result: "negative", Lab: "A"}))

	// 消毒幂等
	din := service.CreateDisinfectionInput{
		TargetType: "equipment", TargetID: "PUMP-01", Agent: "二氧化氯",
		Operator: "丙", ExpiresAt: e.nowMs() + 72*3600_000, IdempotencyKey: "dis-key-1",
	}
	d1, replayed, err := e.Disinfection.Create(ctx, din)
	mustOK(e, err)
	d2, replayed, err := e.Disinfection.Create(ctx, din)
	mustOK(e, err)
	if !replayed || d1.ID != d2.ID {
		t.Fatalf("消毒幂等重放失败")
	}
	// 关闭后不再阻断
	must[*domain.DisinfectionBatch](e.Disinfection.Close(ctx, d1.ID, service.VersionInput{Version: 1}))

	// 走完转场审批与交接
	destArea := must[*domain.SeaArea](e.SeaArea.Create(ctx, service.CreateSeaAreaInput{Code: "SA-05", Name: "五号海域"}))
	destCage := must[*domain.Cage](e.Cage.Deploy(ctx, service.DeployCageInput{FarmID: farm.ID, SeaAreaID: destArea.ID, Code: "CAGE-05", Capacity: 9000}))
	transfer := must[*domain.TransferRequest](e.Transfer.Create(ctx, service.CreateTransferInput{
		BatchID: batch.ID, SourceCageID: cage.ID, DestSeaAreaID: destArea.ID, Quantity: 5000,
		ScheduledAt: e.nowMs() + 72*3600_000, Deadline: e.nowMs() + 96*3600_000,
	}))
	transfer = must[*domain.TransferRequest](e.Transfer.Approve(ctx, transfer.ID, service.VersionInput{Version: 1}))
	must[*domain.TransferHandover](e.Transfer.AddHandover(ctx, transfer.ID, service.TransferHandoverInput{FromParty: "场方", ToParty: "船", Quantity: 5000}))
	_ = area

	// 许可签发幂等
	pin := service.IssuePermitInput{DestCageID: destCage.ID, ExpiresAt: e.nowMs() + 24*3600_000, IdempotencyKey: "permit-key-1"}
	p1, replayed, err := e.Permit.Issue(ctx, transfer.ID, pin)
	mustOK(e, err)
	p2, replayed, err := e.Permit.Issue(ctx, transfer.ID, pin)
	mustOK(e, err)
	if !replayed || p1.ID != p2.ID || p1.PermitNo != p2.PermitNo {
		t.Fatalf("许可幂等重放失败")
	}
}

// TestOptimisticLock 更新采用乐观锁：版本不符返回 version_conflict。
func TestOptimisticLock(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	_, area, cage, batch := e.setupStockedChain()

	// 海域风险更新：旧版本 → 冲突
	_, err := e.SeaArea.UpdateRisk(ctx, area.ID, service.UpdateRiskInput{RiskLevel: "high", Version: area.Version + 99})
	assertErrCode(t, err, "version_conflict")
	updated := must[*domain.SeaArea](e.SeaArea.UpdateRisk(ctx, area.ID, service.UpdateRiskInput{RiskLevel: "high", Version: area.Version}))
	if updated.Version != area.Version+1 {
		t.Fatalf("版本应递增: %d", updated.Version)
	}

	// 批次注销：错误版本 → 冲突
	err = e.Batch.Close(ctx, batch.ID, service.CloseBatchInput{Reason: "x", Version: 99})
	assertErrCode(t, err, "version_conflict")

	// 转场审批：错误版本 → 冲突
	e.setupPlan(cage, batch)
	destArea := must[*domain.SeaArea](e.SeaArea.Create(ctx, service.CreateSeaAreaInput{Code: "SA-07", Name: "七号海域"}))
	transfer := must[*domain.TransferRequest](e.Transfer.Create(ctx, service.CreateTransferInput{
		BatchID: batch.ID, SourceCageID: cage.ID, DestSeaAreaID: destArea.ID, Quantity: 100,
		ScheduledAt: e.nowMs() + 72*3600_000, Deadline: e.nowMs() + 96*3600_000,
	}))
	_, err = e.Transfer.Approve(ctx, transfer.ID, service.VersionInput{Version: 99})
	assertErrCode(t, err, "version_conflict")
	must[*domain.TransferRequest](e.Transfer.Approve(ctx, transfer.ID, service.VersionInput{Version: 1}))
	// 重复审批：状态已迁移 → 状态冲突
	_, err = e.Transfer.Approve(ctx, transfer.ID, service.VersionInput{Version: 2})
	assertErrCode(t, err, "state_conflict")
}

// TestTransactionRollback 事务完整回滚：失败的多步写入不产生部分状态。
func TestTransactionRollback(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	_, _, cage, batch := e.setupStockedChain()
	_, plan := e.setupPlan(cage, batch)

	// 窗口外采样：样本写入在事务内随后失败回滚，计划仍为 scheduled 且无样本
	e.clk.Advance(3 * time.Hour) // 越过窗口
	_, _, err := e.Sampling.Collect(ctx, plan.ID, service.CollectInput{SampleNo: "R-1", Collector: "甲"})
	assertErrCode(t, err, "outside_sample_window")
	plan = must[*domain.SamplingPlan](e.Sampling.GetPlan(ctx, plan.ID))
	if plan.Status != "scheduled" {
		t.Fatalf("回滚后计划应保持 scheduled: %s", plan.Status)
	}

	// 交接超量：扣减回滚，库存不变
	destArea := must[*domain.SeaArea](e.SeaArea.Create(ctx, service.CreateSeaAreaInput{Code: "SA-06", Name: "六号海域"}))
	transfer := must[*domain.TransferRequest](e.Transfer.Create(ctx, service.CreateTransferInput{
		BatchID: batch.ID, SourceCageID: cage.ID, DestSeaAreaID: destArea.ID, Quantity: 2000,
		ScheduledAt: e.nowMs() + 72*3600_000, Deadline: e.nowMs() + 96*3600_000,
	}))
	must[*domain.TransferRequest](e.Transfer.Approve(ctx, transfer.ID, service.VersionInput{Version: 1}))
	_, err = e.Transfer.AddHandover(ctx, transfer.ID, service.TransferHandoverInput{FromParty: "场方", ToParty: "船", Quantity: 2001})
	assertErrCode(t, err, "inventory_violation")
	cage = must[*domain.Cage](e.Cage.Get(ctx, cage.ID))
	if cage.CurrentQuantity != 5000 {
		t.Fatalf("回滚后网箱库存应不变: %d", cage.CurrentQuantity)
	}
	violations := must[[]domain.InventoryViolation](e.Query.InventoryAudit(ctx))
	if len(violations) != 0 {
		t.Fatalf("回滚后不应产生守恒违规: %+v", violations)
	}
}
