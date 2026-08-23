package service_test

import (
	"context"
	"testing"

	"hwj-gowork-108/internal/domain"
	"hwj-gowork-108/internal/repo"
	"hwj-gowork-108/internal/service"
)

// TestTransferPerRodConservation 转场逐棒扣减必须在单事务内同时更新账本（cage_stock）
// 与网箱余量（cages.current_quantity），每棒完成后两者守恒，完成后审计无违规。
// 守恒不变式见 docs/01-领域说明.md §四.2：网箱 current_quantity 恒等于未释放 cage_stock 合计。
func TestTransferPerRodConservation(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	farm, _, cage, batch := e.setupStockedChain() // 在箱 5000
	_ = farm
	e.setupPlan(cage, batch)

	destArea := must[*domain.SeaArea](e.SeaArea.Create(ctx, service.CreateSeaAreaInput{Code: "SA-CON", Name: "守恒海域"}))
	destCage := must[*domain.Cage](e.Cage.Deploy(ctx, service.DeployCageInput{FarmID: farm.ID, SeaAreaID: destArea.ID, Code: "CAGE-CON", Capacity: 9000}))

	transfer := must[*domain.TransferRequest](e.Transfer.Create(ctx, service.CreateTransferInput{
		BatchID: batch.ID, SourceCageID: cage.ID, DestSeaAreaID: destArea.ID, Quantity: 5000,
		ScheduledAt: e.nowMs() + 72*3600_000, Deadline: e.nowMs() + 96*3600_000,
	}))
	transfer = must[*domain.TransferRequest](e.Transfer.Approve(ctx, transfer.ID, service.VersionInput{Version: 1}))

	// 分 5 棒交接，每棒 1000；逐棒核对账本合计与网箱余量。
	rods := []int{1000, 1000, 1000, 1000, 1000}
	stocked := 5000
	from := "场方"
	for i, q := range rods {
		to := "船"
		must[*domain.TransferHandover](e.Transfer.AddHandover(ctx, transfer.ID, service.TransferHandoverInput{FromParty: from, ToParty: to, Quantity: q}))
		from = to
		stocked -= q

		var ledger int
		mustOK(e, e.db.Read(ctx, func(ctx context.Context, r *repo.Repos) error {
			var err error
			ledger, err = r.Stocks.SumActiveByCage(ctx, cage.ID)
			return err
		}))
		cg := must[*domain.Cage](e.Cage.Get(ctx, cage.ID))
		if ledger != stocked || cg.CurrentQuantity != stocked {
			t.Fatalf("棒#%d 后不守恒：账本合计 %d、网箱余量 %d，期望 %d", i+1, ledger, cg.CurrentQuantity, stocked)
		}
		if v := must[[]domain.InventoryViolation](e.Query.InventoryAudit(ctx)); len(v) != 0 {
			t.Fatalf("棒#%d 后审计发现守恒违规: %+v", i+1, v)
		}
	}

	// 使用许可入场 → 转场完成；源网箱联动清空，目的网箱入库，两端仍守恒。
	permit, _, err := e.Permit.Issue(ctx, transfer.ID, service.IssuePermitInput{DestCageID: destCage.ID, ExpiresAt: e.nowMs() + 24*3600_000})
	mustOK(e, err)
	must[*domain.StockingPermit](e.Permit.Use(ctx, permit.ID))

	src := must[*domain.Cage](e.Cage.Get(ctx, cage.ID))
	dst := must[*domain.Cage](e.Cage.Get(ctx, destCage.ID))
	if src.CurrentQuantity != 0 || src.Status != domain.CageCleared {
		t.Fatalf("源网箱应清空: %+v", src)
	}
	if dst.CurrentQuantity != 5000 || dst.Status != domain.CageStocked {
		t.Fatalf("目的网箱应在养 5000: %+v", dst)
	}
	if v := must[[]domain.InventoryViolation](e.Query.InventoryAudit(ctx)); len(v) != 0 {
		t.Fatalf("完成后审计应无守恒违规: %+v", v)
	}
}
