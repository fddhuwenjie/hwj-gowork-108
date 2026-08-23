package jobs

import "time"

// 退避参数：基数为调度周期，按 2^attempts 指数增长，封顶 5 分钟。
const maxBackoffMs = int64(5 * 60 * 1000)

// NextBackoff 计算第 attempts 次失败后的下次执行时刻（Unix 毫秒）。
func NextBackoff(attempts int, base time.Duration, nowMs int64) int64 {
	shift := attempts
	if shift > 10 {
		shift = 10
	}
	delay := base.Milliseconds() << shift
	if delay > maxBackoffMs {
		delay = maxBackoffMs
	}
	return nowMs + delay
}
