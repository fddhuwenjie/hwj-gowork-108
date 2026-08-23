// Package clock 提供可注入时钟，生产环境使用系统时间，
// 测试环境使用手动时钟以确定性驱动时间窗与作业调度。
package clock

import (
	"sync"
	"time"
)

// Clock 时钟抽象。
type Clock interface {
	Now() time.Time
}

// SystemClock 系统时钟。
type SystemClock struct{}

// Now 返回当前系统时间。
func (SystemClock) Now() time.Time { return time.Now() }

// ManualClock 手动时钟，仅用于测试。
type ManualClock struct {
	mu sync.Mutex
	t  time.Time
}

// NewManual 创建初始时间为 t 的手动时钟。
func NewManual(t time.Time) *ManualClock { return &ManualClock{t: t} }

// Now 返回手动时钟当前时间。
func (m *ManualClock) Now() time.Time {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.t
}

// Advance 前进 d 时长。
func (m *ManualClock) Advance(d time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.t = m.t.Add(d)
}

// Set 直接设置当前时间。
func (m *ManualClock) Set(t time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.t = t
}
