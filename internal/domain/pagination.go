package domain

import (
	"strconv"

	"hwj-gowork-108/internal/apperr"
)

// Page 分页请求：limit 上限 + cursor（上一页末条主键）。
type Page struct {
	Limit  int
	Cursor string
}

// DefaultLimit 默认分页大小；MaxLimit 上限。
const (
	DefaultLimit = 20
	MaxLimit     = 100
)

// NormalizePage 规范化分页参数，非法 limit 返回 400。
func NormalizePage(limitRaw, cursor string) (Page, error) {
	p := Page{Limit: DefaultLimit, Cursor: cursor}
	if limitRaw == "" {
		return p, nil
	}
	n, err := strconv.Atoi(limitRaw)
	if err != nil || n <= 0 || n > MaxLimit {
		return Page{}, apperr.BadRequest("limit 必须为 1~" + strconv.Itoa(MaxLimit) + " 的整数")
	}
	p.Limit = n
	return p, nil
}

// Paged 稳定分页响应。
type Paged[T any] struct {
	Items      []T    `json:"items"`
	NextCursor string `json:"next_cursor,omitempty"`
}

// NewPaged 根据查询结果构造分页响应；items 长度大于 page.Limit 时
// 表示存在下一页（调用方需多取一条）。
func NewPaged[T any](items []T, limit int, cursorOf func(T) string) Paged[T] {
	out := Paged[T]{Items: items}
	if len(items) > limit {
		out.Items = items[:limit]
		out.NextCursor = cursorOf(items[limit-1])
	}
	if out.Items == nil {
		out.Items = []T{}
	}
	return out
}
