package httpx

import (
	"net/http"

	"hwj-gowork-108/internal/service"
)

// Handlers 聚合全部业务服务，供路由注册。
type Handlers struct {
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

// Router 注册全部业务路由。
func (h *Handlers) Router() http.Handler {
	mux := NewRouter()

	// 养殖场
	mux.Handle("POST", "/api/v1/farms", h.createFarm)
	mux.Handle("GET", "/api/v1/farms", h.listFarms)
	mux.Handle("GET", "/api/v1/farms/{id}", h.getFarm)

	// 海域与风险区
	mux.Handle("POST", "/api/v1/sea-areas", h.createSeaArea)
	mux.Handle("GET", "/api/v1/sea-areas", h.listSeaAreas)
	mux.Handle("GET", "/api/v1/sea-areas/{id}", h.getSeaArea)
	mux.Handle("POST", "/api/v1/sea-areas/{id}/risk", h.updateSeaAreaRisk)
	mux.Handle("POST", "/api/v1/sea-areas/{id}/risk-zones", h.createRiskZone)
	mux.Handle("GET", "/api/v1/sea-areas/{id}/risk-zones", h.listRiskZones)

	// 网箱
	mux.Handle("POST", "/api/v1/cages", h.deployCage)
	mux.Handle("GET", "/api/v1/cages", h.listCages)
	mux.Handle("GET", "/api/v1/cages/{id}", h.getCage)
	mux.Handle("POST", "/api/v1/cages/{id}/clear", h.clearCage)
	mux.Handle("POST", "/api/v1/cages/{id}/close", h.closeCage)

	// 鱼群批次
	mux.Handle("POST", "/api/v1/batches", h.registerBatch)
	mux.Handle("GET", "/api/v1/batches", h.listBatches)
	mux.Handle("GET", "/api/v1/batches/{id}", h.getBatch)
	mux.Handle("POST", "/api/v1/batches/{id}/stock", h.stockBatch)
	mux.Handle("POST", "/api/v1/batches/{id}/close", h.closeBatch)
	mux.Handle("POST", "/api/v1/batches/{id}/quarantine", h.quarantineBatch)
	mux.Handle("GET", "/api/v1/batches/{id}/results", h.listBatchResults)

	// 投喂与环境采集
	mux.Handle("POST", "/api/v1/cages/{id}/feedings", h.recordFeeding)
	mux.Handle("GET", "/api/v1/cages/{id}/feedings", h.listFeedings)
	mux.Handle("POST", "/api/v1/cages/{id}/sensors", h.registerSensor)
	mux.Handle("GET", "/api/v1/cages/{id}/sensors", h.listSensors)
	mux.Handle("POST", "/api/v1/sensors/{id}/readings", h.recordReading)
	mux.Handle("GET", "/api/v1/cages/{id}/readings", h.listReadings)

	// 判定规则版本
	mux.Handle("POST", "/api/v1/rule-versions", h.createRule)
	mux.Handle("POST", "/api/v1/rule-versions/{id}/activate", h.activateRule)
	mux.Handle("GET", "/api/v1/rule-versions", h.listRules)

	// 采样与判定
	mux.Handle("POST", "/api/v1/sampling-plans", h.createPlan)
	mux.Handle("GET", "/api/v1/sampling-plans", h.listPlans)
	mux.Handle("POST", "/api/v1/sampling-plans/{id}/collect", h.collectSample)
	mux.Handle("POST", "/api/v1/samples/{id}/handovers", h.addSampleHandover)
	mux.Handle("GET", "/api/v1/samples/{id}/handovers", h.listSampleHandovers)
	mux.Handle("POST", "/api/v1/samples/{id}/receive", h.receiveSample)
	mux.Handle("POST", "/api/v1/rounds/{id}/results", h.submitResult)
	mux.Handle("POST", "/api/v1/results/{id}/close", h.closeResult)

	// 隔离与消毒
	mux.Handle("POST", "/api/v1/quarantine-zones", h.createZone)
	mux.Handle("POST", "/api/v1/quarantines/{id}/release", h.releaseQuarantine)
	mux.Handle("GET", "/api/v1/quarantines", h.listQuarantines)
	mux.Handle("POST", "/api/v1/disinfections", h.createDisinfection)
	mux.Handle("POST", "/api/v1/disinfections/{id}/close", h.closeDisinfection)
	mux.Handle("GET", "/api/v1/disinfections", h.listDisinfections)

	// 转场与放养许可
	mux.Handle("POST", "/api/v1/transfers", h.createTransfer)
	mux.Handle("POST", "/api/v1/transfers/{id}/approve", h.approveTransfer)
	mux.Handle("POST", "/api/v1/transfers/{id}/reject", h.rejectTransfer)
	mux.Handle("POST", "/api/v1/transfers/{id}/cancel", h.cancelTransfer)
	mux.Handle("POST", "/api/v1/transfers/{id}/handovers", h.addTransferHandover)
	mux.Handle("GET", "/api/v1/transfers/{id}/handovers", h.listTransferHandovers)
	mux.Handle("GET", "/api/v1/transfers", h.listTransfers)
	mux.Handle("GET", "/api/v1/transfers/{id}", h.getTransfer)
	mux.Handle("POST", "/api/v1/transfers/{id}/permits", h.issuePermit)
	mux.Handle("POST", "/api/v1/permits/{id}/use", h.usePermit)
	mux.Handle("GET", "/api/v1/permits", h.listPermits)

	// 审计与报表查询
	mux.Handle("GET", "/api/v1/audit-events", h.listAuditEvents)
	mux.Handle("GET", "/api/v1/queries/transfers-without-permit", h.qTransfersWithoutPermit)
	mux.Handle("GET", "/api/v1/queries/sea-area-risk-ranking", h.qSeaAreaRiskRanking)
	mux.Handle("GET", "/api/v1/queries/cages-water-deterioration", h.qCagesWaterDeterioration)
	mux.Handle("GET", "/api/v1/queries/batches-repeated-positive", h.qBatchesRepeatedPositive)
	mux.Handle("GET", "/api/v1/queries/equipment-disinfection-expiring", h.qEquipmentDisinfectionExpiring)
	mux.Handle("GET", "/api/v1/queries/inventory-audit", h.qInventoryAudit)

	return mux
}
