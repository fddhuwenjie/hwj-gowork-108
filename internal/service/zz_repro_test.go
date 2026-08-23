package service_test

import (
	"context"
	"testing"

	"hwj-gowork-108/internal/domain"
	"hwj-gowork-108/internal/repo"
	"hwj-gowork-108/internal/service"
)

func TestReproConservationAfterEachRod(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	farm, _, cage, batch := e.setupStockedChain()
	_ = farm
	e.setupPlan(cage, batch)
	destArea := must[*domain.SeaArea](e.SeaArea.Create(ctx, service.CreateSeaAreaInput{Code: "SA-Z1", Name: "Z1"}))
	_ = must[*domain.Cage](e.Cage.Deploy(ctx, service.DeployCageInput{FarmID: farm.ID, SeaAreaID: destArea.ID, Code: "CAGE-Z1", Capacity: 9000}))

	tr := must[*domain.TransferRequest](e.Transfer.Create(ctx, service.CreateTransferInput{
		BatchID: batch.ID, SourceCageID: cage.ID, DestSeaAreaID: destArea.ID, Quantity: 5000,
		ScheduledAt: e.nowMs() + 72*3600_000, Deadline: e.nowMs() + 96*3600_000,
	}))
	must[*domain.TransferRequest](e.Transfer.Approve(ctx, tr.ID, service.VersionInput{Version: 1}))

	rods := []int{1000, 1000, 1000, 1000, 1000}
	cum := 0
	for i, q := range rods {
		from := "场方"
		if i > 0 {
			from = "船"
		}
		must[*domain.TransferHandover](e.Transfer.AddHandover(ctx, tr.ID, service.TransferHandoverInput{FromParty: from, ToParty: "船", Quantity: q}))
		cum += q
		var ledger int
		mustOK(e, e.db.Read(ctx, func(ctx context.Context, r *repo.Repos) error {
			var err error
			ledger, err = r.Stocks.SumActiveByCage(ctx, cage.ID)
			return err
		}))
		cg := must[*domain.Cage](e.Cage.Get(ctx, cage.ID))
		t.Logf("rod#%d q=%d cum=%d ledger=%d cage=%d", i+1, q, cum, ledger, cg.CurrentQuantity)
		if ledger != cg.CurrentQuantity {
			t.Fatalf("棒#%d 后不守恒: 账本 %d vs 网箱 %d", i+1, ledger, cg.CurrentQuantity)
		}
	}
}
