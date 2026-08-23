package service_test

import (
	"context"
	"testing"
	"time"

	"hwj-gowork-108/internal/domain"
	"hwj-gowork-108/internal/service"
)

// TestPermitGateBlockedByOpenPositive 未关闭阳性判定阻断许可签发。
func TestPermitGateBlockedByOpenPositive(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	farm, _, cage, batch := e.setupStockedChain()
	_, plan := e.setupPlan(cage, batch)
	_, round := e.collectToRound(plan, "P-1")
	positive := must[*domain.DeterminationResult](e.Determination.SubmitResult(ctx, round.ID, service.SubmitResultInput{Result: "positive", Pathogen: "刺激隐核虫", Lab: "A"}))

	// 隔离
	zone := must[*domain.QuarantineZone](e.Quarantine.CreateZone(ctx, service.CreateZoneInput{SeaAreaID: cage.SeaAreaID, Name: "隔离一区", Capacity: 2000}))
	rec := must[*domain.QuarantineRecord](e.Quarantine.QuarantineBatch(ctx, batch.ID, service.QuarantineBatchInput{
		ZoneID: zone.ID, ResultID: positive.ID, Reason: "检出刺激隐核虫", Deadline: e.nowMs() + 7*24*3600_000,
	}))
	b := must[*domain.FishBatch](e.Batch.Get(ctx, batch.ID))
	if b.Status != domain.BatchQuarantined {
		t.Fatalf("批次应处于隔离: %s", b.Status)
	}

	// 隔离中可创建转场申请并审批，但许可签发被闸口阻断
	destArea := must[*domain.SeaArea](e.SeaArea.Create(ctx, service.CreateSeaAreaInput{Code: "SA-08", Name: "八号海域"}))
	destCage := must[*domain.Cage](e.Cage.Deploy(ctx, service.DeployCageInput{FarmID: farm.ID, SeaAreaID: destArea.ID, Code: "CAGE-08", Capacity: 9000}))
	transfer := must[*domain.TransferRequest](e.Transfer.Create(ctx, service.CreateTransferInput{
		BatchID: batch.ID, SourceCageID: cage.ID, DestSeaAreaID: destArea.ID, Quantity: 5000,
		ScheduledAt: e.nowMs() + 72*3600_000, Deadline: e.nowMs() + 96*3600_000,
	}))
	must[*domain.TransferRequest](e.Transfer.Approve(ctx, transfer.ID, service.VersionInput{Version: 1}))
	_, _, err := e.Permit.Issue(ctx, transfer.ID, service.IssuePermitInput{DestCageID: destCage.ID, ExpiresAt: e.nowMs() + 24*3600_000})
	assertErrCode(t, err, "permit_gate_blocked")

	// 治疗完成：关闭阳性判定 → 解除隔离 → 许可放行
	must[*domain.DeterminationResult](e.Determination.CloseResult(ctx, positive.ID, service.CloseResultInput{Note: "药浴治疗完成"}))
	must[*domain.QuarantineRecord](e.Quarantine.Release(ctx, rec.ID, service.VersionInput{Version: 1}))
	permit, _, err := e.Permit.Issue(ctx, transfer.ID, service.IssuePermitInput{DestCageID: destCage.ID, ExpiresAt: e.nowMs() + 24*3600_000})
	mustOK(e, err)
	if permit.Status != domain.PermitIssued {
		t.Fatalf("许可应已签发: %s", permit.Status)
	}
}

// TestPermitGateBlockedByOpenDisinfection 未关闭消毒记录阻断许可签发。
func TestPermitGateBlockedByOpenDisinfection(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	farm, _, cage, batch := e.setupStockedChain()
	_, plan := e.setupPlan(cage, batch)
	_, round := e.collectToRound(plan, "D-1")
	must[*domain.DeterminationResult](e.Determination.SubmitResult(ctx, round.ID, service.SubmitResultInput{Result: "negative", Lab: "A"}))

	// 源网箱消毒（未关闭）
	dis := must2[*domain.DisinfectionBatch](e.Disinfection.Create(ctx, service.CreateDisinfectionInput{
		TargetType: "cage", TargetID: cage.ID, BatchID: batch.ID, Agent: "聚维酮碘",
		Operator: "丁", ExpiresAt: e.nowMs() + 48*3600_000,
	}))

	destArea := must[*domain.SeaArea](e.SeaArea.Create(ctx, service.CreateSeaAreaInput{Code: "SA-09", Name: "九号海域"}))
	destCage := must[*domain.Cage](e.Cage.Deploy(ctx, service.DeployCageInput{FarmID: farm.ID, SeaAreaID: destArea.ID, Code: "CAGE-09", Capacity: 9000}))
	transfer := must[*domain.TransferRequest](e.Transfer.Create(ctx, service.CreateTransferInput{
		BatchID: batch.ID, SourceCageID: cage.ID, DestSeaAreaID: destArea.ID, Quantity: 5000,
		ScheduledAt: e.nowMs() + 72*3600_000, Deadline: e.nowMs() + 96*3600_000,
	}))
	must[*domain.TransferRequest](e.Transfer.Approve(ctx, transfer.ID, service.VersionInput{Version: 1}))
	_, _, err := e.Permit.Issue(ctx, transfer.ID, service.IssuePermitInput{DestCageID: destCage.ID, ExpiresAt: e.nowMs() + 24*3600_000})
	assertErrCode(t, err, "permit_gate_blocked")

	// 关闭消毒 → 放行
	must[*domain.DisinfectionBatch](e.Disinfection.Close(ctx, dis.ID, service.VersionInput{Version: 1}))
	_, _, err = e.Permit.Issue(ctx, transfer.ID, service.IssuePermitInput{DestCageID: destCage.ID, ExpiresAt: e.nowMs() + 24*3600_000})
	mustOK(e, err)
}

// TestQuarantineDeadlineJob 隔离期限作业：超期未解除标记 overdue。
func TestQuarantineDeadlineJob(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	_, _, cage, batch := e.setupStockedChain()
	_, plan := e.setupPlan(cage, batch)
	_, round := e.collectToRound(plan, "Q-1")
	positive := must[*domain.DeterminationResult](e.Determination.SubmitResult(ctx, round.ID, service.SubmitResultInput{Result: "positive", Pathogen: "弧菌", Lab: "A"}))
	zone := must[*domain.QuarantineZone](e.Quarantine.CreateZone(ctx, service.CreateZoneInput{SeaAreaID: cage.SeaAreaID, Name: "隔离二区", Capacity: 1000}))
	rec := must[*domain.QuarantineRecord](e.Quarantine.QuarantineBatch(ctx, batch.ID, service.QuarantineBatchInput{
		ZoneID: zone.ID, ResultID: positive.ID, Reason: "检出弧菌", Deadline: e.nowMs() + 3600_000,
	}))

	e.clk.Advance(2 * time.Hour)
	sched := e.newScheduler()
	_, err := sched.RunDue(ctx)
	mustOK(e, err)
	q := must[string](e.quarantineStatus(rec.ID))
	if q != domain.QuarantineOverdue {
		t.Fatalf("超期隔离应 overdue: %s", q)
	}
	// overdue 后不可再按 active 路径解除（状态机保护）
	_, err = e.Quarantine.Release(ctx, rec.ID, service.VersionInput{Version: 2})
	assertErrCode(t, err, "state_conflict")
}

// must2 辅助：取三元返回 (T, bool, error) 的第一值。
func must2[T any](v T, _ bool, err error) T {
	if err != nil {
		panic("操作失败: " + err.Error())
	}
	return v
}
