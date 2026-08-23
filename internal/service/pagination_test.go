package service_test

import (
	"context"
	"testing"

	"hwj-gowork-108/internal/domain"
	"hwj-gowork-108/internal/service"
)

// TestStablePagination 稳定分页：按主键升序翻页，不重复、不遗漏。
func TestStablePagination(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	farm := must[*domain.Farm](e.Farm.Create(ctx, service.CreateFarmInput{Name: "分页养殖场"}))

	const total = 25
	ids := map[string]bool{}
	for i := 0; i < total; i++ {
		b := must[*domain.FishBatch](e.Batch.Register(ctx, service.RegisterBatchInput{FarmID: farm.ID, Species: "鲈鱼", InitialQuantity: 100}))
		ids[b.ID] = false
	}

	// 三页取全：10 + 10 + 5
	seen := map[string]bool{}
	cursor := ""
	pages := 0
	for {
		page := must[domain.Paged[domain.FishBatch]](e.Batch.List(ctx, farm.ID, "", domain.Page{Limit: 10, Cursor: cursor}))
		pages++
		for _, b := range page.Items {
			if seen[b.ID] {
				t.Fatalf("分页重复: %s", b.ID)
			}
			seen[b.ID] = true
			delete(ids, b.ID)
		}
		if page.NextCursor == "" {
			break
		}
		cursor = page.NextCursor
		if pages > 5 {
			t.Fatalf("分页未收敛")
		}
	}
	if len(seen) != total || len(ids) != 0 {
		t.Fatalf("分页不完整: seen=%d missing=%d", len(seen), len(ids))
	}
	if pages != 3 {
		t.Fatalf("应为 3 页: %d", pages)
	}

	// 状态过滤分页
	closed := must[domain.Paged[domain.FishBatch]](e.Batch.List(ctx, farm.ID, domain.BatchClosed, domain.Page{Limit: 10}))
	if len(closed.Items) != 0 {
		t.Fatalf("不应有已注销批次")
	}

	// 非法 limit → 400
	if _, err := domain.NormalizePage("0", ""); err == nil {
		t.Fatalf("limit=0 应报错")
	}
	if _, err := domain.NormalizePage("101", ""); err == nil {
		t.Fatalf("limit=101 应报错")
	}
}
