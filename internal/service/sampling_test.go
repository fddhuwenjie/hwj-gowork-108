package service_test

import (
	"context"
	"testing"
	"time"

	"hwj-gowork-108/internal/domain"
	"hwj-gowork-108/internal/service"
)

// TestSamplingWindow 采样只能发生在规定时间窗内。
func TestSamplingWindow(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	_, _, cage, batch := e.setupStockedChain()
	_, plan := e.setupPlan(cage, batch) // 窗口 [now-1h, now+1h]

	// 窗口内采样成功
	sample, replayed, err := e.Sampling.Collect(ctx, plan.ID, service.CollectInput{SampleNo: "W-1", Collector: "甲"})
	mustOK(e, err)
	if replayed || sample.Status != domain.SampleCollected {
		t.Fatalf("窗口内采样失败: %+v", sample)
	}

	// 重复采样同一计划 → 状态冲突（每计划仅一份样本）
	_, _, err = e.Sampling.Collect(ctx, plan.ID, service.CollectInput{SampleNo: "W-2", Collector: "甲"})
	assertErrCode(t, err, "state_conflict")

	// 窗口外采样 → 422 outside_sample_window
	plan2 := must[*domain.SamplingPlan](e.Sampling.CreatePlan(ctx, service.CreatePlanInput{
		CageID: cage.ID, BatchID: batch.ID, RuleVersionID: plan.RuleVersionID,
		WindowStart: e.nowMs() + 10*3600_000, WindowEnd: e.nowMs() + 12*3600_000, CreatedBy: "乙",
	}))
	_, _, err = e.Sampling.Collect(ctx, plan2.ID, service.CollectInput{SampleNo: "W-3", Collector: "甲"})
	assertErrCode(t, err, "outside_sample_window")
}

// TestSamplingTimeoutJob 采样超时作业：窗口结束仍未采样则计划过期，可重启恢复。
func TestSamplingTimeoutJob(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	_, _, cage, batch := e.setupStockedChain()
	_, plan := e.setupPlan(cage, batch)

	// 推进时钟越过窗口
	e.clk.Advance(2 * time.Hour)
	sched := e.newScheduler()
	n, err := sched.RunDue(ctx)
	mustOK(e, err)
	if n == 0 {
		t.Fatalf("应有到期作业")
	}
	plan = must[*domain.SamplingPlan](e.Sampling.GetPlan(ctx, plan.ID))
	if plan.Status != domain.PlanExpired {
		t.Fatalf("计划应过期: %s", plan.Status)
	}
	// 过期后采样拒绝
	_, _, err = e.Sampling.Collect(ctx, plan.ID, service.CollectInput{SampleNo: "W-9", Collector: "甲"})
	assertErrCode(t, err, "state_conflict")
}

// TestHandoverChain 样本交接必须连续。
func TestHandoverChain(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	_, _, cage, batch := e.setupStockedChain()
	_, plan := e.setupPlan(cage, batch)
	sample, _, err := e.Sampling.Collect(ctx, plan.ID, service.CollectInput{SampleNo: "H-1", Collector: "采样员甲"})
	mustOK(e, err)

	// 首棒交出方必须为采样人
	_, _, err = e.Sampling.AddHandover(ctx, sample.ID, service.HandoverInput{FromParty: "无关人员", ToParty: "乙"})
	assertErrCode(t, err, "handover_chain_broken")

	// 正常两棒
	_, _, err = e.Sampling.AddHandover(ctx, sample.ID, service.HandoverInput{FromParty: "采样员甲", ToParty: "运输员乙"})
	mustOK(e, err)
	_, _, err = e.Sampling.AddHandover(ctx, sample.ID, service.HandoverInput{FromParty: "运输员乙", ToParty: "实验室丙"})
	mustOK(e, err)

	// 断链：交出方不是上一棒接收方
	_, _, err = e.Sampling.AddHandover(ctx, sample.ID, service.HandoverInput{FromParty: "采样员甲", ToParty: "丁"})
	assertErrCode(t, err, "handover_chain_broken")

	chain := must[[]domain.SampleHandover](e.Sampling.ListHandovers(ctx, sample.ID))
	if len(chain) != 2 || chain[0].Seq != 1 || chain[1].Seq != 2 {
		t.Fatalf("交接链异常: %+v", chain)
	}
}

// TestLateResultArchived 迟到实验结果只能归档到原判定轮次。
func TestLateResultArchived(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	_, _, cage, batch := e.setupStockedChain()
	_, plan := e.setupPlan(cage, batch)
	_, round := e.collectToRound(plan, "L-1")

	first := must[*domain.DeterminationResult](e.Determination.SubmitResult(ctx, round.ID, service.SubmitResultInput{Result: domain.ResultNegative, Lab: "实验室A"}))
	if first.Archived {
		t.Fatalf("首结果不应归档")
	}
	// 迟到结果：归档，轮次状态不变
	late := must[*domain.DeterminationResult](e.Determination.SubmitResult(ctx, round.ID, service.SubmitResultInput{Result: domain.ResultPositive, Pathogen: "刺激隐核虫", Lab: "实验室B"}))
	if !late.Archived {
		t.Fatalf("迟到结果必须归档")
	}
	round2 := must[string](e.roundStatus(round.ID))
	if round2 != domain.RoundResulted {
		t.Fatalf("轮次状态不应被迟到结果改变: %s", round2)
	}
	// 归档阳性不计入开放阳性（不阻断许可）
	open := e.openPositives(batch.ID)
	if len(open) != 0 {
		t.Fatalf("归档阳性不应计为开放阳性: %d", len(open))
	}
}
