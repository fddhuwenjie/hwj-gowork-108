package sqlite

import (
	"context"

	"hwj-gowork-108/internal/domain"
)

type transferRepo struct{ db DBTX }

const transferCols = `id, batch_id, source_cage_id, dest_sea_area_id, quantity, status,
	frozen_batch_version, frozen_source_quantity, frozen_rule_version_id, frozen_dest_risk_level,
	scheduled_at, deadline, reason, created_at, version`

func scanTransfer(row interface{ Scan(...any) error }) (*domain.TransferRequest, error) {
	var t domain.TransferRequest
	err := row.Scan(&t.ID, &t.BatchID, &t.SourceCageID, &t.DestSeaAreaID, &t.Quantity, &t.Status,
		&t.FrozenBatchVersion, &t.FrozenSourceQuantity, &t.FrozenRuleVersionID, &t.FrozenDestRiskLevel,
		&t.ScheduledAt, &t.Deadline, &t.Reason, &t.CreatedAt, &t.Version)
	if err != nil {
		return nil, notFoundOnNoRows(err, "转场申请")
	}
	return &t, nil
}

func (r *transferRepo) Create(ctx context.Context, t *domain.TransferRequest) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO transfer_requests(`+transferCols+`) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		t.ID, t.BatchID, t.SourceCageID, t.DestSeaAreaID, t.Quantity, t.Status,
		t.FrozenBatchVersion, t.FrozenSourceQuantity, t.FrozenRuleVersionID, t.FrozenDestRiskLevel,
		t.ScheduledAt, t.Deadline, t.Reason, t.CreatedAt, t.Version)
	return err
}

func (r *transferRepo) Get(ctx context.Context, id string) (*domain.TransferRequest, error) {
	return scanTransfer(r.db.QueryRowContext(ctx,
		`SELECT `+transferCols+` FROM transfer_requests WHERE id = ?`, id))
}

// UpdateStatus 乐观锁 + 状态迁移。
func (r *transferRepo) UpdateStatus(ctx context.Context, id, from, to string, version int, now int64) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE transfer_requests SET status=?, version=version+1 WHERE id=? AND version=? AND status=?`,
		to, id, version, from)
	if err != nil {
		return err
	}
	return stateGuard(res, "转场申请", "转场申请状态或版本不满足迁移条件")
}

func (r *transferRepo) List(ctx context.Context, batchID, status string, p domain.Page) ([]domain.TransferRequest, error) {
	where, args := pageClause(p.Cursor)
	base := `SELECT ` + transferCols + ` FROM transfer_requests WHERE 1=1`
	if batchID != "" {
		base += ` AND batch_id = ?`
		args = append([]any{batchID}, args...)
	}
	if status != "" {
		base += ` AND status = ?`
		args = append(args, status)
	}
	rows, err := r.db.QueryContext(ctx, base+where+` ORDER BY id LIMIT ?`, append(args, p.Limit+1)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanTransfers(rows)
}

// ActiveByBatch 批次进行中的申请（pending/approved/in_transit）。
func (r *transferRepo) ActiveByBatch(ctx context.Context, batchID string) (*domain.TransferRequest, error) {
	return scanTransfer(r.db.QueryRowContext(ctx,
		`SELECT `+transferCols+` FROM transfer_requests
		 WHERE batch_id = ? AND status IN ('pending','approved','in_transit') ORDER BY id LIMIT 1`, batchID))
}

// ListApprovedNearSchedule 已批准且计划时间在 [now, until] 内的申请（转场临期）。
func (r *transferRepo) ListApprovedNearSchedule(ctx context.Context, now, until int64) ([]domain.TransferRequest, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+transferCols+` FROM transfer_requests
		 WHERE status = 'approved' AND scheduled_at >= ? AND scheduled_at <= ? ORDER BY scheduled_at, id`, now, until)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanTransfers(rows)
}

func scanTransfers(rows interface {
	Next() bool
	Scan(...any) error
	Err() error
}) ([]domain.TransferRequest, error) {
	var out []domain.TransferRequest
	for rows.Next() {
		t, err := scanTransfer(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *t)
	}
	return out, rows.Err()
}

// AuditHandoverMismatch 交接量不守恒审计：
// 已完成的转场交接总量必须等于申请量；任何转场交接总量不得超过申请量。
func (r *transferRepo) AuditHandoverMismatch(ctx context.Context) ([]domain.InventoryViolation, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT t.id, t.quantity, t.status, COALESCE(SUM(h.quantity), 0)
		 FROM transfer_requests t LEFT JOIN transfer_handovers h ON h.transfer_id = t.id
		 WHERE t.status IN ('approved','in_transit','completed')
		 GROUP BY t.id
		 HAVING COALESCE(SUM(h.quantity), 0) > t.quantity
			OR (t.status = 'completed' AND COALESCE(SUM(h.quantity), 0) != t.quantity)
		 ORDER BY t.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.InventoryViolation
	for rows.Next() {
		var id, status string
		var quantity, handed int
		if err := rows.Scan(&id, &quantity, &status, &handed); err != nil {
			return nil, err
		}
		out = append(out, domain.InventoryViolation{
			Kind: "transfer_mismatch", EntityID: id, Expected: quantity, Actual: handed,
			Message: "转场交接总量与申请数量不守恒（状态 " + status + "）",
		})
	}
	return out, rows.Err()
}

type transferHandoverRepo struct{ db DBTX }

func (r *transferHandoverRepo) Insert(ctx context.Context, h *domain.TransferHandover) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO transfer_handovers(id, transfer_id, seq, from_party, to_party, quantity, handed_at, created_at)
		 VALUES(?,?,?,?,?,?,?,?)`,
		h.ID, h.TransferID, h.Seq, h.FromParty, h.ToParty, h.Quantity, h.HandedAt, h.CreatedAt)
	return err
}

func (r *transferHandoverRepo) ListByTransfer(ctx context.Context, transferID string) ([]domain.TransferHandover, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, transfer_id, seq, from_party, to_party, quantity, handed_at, created_at
		 FROM transfer_handovers WHERE transfer_id = ? ORDER BY seq`, transferID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.TransferHandover
	for rows.Next() {
		var h domain.TransferHandover
		if err := rows.Scan(&h.ID, &h.TransferID, &h.Seq, &h.FromParty, &h.ToParty, &h.Quantity, &h.HandedAt, &h.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

func (r *transferHandoverRepo) SumQuantity(ctx context.Context, transferID string) (int, error) {
	var n int
	err := r.db.QueryRowContext(ctx,
		`SELECT COALESCE(SUM(quantity), 0) FROM transfer_handovers WHERE transfer_id = ?`, transferID).Scan(&n)
	return n, err
}

func (r *transferHandoverRepo) MaxSeq(ctx context.Context, transferID string) (int, error) {
	var n int
	err := r.db.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(seq), 0) FROM transfer_handovers WHERE transfer_id = ?`, transferID).Scan(&n)
	return n, err
}
