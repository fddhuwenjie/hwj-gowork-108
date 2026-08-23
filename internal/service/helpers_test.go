package service_test

import (
	"context"
	"io"
	"path/filepath"
	"testing"
	"time"

	"log/slog"

	"hwj-gowork-108/internal/audit"
	"hwj-gowork-108/internal/clock"
	"hwj-gowork-108/internal/domain"
	"hwj-gowork-108/internal/jobs"
	"hwj-gowork-108/internal/repo"
	"hwj-gowork-108/internal/service"
	"hwj-gowork-108/internal/sqlite"
)

// env 测试环境：真实临时 SQLite 文件 + 手动时钟 + 全部服务。
type env struct {
	t    *testing.T
	db   *sqlite.Store
	clk  *clock.ManualClock
	path string

	Farm          *service.FarmService
	SeaArea       *service.SeaAreaService
	Cage          *service.CageService
	Batch         *service.BatchService
	Feeding       *service.FeedingService
	Sensor        *service.SensorService
	Rule          *service.RuleService
	Sampling      *service.SamplingService
	Determination *service.DeterminationService
	Quarantine    *service.QuarantineService
	Disinfection  *service.DisinfectionService
	Transfer      *service.TransferService
	Permit        *service.PermitService
	Query         *service.QueryService
	Audit         *service.AuditService
}

var baseTime = time.Date(2026, 1, 1, 8, 0, 0, 0, time.UTC)

