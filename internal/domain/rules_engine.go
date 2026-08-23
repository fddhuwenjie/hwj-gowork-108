package domain

import "fmt"

// WaterViolation 水质违规描述。
type WaterViolation struct {
	Metric string  `json:"metric"`
	Value  float64 `json:"value"`
	Limit  string  `json:"limit"`
}

// EvaluateReading 依据规则版本评估单条水质读数；
// 返回违规列表（空表示正常）。该函数同时服务于
// 「连续水质恶化网箱」判定与实验判定辅助。
func EvaluateReading(rule *RuleVersion, metric string, value float64) *WaterViolation {
	switch metric {
	case MetricDissolvedOxygen:
		if rule.MinDissolvedOxygen > 0 && value < rule.MinDissolvedOxygen {
			return &WaterViolation{Metric: metric, Value: value, Limit: fmt.Sprintf(">=%.2f", rule.MinDissolvedOxygen)}
		}
	case MetricAmmonia:
		if rule.MaxAmmonia > 0 && value > rule.MaxAmmonia {
			return &WaterViolation{Metric: metric, Value: value, Limit: fmt.Sprintf("<=%.2f", rule.MaxAmmonia)}
		}
	case MetricNitrite:
		if rule.MaxNitrite > 0 && value > rule.MaxNitrite {
			return &WaterViolation{Metric: metric, Value: value, Limit: fmt.Sprintf("<=%.2f", rule.MaxNitrite)}
		}
	case MetricPH:
		if rule.MinPH > 0 && value < rule.MinPH {
			return &WaterViolation{Metric: metric, Value: value, Limit: fmt.Sprintf(">=%.2f", rule.MinPH)}
		}
		if rule.MaxPH > 0 && value > rule.MaxPH {
			return &WaterViolation{Metric: metric, Value: value, Limit: fmt.Sprintf("<=%.2f", rule.MaxPH)}
		}
	case MetricTurbidity:
		if rule.MaxTurbidity > 0 && value > rule.MaxTurbidity {
			return &WaterViolation{Metric: metric, Value: value, Limit: fmt.Sprintf("<=%.2f", rule.MaxTurbidity)}
		}
	}
	return nil
}

// Worsening 判断同一指标的相邻两次读数是否构成「恶化」：
// 溶解氧下降为恶化，其余指标上升为恶化（pH 取偏离中性 7 的方向）。
func Worsening(metric string, prev, next float64) bool {
	switch metric {
	case MetricDissolvedOxygen:
		return next < prev
	case MetricPH:
		return abs(next-7.0) > abs(prev-7.0)
	default:
		return next > prev
	}
}

func abs(f float64) float64 {
	if f < 0 {
		return -f
	}
	return f
}
