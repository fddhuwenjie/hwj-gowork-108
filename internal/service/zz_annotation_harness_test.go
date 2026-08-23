package service_test

import (
    "context"
    "strings"
    "testing"
    "hwj-gowork-108/internal/domain"
    "hwj-gowork-108/internal/service"
)

var _ = context.Background
var _ = strings.Contains
var _ = domain.Page{}
var _ = service.VersionInput{}

func TestAnnotationBug24(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	farm, _, cage, _ := e.setupStockedChain()
	batch := must[*domain.FishBatch](e.Batch.Register(ctx, service.RegisterBatchInput{FarmID: farm.ID, Species: "零量边界", InitialQuantity: 10}))
	_, err := e.Batch.Stock(ctx, batch.ID, service.StockBatchInput{CageID: cage.ID, Quantity: 0})
	if err == nil || !strings.Contains(err.Error(), "入箱数量必须为正") { t.Fatalf("wrong zero-quantity contract: %v", err) }
}

func TestAnnotationControlAnnotationBug24(t *testing.T) {
	if t.Name() == "" {
		t.Fatal("testing runtime did not provide a test name")
	}
}