// newEnv 使用 t.TempDir() 下的真实 SQLite 文件初始化环境。
func newEnv(t *testing.T) *env {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.db")
	db, err := sqlite.Open(path)
	if err != nil {
		t.Fatalf("打开测试数据库失败: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	if err := sqlite.Migrate(context.Background(), db); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	store := sqlite.NewStore(db)
	clk := clock.NewManual(baseTime)
	base := service.Base{UoW: store, Clock: clk, Audit: audit.NewRecorder(clk)}
	return &env{
		t: t, db: store, clk: clk, path: path,
		Farm:          &service.FarmService{Base: base},
		SeaArea:       &service.SeaAreaService{Base: base},
		Cage:          &service.CageService{Base: base},
		Batch:         &service.BatchService{Base: base},
		Feeding:       &service.FeedingService{Base: base},
		Sensor:        &service.SensorService{Base: base},
		Rule:          &service.RuleService{Base: base},
		Sampling:      &service.SamplingService{Base: base},
		Determination: &service.DeterminationService{Base: base},
		Quarantine:    &service.QuarantineService{Base: base},
		Disinfection:  &service.DisinfectionService{Base: base},
		Transfer:      &service.TransferService{Base: base, ImminentLeadHours: 48},
		Permit:        &service.PermitService{Base: base},
		Query:         &service.QueryService{Base: base},
		Audit:         &service.AuditService{Base: base},
	}
}

// newScheduler 构造作业调度器（含全部处理器）。
func (e *env) newScheduler() *jobs.Scheduler {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	deps := jobs.HandlerDeps{Clock: e.clk, Audit: audit.NewRecorder(e.clk)}
	return jobs.NewScheduler(e.db, e.clk, log, time.Second, map[string]jobs.Handler{
		domain.JobTypeSamplingTimeout:    jobs.HandleSamplingTimeout(deps),
		domain.JobTypeQuarantineDeadline: jobs.HandleQuarantineDeadline(deps),
		domain.JobTypeTransferImminent:   jobs.HandleTransferImminent(deps),
		domain.JobTypePermitExpiry:       jobs.HandlePermitExpiry(deps),
	})
}

// nowMs 当前手动时钟毫秒。
func (e *env) nowMs() int64 { return e.clk.Now().UnixMilli() }

// must 泛型断言辅助：err 非 nil 时 panic（测试立即失败）。
func must[T any](v T, err error) T {
	if err != nil {
		panic("操作失败: " + err.Error())
	}
	return v
}

// mustOK 断言无错误。
func mustOK(e *env, err error) {
	e.t.Helper()
	if err != nil {
		e.t.Fatalf("操作失败: %v", err)
	}
}

// setupStockedChain 准备「建档→投放→登记→入场」后的基础实体。
func (e *env) setupStockedChain() (farm *domain.Farm, area *domain.SeaArea, cage *domain.Cage, batch *domain.FishBatch) {
	ctx := context.Background()
	farm = must[*domain.Farm](e.Farm.Create(ctx, service.CreateFarmInput{Name: "蓝海养殖场", Owner: "张三"}))
	area = must[*domain.SeaArea](e.SeaArea.Create(ctx, service.CreateSeaAreaInput{Code: "SA-01", Name: "一号海域", RiskLevel: domain.RiskLow}))
	cage = must[*domain.Cage](e.Cage.Deploy(ctx, service.DeployCageInput{FarmID: farm.ID, SeaAreaID: area.ID, Code: "CAGE-01", Capacity: 10000}))
	batch = must[*domain.FishBatch](e.Batch.Register(ctx, service.RegisterBatchInput{FarmID: farm.ID, Species: "大黄鱼", Source: "福建育苗场", InitialQuantity: 5000}))
	cage = must[*domain.Cage](e.Batch.Stock(ctx, batch.ID, service.StockBatchInput{CageID: cage.ID, Quantity: 5000}))
	return farm, area, cage, batch
}

// setupPlan 创建并激活规则、制定采样计划（窗口为 [now-1h, now+1h]）。
func (e *env) setupPlan(cage *domain.Cage, batch *domain.FishBatch) (*domain.RuleVersion, *domain.SamplingPlan) {
	ctx := context.Background()
	rv := must[*domain.RuleVersion](e.Rule.Create(ctx, service.CreateRuleInput{
		Code: "WATER-STD", MinDissolvedOxygen: 5.0, MaxAmmonia: 0.5, MaxNitrite: 0.1,
		MinPH: 6.5, MaxPH: 8.5, MaxTurbidity: 50, Pathogens: []string{"刺激隐核虫"},
	}))
	rv = must[*domain.RuleVersion](e.Rule.Activate(ctx, rv.ID))
	now := e.nowMs()
	plan := must[*domain.SamplingPlan](e.Sampling.CreatePlan(ctx, service.CreatePlanInput{
		CageID: cage.ID, BatchID: batch.ID, RuleVersionID: rv.ID,
		WindowStart: now - 3600_000, WindowEnd: now + 3600_000, CreatedBy: "李工",
	}))
	return rv, plan
}

// collectToRound 采样→交接→签收，返回判定轮次。
func (e *env) collectToRound(plan *domain.SamplingPlan, sampleNo string) (*domain.Sample, *domain.DeterminationRound) {
	ctx := context.Background()
	sample, _, err := e.Sampling.Collect(ctx, plan.ID, service.CollectInput{SampleNo: sampleNo, Collector: "采样员甲"})
	mustOK(e, err)
	_, _, err = e.Sampling.AddHandover(ctx, sample.ID, service.HandoverInput{FromParty: "采样员甲", ToParty: "运输员乙"})
	mustOK(e, err)
	round := must[*domain.DeterminationRound](e.Sampling.Receive(ctx, sample.ID))
	return sample, round
}

// roundStatus 查询判定轮次状态（测试辅助）。
func (e *env) roundStatus(roundID string) (string, error) {
	ctx := context.Background()
	var status string
	err := e.db.Read(ctx, func(ctx context.Context, r *repo.Repos) error {
		rd, err := r.Rounds.Get(ctx, roundID)
		if err != nil {
			return err
		}
		status = rd.Status
		return nil
	})
	return status, err
}

// openPositives 查询批次未关闭阳性结果（测试辅助）。
func (e *env) openPositives(batchID string) []domain.DeterminationResult {
	ctx := context.Background()
	var out []domain.DeterminationResult
	mustOK(e, e.db.Read(ctx, func(ctx context.Context, r *repo.Repos) error {
		var err error
		out, err = r.Results.OpenPositiveByBatch(ctx, batchID)
		return err
	}))
	return out
}

// activeStock 查询批次在箱账本（测试辅助）。
func (e *env) activeStock(batchID string) (*domain.CageStock, error) {
	ctx := context.Background()
	var out *domain.CageStock
	err := e.db.Read(ctx, func(ctx context.Context, r *repo.Repos) error {
		var err error
		out, err = r.Stocks.ActiveByBatch(ctx, batchID)
		return err
	})
	return out, err
}

// ruleStatus 查询规则版本状态（测试辅助）。
func (e *env) ruleStatus(id string) (string, error) {
	ctx := context.Background()
	var status string
	err := e.db.Read(ctx, func(ctx context.Context, r *repo.Repos) error {
		rv, err := r.Rules.Get(ctx, id)
		if err != nil {
			return err
		}
		status = rv.Status
		return nil
	})
	return status, err
}

// listJobs 分页查询作业（测试辅助）。
func (e *env) listJobs(status string) []domain.Job {
	ctx := context.Background()
	var out []domain.Job
	mustOK(e, e.db.Read(ctx, func(ctx context.Context, r *repo.Repos) error {
		var err error
		out, err = r.Jobs.List(ctx, status, domain.Page{Limit: 100})
		return err
	}))
	return out
}

// quarantineStatus 查询隔离记录状态（测试辅助）。
func (e *env) quarantineStatus(id string) (string, error) {
	ctx := context.Background()
	var status string
	err := e.db.Read(ctx, func(ctx context.Context, r *repo.Repos) error {
		q, err := r.Quarantines.Get(ctx, id)
		if err != nil {
			return err
		}
		status = q.Status
		return nil
	})
	return status, err
}

// getJob 查询作业（测试辅助）。
func (e *env) getJob(id string) domain.Job {
	ctx := context.Background()
	var out domain.Job
	mustOK(e, e.db.Read(ctx, func(ctx context.Context, r *repo.Repos) error {
		jobs, err := r.Jobs.List(ctx, "", domain.Page{Limit: 100})
		if err != nil {
			return err
		}
		for _, j := range jobs {
			if j.ID == id {
				out = j
			}
		}
		return nil
	}))
	return out
}

// forceJobRunning 将作业强制置为 running（模拟崩溃残留，测试辅助）。
func (e *env) forceJobRunning(id string) {
	ctx := context.Background()
	mustOK(e, e.db.Within(ctx, func(ctx context.Context, r *repo.Repos) error {
		return r.Jobs.MarkRunning(ctx, id, 0, e.nowMs())
	}))
}
