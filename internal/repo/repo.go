// Package repo 定义仓储接口与工作单元（UnitOfWork）抽象，
// 服务层仅依赖本包，SQLite 实现位于 internal/sqlite。
package repo

import (
	"context"

	"hwj-gowork-108/internal/domain"
)

// Farms 养殖场仓储。
type Farms interface {
	Create(ctx context.Context, f *domain.Farm) error
	Get(ctx context.Context, id string) (*domain.Farm, error)
	List(ctx context.Context, p domain.Page) ([]domain.Farm, error)
	Update(ctx context.Context, f *domain.Farm) error // 乐观锁
}

// SeaAreas 海域仓储。
type SeaAreas interface {
	Create(ctx context.Context, a *domain.SeaArea) error
	Get(ctx context.Context, id string) (*domain.SeaArea, error)
	List(ctx context.Context, p domain.Page) ([]domain.SeaArea, error)
	ListAll(ctx context.Context) ([]domain.SeaArea, error)
	UpdateRisk(ctx context.Context, id, level string, version int, now int64) error // 乐观锁
}

// RiskZones 风险区仓储。
type RiskZones interface {
	Create(ctx context.Context, z *domain.RiskZone) error
	ListBySeaArea(ctx context.Context, seaAreaID string, p domain.Page) ([]domain.RiskZone, error)
	CountActiveBySeaArea(ctx context.Context, seaAreaID string) (int, error)
}

// Cages 网箱仓储。
type Cages interface {
	Create(ctx context.Context, c *domain.Cage) error
	Get(ctx context.Context, id string) (*domain.Cage, error)
	List(ctx context.Context, seaAreaID string, p domain.Page) ([]domain.Cage, error)
	Update(ctx context.Context, c *domain.Cage) error // 乐观锁（含数量与状态）
	CountStockedBySeaArea(ctx context.Context, seaAreaID string) (int, error)
}

// Stocks 在箱库存账本仓储。
type Stocks interface {
	Insert(ctx context.Context, s *domain.CageStock) error
	ActiveByBatch(ctx context.Context, batchID string) (*domain.CageStock, error)
	ActiveByCageAndBatch(ctx context.Context, cageID, batchID string) (*domain.CageStock, error)
	SumActiveByCage(ctx context.Context, cageID string) (int, error)
	ReduceActive(ctx context.Context, cageID, batchID string, quantity int, releasedAt int64) error
	ReleaseAll(ctx context.Context, cageID, batchID string, releasedAt int64) error
	CountBatchesBySeaArea(ctx context.Context, seaAreaID string) (int, error)
	// AuditCageMismatch 库存不守恒审计：网箱在箱数与账本不符的条目。
	AuditCageMismatch(ctx context.Context) ([]domain.InventoryViolation, error)
}

// Batches 鱼群批次仓储。
type Batches interface {
	Create(ctx context.Context, b *domain.FishBatch) error
	Get(ctx context.Context, id string) (*domain.FishBatch, error)
	List(ctx context.Context, farmID, status string, p domain.Page) ([]domain.FishBatch, error)
	UpdateStatus(ctx context.Context, id, from, to string, version int, now int64) error // 乐观锁+状态校验
	Close(ctx context.Context, id string, version int, reason string, now int64) error
}

// Feedings 投喂记录仓储（只增）。
type Feedings interface {
	Insert(ctx context.Context, r *domain.FeedingRecord) error
	ListByCage(ctx context.Context, cageID string, p domain.Page) ([]domain.FeedingRecord, error)
}

// Sensors 传感器仓储。
type Sensors interface {
	Create(ctx context.Context, s *domain.Sensor) error
	Get(ctx context.Context, id string) (*domain.Sensor, error)
	ListByCage(ctx context.Context, cageID string, p domain.Page) ([]domain.Sensor, error)
}

// Readings 水质读数仓储（只增）。
type Readings interface {
	Insert(ctx context.Context, r *domain.SensorReading) error
	ListByCage(ctx context.Context, cageID, metric string, p domain.Page) ([]domain.SensorReading, error)
	RecentByCage(ctx context.Context, cageID, metric string, limit int) ([]domain.SensorReading, error) // 按时间倒序
	ListCageIDsWithReadings(ctx context.Context, metric string) ([]string, error)
}

