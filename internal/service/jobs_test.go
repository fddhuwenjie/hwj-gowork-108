package service_test

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"log/slog"

	"hwj-gowork-108/internal/audit"
	"hwj-gowork-108/internal/domain"
	"hwj-gowork-108/internal/jobs"
	"hwj-gowork-108/internal/repo"
	"hwj-gowork-108/internal/service"
	"hwj-gowork-108/internal/sqlite"
)

// TestPermitExpiryJob 许可到期作业：过期未使用许可标记 expired，使用被拒绝。
func TestPermitExpiryJob(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	farm, _, cage, batch := e.setupStockedChain()
	_, plan := e.setupPlan(cage, batch)
	_, round := e.collectToRound(plan, "E-1")
	must[*domain.DeterminationResult](e.Determination.SubmitResult(ctx, round.ID, service.SubmitResultInput{Result: "negative", Lab: "A"}))

	destArea := must[*domain.SeaArea](e.SeaArea.Create(ctx, service.CreateSeaAreaInput{Code: "SA-10", Name: "十号海域"}))
	destCage := must[*domain.Cage](e.Cage.Deploy(ctx, service.DeployCageInput{FarmID: farm.ID, SeaAreaID: destArea.ID, Code: "CAGE-10", Capacity: 9000}))
	transfer := must[*domain.TransferRequest](e.Transfer.Create(ctx, service.CreateTransferInput{
		BatchID: batch.ID, SourceCageID: cage.ID, DestSeaAreaID: destArea.ID, Quantity: 5000,
		ScheduledAt: e.nowMs() + 72*3600_000, Deadline: e.nowMs() + 96*3600_000,
	}))
	must[*domain.TransferRequest](e.Transfer.Approve(ctx, transfer.ID, service.VersionInput{Version: 1}))
	must[*domain.TransferHandover](e.Transfer.AddHandover(ctx, transfer.ID, service.TransferHandoverInput{FromParty: "场方", ToParty: "船", Quantity: 5000}))
	permit, _, err := e.Permit.Issue(ctx, transfer.ID, service.IssuePermitInput{DestCageID: destCage.ID, ExpiresAt: e.nowMs() + 3600_000})
	mustOK(e, err)

	// 时钟越过许可有效期
	e.clk.Advance(2 * time.Hour)
	sched := e.newScheduler()
	_, err = sched.RunDue(ctx)
	mustOK(e, err)

	p := must[*domain.StockingPermit](e.Permit.Get(ctx, permit.ID))
	if p.Status != domain.PermitExpired {
		t.Fatalf("许可应过期: %s", p.Status)
	}
	// 过期许可使用被拒绝
	_, err = e.Permit.Use(ctx, permit.ID)
	assertErrCode(t, err, "state_conflict")
}

// TestTransferImminentJob 转场临期作业：临近计划时间仍未取得许可落审计事件。
func TestTransferImminentJob(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	_, _, cage, batch := e.setupStockedChain()
	e.setupPlan(cage, batch)

	destArea := must[*domain.SeaArea](e.SeaArea.Create(ctx, service.CreateSeaAreaInput{Code: "SA-11", Name: "十一号海域"}))
	// 计划时间 24h 后（小于 48h 临期提前量 → 作业立即到期）
	transfer := must[*domain.TransferRequest](e.Transfer.Create(ctx, service.CreateTransferInput{
		BatchID: batch.ID, SourceCageID: cage.ID, DestSeaAreaID: destArea.ID, Quantity: 1000,
		ScheduledAt: e.nowMs() + 24*3600_000, Deadline: e.nowMs() + 48*3600_000,
	}))
	must[*domain.TransferRequest](e.Transfer.Approve(ctx, transfer.ID, service.VersionInput{Version: 1}))

	sched := e.newScheduler()
	_, err := sched.RunDue(ctx)
	mustOK(e, err)

	events := must[domain.Paged[domain.AuditEvent]](e.Audit.List(ctx, "transfer", transfer.ID, domain.Page{Limit: 100}))
	found := false
	for _, ev := range events.Items {
		if ev.Action == "transfer_imminent_no_permit" {
			found = true
		}
	}
	if !found {
		t.Fatalf("应产生转场临期未许可审计事件")
	}

	// 报表：临近转场未取得许可
	items := must[[]domain.TransferWithoutPermit](e.Query.TransfersWithoutPermit(ctx, 48))
	if len(items) != 1 || items[0].TransferID != transfer.ID {
		t.Fatalf("报表应包含该申请: %+v", items)
	}
}

