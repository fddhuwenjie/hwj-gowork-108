package service_test

import (
	"context"
	"testing"

	"hwj-gowork-108/internal/domain"
	"hwj-gowork-108/internal/service"
)

// TestSeaAreaRiskRanking 海域风险排序：等级降序、统计正确。
func TestSeaAreaRiskRanking(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	_, area1, _, _ := e.setupStockedChain() // SA-01 low，1 网箱 1 批次
	area2 := must[*domain.SeaArea](e.SeaArea.Create(ctx, service.CreateSeaAreaInput{Code: "SA-20", Name: "高危海域", RiskLevel: domain.RiskCritical}))
	must[*domain.RiskZone](e.SeaArea.CreateRiskZone(ctx, area2.ID, service.CreateRiskZoneInput{Name: "赤潮区", RiskLevel: domain.RiskHigh, Reason: "赤潮"}))
	must[*domain.RiskZone](e.SeaArea.CreateRiskZone(ctx, area2.ID, service.CreateRiskZoneInput{Name: "病害区", RiskLevel: domain.RiskCritical, Reason: "疫情"}))

	ranking := must[[]domain.SeaAreaRiskRank](e.Query.SeaAreaRiskRanking(ctx))
	if len(ranking) != 2 {
		t.Fatalf("应有 2 个海域: %d", len(ranking))
	}
	if ranking[0].SeaAreaID != area2.ID || ranking[0].RiskRank != 3 || ranking[0].ActiveZones != 2 {
		t.Fatalf("排序首位应为高危海域: %+v", ranking[0])
	}
	if ranking[1].SeaAreaID != area1.ID || ranking[1].StockedCages != 1 || ranking[1].StockedBatches != 1 {
		t.Fatalf("低风险海域统计错误: %+v", ranking[1])
	}
}

// TestCagesWaterDeterioration 连续水质恶化网箱识别。
func TestCagesWaterDeterioration(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	_, _, cage, _ := e.setupStockedChain()
	sensor := must[*domain.Sensor](e.Sensor.RegisterSensor(ctx, cage.ID, service.RegisterSensorInput{Code: "DO-02", Metric: domain.MetricDissolvedOxygen}))

	// 溶解氧连续下降 3 次（恶化 streak=3）
	base := e.nowMs()
	for i, v := range []float64{7.0, 6.5, 6.0, 5.5} {
		must[*domain.SensorReading](e.Sensor.RecordReading(ctx, sensor.ID, service.RecordReadingInput{Value: v, MeasuredAt: base + int64(i+1)*60_000}))
	}
	out := must[[]domain.CageWaterDeterioration](e.Query.CagesWaterDeterioration(ctx, domain.MetricDissolvedOxygen, 6))
	if len(out) != 1 || out[0].CageID != cage.ID || out[0].Streak != 3 || out[0].LastValue != 5.5 {
		t.Fatalf("应识别连续恶化网箱: %+v", out)
	}

	// 最新读数回升 → 不再恶化
	must[*domain.SensorReading](e.Sensor.RecordReading(ctx, sensor.ID, service.RecordReadingInput{Value: 6.2, MeasuredAt: base + 5*60_000}))
	out = must[[]domain.CageWaterDeterioration](e.Query.CagesWaterDeterioration(ctx, domain.MetricDissolvedOxygen, 6))
	if len(out) != 0 {
		t.Fatalf("回升后不应判定恶化: %+v", out)
	}
}

// TestBatchesRepeatedPositive 重复阳性批次统计。
func TestBatchesRepeatedPositive(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	_, _, cage, batch := e.setupStockedChain()

	// 两轮采样均阳性（第二轮关闭第一轮后再来）
	_, plan1 := e.setupPlan(cage, batch)
	_, round1 := e.collectToRound(plan1, "RP-1")
	must[*domain.DeterminationResult](e.Determination.SubmitResult(ctx, round1.ID, service.SubmitResultInput{Result: "positive", Pathogen: "弧菌", Lab: "A"}))
	_, plan2 := e.setupPlan2(cage, batch)
	_, round2 := e.collectToRound(plan2, "RP-2")
	must[*domain.DeterminationResult](e.Determination.SubmitResult(ctx, round2.ID, service.SubmitResultInput{Result: "positive", Pathogen: "弧菌", Lab: "A"}))

	out := must[[]domain.BatchRepeatedPositive](e.Query.BatchesRepeatedPositive(ctx, 2))
	if len(out) != 1 || out[0].BatchID != batch.ID || out[0].PositiveCount != 2 || out[0].OpenCount != 2 {
		t.Fatalf("重复阳性统计错误: %+v", out)
	}
}

// TestEquipmentDisinfectionExpiring 消毒即将到期设备查询。
func TestEquipmentDisinfectionExpiring(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()

	// 24h 内到期（命中）
	must2[*domain.DisinfectionBatch](e.Disinfection.Create(ctx, service.CreateDisinfectionInput{
		TargetType: "equipment", TargetID: "PUMP-01", Agent: "二氧化氯", ExpiresAt: e.nowMs() + 24*3600_000,
	}))
	// 10 天后到期（不命中）
	must2[*domain.DisinfectionBatch](e.Disinfection.Create(ctx, service.CreateDisinfectionInput{
		TargetType: "equipment", TargetID: "PUMP-02", Agent: "二氧化氯", ExpiresAt: e.nowMs() + 10*24*3600_000,
	}))
	// 网箱消毒（目标类型不符，不命中）
	_, _, cage, _ := e.setupStockedChain()
	must2[*domain.DisinfectionBatch](e.Disinfection.Create(ctx, service.CreateDisinfectionInput{
		TargetType: "cage", TargetID: cage.ID, Agent: "聚维酮碘", ExpiresAt: e.nowMs() + 3600_000,
	}))

	out := must[[]domain.EquipmentDisinfectionExpiring](e.Query.EquipmentDisinfectionExpiring(ctx, 72))
	if len(out) != 1 || out[0].EquipmentID != "PUMP-01" {
		t.Fatalf("临期设备查询错误: %+v", out)
	}
}

// setupPlan2 第二张采样计划（窗口同样覆盖当前时刻）。
func (e *env) setupPlan2(cage *domain.Cage, batch *domain.FishBatch) (*domain.RuleVersion, *domain.SamplingPlan) {
	ctx := context.Background()
	rv := must[*domain.RuleVersion](e.Rule.Create(ctx, service.CreateRuleInput{Code: "WATER-STD"}))
	rv = must[*domain.RuleVersion](e.Rule.Activate(ctx, rv.ID))
	now := e.nowMs()
	plan := must[*domain.SamplingPlan](e.Sampling.CreatePlan(ctx, service.CreatePlanInput{
		CageID: cage.ID, BatchID: batch.ID, RuleVersionID: rv.ID,
		WindowStart: now - 3600_000, WindowEnd: now + 3600_000, CreatedBy: "乙",
	}))
	return rv, plan
}