// Rules 判定规则版本仓储。
type Rules interface {
	Create(ctx context.Context, r *domain.RuleVersion) error
	Get(ctx context.Context, id string) (*domain.RuleVersion, error)
	ActiveByCode(ctx context.Context, code string) (*domain.RuleVersion, error)
	NextVersionNo(ctx context.Context, code string) (int, error)
	Activate(ctx context.Context, id string, now int64) error // 同事务退役同编码旧版本
	List(ctx context.Context, code string, p domain.Page) ([]domain.RuleVersion, error)
}

// SamplingPlans 采样计划仓储。
type SamplingPlans interface {
	Create(ctx context.Context, p *domain.SamplingPlan) error
	Get(ctx context.Context, id string) (*domain.SamplingPlan, error)
	List(ctx context.Context, cageID string, p domain.Page) ([]domain.SamplingPlan, error)
	MarkCollected(ctx context.Context, id string, version int) error
	MarkExpired(ctx context.Context, id string) (bool, error)
	ListScheduledPastWindow(ctx context.Context, now int64, limit int) ([]domain.SamplingPlan, error)
}

// Samples 样本仓储。
type Samples interface {
	Create(ctx context.Context, s *domain.Sample) error
	Get(ctx context.Context, id string) (*domain.Sample, error)
	ByPlan(ctx context.Context, planID string) (*domain.Sample, error)
	UpdateStatus(ctx context.Context, id, from, to string, version int) error
}

// SampleHandovers 样本交接仓储（只增）。
type SampleHandovers interface {
	Insert(ctx context.Context, h *domain.SampleHandover) error
	ListBySample(ctx context.Context, sampleID string) ([]domain.SampleHandover, error)
	MaxSeq(ctx context.Context, sampleID string) (int, error)
}

// DeterminationRounds 判定轮次仓储。
type DeterminationRounds interface {
	Create(ctx context.Context, r *domain.DeterminationRound) error
	Get(ctx context.Context, id string) (*domain.DeterminationRound, error)
	BySample(ctx context.Context, sampleID string) (*domain.DeterminationRound, error)
	MarkResulted(ctx context.Context, id string, now int64) error
}

// DeterminationResults 判定结果仓储。
type DeterminationResults interface {
	Insert(ctx context.Context, r *domain.DeterminationResult) error
	Get(ctx context.Context, id string) (*domain.DeterminationResult, error)
	ListByRound(ctx context.Context, roundID string) ([]domain.DeterminationResult, error)
	ListByBatch(ctx context.Context, batchID string) ([]domain.DeterminationResult, error)
	OpenPositiveByBatch(ctx context.Context, batchID string) ([]domain.DeterminationResult, error)
	// PositiveCountByBatch 重复阳性批次统计（含归档，按批次聚合）。
	PositiveCountByBatch(ctx context.Context, minCount int) ([]domain.BatchRepeatedPositive, error)
	Close(ctx context.Context, id, note string, now int64) error
}

// QuarantineZones 隔离区仓储。
type QuarantineZones interface {
	Create(ctx context.Context, z *domain.QuarantineZone) error
	Get(ctx context.Context, id string) (*domain.QuarantineZone, error)
}

// Quarantines 隔离记录仓储。
type Quarantines interface {
	Create(ctx context.Context, q *domain.QuarantineRecord) error
	Get(ctx context.Context, id string) (*domain.QuarantineRecord, error)
	ActiveByBatch(ctx context.Context, batchID string) (*domain.QuarantineRecord, error)
	Release(ctx context.Context, id string, version int, now int64) error
	MarkOverdue(ctx context.Context, id string) (bool, error)
	ListActivePastDeadline(ctx context.Context, now int64, limit int) ([]domain.QuarantineRecord, error)
	List(ctx context.Context, batchID string, p domain.Page) ([]domain.QuarantineRecord, error)
}

// Disinfections 消毒批次仓储。
type Disinfections interface {
	Create(ctx context.Context, d *domain.DisinfectionBatch) error
	Get(ctx context.Context, id string) (*domain.DisinfectionBatch, error)
	Close(ctx context.Context, id string, version int, now int64) error
	MarkExpired(ctx context.Context, id string) (bool, error)
	OpenByBatch(ctx context.Context, batchID string) ([]domain.DisinfectionBatch, error)
	OpenByCage(ctx context.Context, cageID string) ([]domain.DisinfectionBatch, error)
	ListActivePastExpiry(ctx context.Context, now int64, limit int) ([]domain.DisinfectionBatch, error)
	ListEquipmentExpiring(ctx context.Context, now, until int64) ([]domain.DisinfectionBatch, error)
	List(ctx context.Context, targetType, status string, p domain.Page) ([]domain.DisinfectionBatch, error)
}