// TestJobRetry 失败作业按退避重试，重试耗尽转 failed。
func TestJobRetry(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()

	// 注册一个始终失败的处理器
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	failHandler := func(ctx context.Context, r *repo.Repos, payload string) error {
		return errors.New("模拟处理失败")
	}
	sched := jobs.NewScheduler(e.db, e.clk, log, time.Second, map[string]jobs.Handler{
		"always_fail": failHandler,
	})

	// 直接入队一个失败作业
	mustOK(e, e.db.Within(ctx, func(ctx context.Context, r *repo.Repos) error {
		return r.Jobs.Enqueue(ctx, &domain.Job{
			ID: domain.NewID(), Type: "always_fail", Payload: "{}", Status: domain.JobPending,
			MaxAttempts: 3, RunAt: e.nowMs() - 1, CreatedAt: e.nowMs(), UpdatedAt: e.nowMs(),
		})
	}))
	jobsPending := e.listJobs("pending")
	if len(jobsPending) != 1 {
		t.Fatalf("应有一个待执行作业")
	}
	jobID := jobsPending[0].ID

	// 第 1 次执行：失败 → 回到 pending 且 run_at 退避
	sched.RunDue(ctx)
	j := e.getJob(jobID)
	if j.Status != domain.JobPending || j.Attempts != 1 || j.LastError == "" {
		t.Fatalf("首次失败应进入重试: %+v", j)
	}
	if j.RunAt <= e.nowMs() {
		t.Fatalf("重试应退避到未来: %d", j.RunAt)
	}

	// 推进时钟越过退避，再失败两次 → failed 终态
	e.clk.Advance(10 * time.Second)
	sched.RunDue(ctx)
	e.clk.Advance(10 * time.Second)
	sched.RunDue(ctx)
	j = e.getJob(jobID)
	if j.Status != domain.JobFailed || j.Attempts != 3 {
		t.Fatalf("重试耗尽应 failed: %+v", j)
	}
}

// TestJobRestartRecovery 重启恢复：崩溃残留的 running 作业被重置并继续执行。
func TestJobRestartRecovery(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	_, _, cage, batch := e.setupStockedChain()
	_, plan := e.setupPlan(cage, batch)

	// 窗口结束，作业到期；模拟崩溃：强制置 running
	e.clk.Advance(2 * time.Hour)
	pending := e.listJobs("pending")
	if len(pending) == 0 {
		t.Fatalf("应有到期的采样超时作业")
	}
	var target string
	for _, j := range pending {
		if j.Type == domain.JobTypeSamplingTimeout {
			target = j.ID
		}
	}
	e.forceJobRunning(target)

	// 「重启」：新调度器恢复 running → pending 并执行
	sched := e.newScheduler()
	mustOK(e, sched.RecoverRunning(ctx))
	_, err := sched.RunDue(ctx)
	mustOK(e, err)

	plan = must[*domain.SamplingPlan](e.Sampling.GetPlan(ctx, plan.ID))
	if plan.Status != domain.PlanExpired {
		t.Fatalf("恢复后计划应过期: %s", plan.Status)
	}
	j := e.getJob(target)
	if j.Status != domain.JobDone {
		t.Fatalf("恢复后作业应完成: %+v", j)
	}
}

// TestRestartKeepsData 数据库文件重开后数据完整（真实文件持久化）。
func TestRestartKeepsData(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	_, _, cage, batch := e.setupStockedChain()
	_ = cage

	// 关闭并重新打开同一 DB 文件
	mustOK(e, e.db.DB().Close())
	raw, err := sqlite.Open(e.path)
	mustOK(e, err)
	defer raw.Close()

	store2 := sqlite.NewStore(raw)
	base := service.Base{UoW: store2, Clock: e.clk, Audit: audit.NewRecorder(e.clk)}
	bs := &service.BatchService{Base: base}
	b, err := bs.Get(ctx, batch.ID)
	mustOK(e, err)
	if b.Status != domain.BatchStocked || b.Species != "大黄鱼" {
		t.Fatalf("重启后批次数据丢失: %+v", b)
	}
}
