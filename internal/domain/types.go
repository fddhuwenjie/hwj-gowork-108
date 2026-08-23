// Package domain 定义领域实体、状态机与业务规则，不依赖任何基础设施。
// 时间统一使用 Unix 毫秒（int64），与接口契约及存储层保持一致。
package domain

import (
	"crypto/rand"
	"encoding/hex"
)

// NewID 生成 32 位十六进制随机 ID。
func NewID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}

// 风险等级（海域 / 风险区）。
const (
	RiskLow      = "low"
	RiskMedium   = "medium"
	RiskHigh     = "high"
	RiskCritical = "critical"
)

// riskRank 风险等级排序权重，数值越大风险越高。
var riskRank = map[string]int{
	RiskLow:      0,
	RiskMedium:   1,
	RiskHigh:     2,
	RiskCritical: 3,
}

// RiskRank 返回风险等级权重；未知等级返回 -1。
func RiskRank(level string) int {
	if r, ok := riskRank[level]; ok {
		return r
	}
	return -1
}

// ValidRiskLevel 校验风险等级合法性。
func ValidRiskLevel(level string) bool {
	_, ok := riskRank[level]
	return ok
}

// 水质指标。
const (
	MetricTemperature     = "temperature"      // 水温（℃）
	MetricDissolvedOxygen = "dissolved_oxygen" // 溶解氧（mg/L）
	MetricAmmonia         = "ammonia"          // 氨氮（mg/L）
	MetricNitrite         = "nitrite"          // 亚硝酸盐（mg/L）
	MetricPH              = "ph"               // 酸碱度
	MetricTurbidity       = "turbidity"        // 浊度（NTU）
)

// ValidMetric 校验水质指标。
func ValidMetric(m string) bool {
	switch m {
	case MetricTemperature, MetricDissolvedOxygen, MetricAmmonia, MetricNitrite, MetricPH, MetricTurbidity:
		return true
	}
	return false
}

// 消毒目标类型。
const (
	DisinfectionTargetCage      = "cage"
	DisinfectionTargetEquipment = "equipment"
	DisinfectionTargetZone      = "zone"
)

// ValidDisinfectionTarget 校验消毒目标类型。
func ValidDisinfectionTarget(t string) bool {
	switch t {
	case DisinfectionTargetCage, DisinfectionTargetEquipment, DisinfectionTargetZone:
		return true
	}
	return false
}