// Transfers 转场申请仓储。
type Transfers interface {
	Create(ctx context.Context, t *domain.TransferRequest) error
	Get(ctx context.Context, id string) (*domain.TransferRequest, error)
	UpdateStatus(ctx context.Context, id, from, to string, version int, now int64) error // 乐观锁
	List(ctx context.Context, batchID, status string, p domain.Page) ([]domain.TransferRequest, error)
	ActiveByBatch(ctx context.Context, batchID string) (*domain.TransferRequest, error)
	ListApprovedNearSchedule(ctx context.Context, now, until int64) ([]domain.TransferRequest, error)
	// AuditHandoverMismatch 交接量与申请量不守恒审计。
	AuditHandoverMismatch(ctx context.Context) ([]domain.InventoryViolation, error)
}

// TransferHandovers 转场交接仓储（只增）。
type TransferHandovers interface {
	Insert(ctx context.Context, h *domain.TransferHandover) error
	ListByTransfer(ctx context.Context, transferID string) ([]domain.TransferHandover, error)
	SumQuantity(ctx context.Context, transferID string) (int, error)
	MaxSeq(ctx context.Context, transferID string) (int, error)
}

// Permits 放养许可仓储。
type Permits interface {
	Create(ctx context.Context, p *domain.StockingPermit) error
	Get(ctx context.Context, id string) (*domain.StockingPermit, error)
	ByTransfer(ctx context.Context, transferID string) (*domain.StockingPermit, error)
	UpdateStatus(ctx context.Context, id, from, to string, version int, now int64) error // 乐观锁
	List(ctx context.Context, batchID string, p domain.Page) ([]domain.StockingPermit, error)
	ListIssuedPastExpiry(ctx context.Context, now int64, limit int) ([]domain.StockingPermit, error)
	MarkExpired(ctx context.Context, id string) (bool, error)
}

// Audit 审计事件仓储（只增）。
type Audit interface {
	Insert(ctx context.Context, e *domain.AuditEvent) error
	List(ctx context.Context, entityType, entityID string, p domain.Page) ([]domain.AuditEvent, error)
}

// Idempotency 幂等键仓储。
type Idempotency interface {
	// Get 返回已保存的响应（statusCode<=0 表示不存在）。
	Get(ctx context.Context, scope, key string) (statusCode int, requestHash string, response []byte, found bool, err error)
	Save(ctx context.Context, scope, key, requestHash string, statusCode int, response []byte) error
}

// Jobs 后台作业仓储。
type Jobs interface {
	Enqueue(ctx context.Context, j *domain.Job) error
	Due(ctx context.Context, now int64, limit int) ([]domain.Job, error)
	MarkRunning(ctx context.Context, id string, attempts int, now int64) error
	MarkDone(ctx context.Context, id string, now int64) error
	MarkRetry(ctx context.Context, id, lastErr string, nextRunAt, now int64) error
	MarkFailed(ctx context.Context, id, lastErr string, now int64) error
	ResetRunning(ctx context.Context, now int64) (int, error)
	List(ctx context.Context, status string, p domain.Page) ([]domain.Job, error)
}

// Repos 全部仓储接口的聚合，由具体实现（sqlite）构造。
type Repos struct {
	Farms            Farms
	SeaAreas         SeaAreas
	RiskZones        RiskZones
	Cages            Cages
	Stocks           Stocks
	Batches          Batches
	Feedings         Feedings
	Sensors          Sensors
	Readings         Readings
	Rules            Rules
	SamplingPlans    SamplingPlans
	Samples          Samples
	SampleHandovers  SampleHandovers
	Rounds           DeterminationRounds
	Results          DeterminationResults
	QuarantineZones  QuarantineZones
	Quarantines      Quarantines
	Disinfections    Disinfections
	Transfers        Transfers
	TransferHandover TransferHandovers
	Permits          Permits
	Audit            Audit
	Idempotency      Idempotency
	Jobs             Jobs
}
