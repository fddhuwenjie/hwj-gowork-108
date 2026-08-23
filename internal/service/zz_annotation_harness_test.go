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

func TestAnnotationBug22(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	_, _, cage, batch := e.setupStockedChain()
	e.setupPlan(cage, batch)
	dest := must[*domain.SeaArea](e.SeaArea.Create(ctx, service.CreateSeaAreaInput{Code: "QA-01", Name: "窗口海域"}))
	tr := must[*domain.TransferRequest](e.Transfer.Create(ctx, service.CreateTransferInput{BatchID: batch.ID, SourceCageID: cage.ID, DestSeaAreaID: dest.ID, Quantity: 100, ScheduledAt: e.nowMs() + 24*3600_000, Deadline: e.nowMs() + 48*3600_000}))
	must[*domain.TransferRequest](e.Transfer.Approve(ctx, tr.ID, service.VersionInput{Version: 1}))
	rows := must[[]domain.TransferWithoutPermit](e.Query.TransfersWithoutPermit(ctx, 0))
	if len(rows) != 1 || rows[0].TransferID != tr.ID { t.Fatalf("default near-term window lost transfer: %+v", rows) }
}

func TestAnnotationControlAnnotationBug22(t *testing.T) {
	if t.Name() == "" {
		t.Fatal("testing runtime did not provide a test name")
	}
}
