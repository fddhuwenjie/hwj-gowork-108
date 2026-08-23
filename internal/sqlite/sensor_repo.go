package sqlite

import (
	"context"

	"hwj-gowork-108/internal/domain"
)

type feedingRepo struct{ db DBTX }

func (r *feedingRepo) Insert(ctx context.Context, f *domain.FeedingRecord) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO feeding_records(id, cage_id, batch_id, feed_type, amount_kg, fed_at, operator, created_at)
		 VALUES(?,?,?,?,?,?,?,?)`,
		f.ID, f.CageID, f.BatchID, f.FeedType, f.AmountKg, f.FedAt, f.Operator, f.CreatedAt)
	return err
}

func (r *feedingRepo) ListByCage(ctx context.Context, cageID string, p domain.Page) ([]domain.FeedingRecord, error) {
	where, args := pageClause(p.Cursor)
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, cage_id, batch_id, feed_type, amount_kg, fed_at, operator, created_at
		 FROM feeding_records WHERE cage_id = ?`+where+` ORDER BY id LIMIT ?`,
		append(append([]any{cageID}, args...), p.Limit+1)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.FeedingRecord
	for rows.Next() {
		var f domain.FeedingRecord
		if err := rows.Scan(&f.ID, &f.CageID, &f.BatchID, &f.FeedType, &f.AmountKg, &f.FedAt, &f.Operator, &f.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

type sensorRepo struct{ db DBTX }

func (r *sensorRepo) Create(ctx context.Context, s *domain.Sensor) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO sensors(id, cage_id, code, model, metric, status, installed_at, version) VALUES(?,?,?,?,?,?,?,?)`,
		s.ID, s.CageID, s.Code, s.Model, s.Metric, s.Status, s.InstalledAt, s.Version)
	return err
}

func (r *sensorRepo) Get(ctx context.Context, id string) (*domain.Sensor, error) {
	var s domain.Sensor
	err := r.db.QueryRowContext(ctx,
		`SELECT id, cage_id, code, model, metric, status, installed_at, version FROM sensors WHERE id = ?`, id).
		Scan(&s.ID, &s.CageID, &s.Code, &s.Model, &s.Metric, &s.Status, &s.InstalledAt, &s.Version)
	if err != nil {
		return nil, notFoundOnNoRows(err, "传感器")
	}
	return &s, nil
}

func (r *sensorRepo) ListByCage(ctx context.Context, cageID string, p domain.Page) ([]domain.Sensor, error) {
	where, args := pageClause(p.Cursor)
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, cage_id, code, model, metric, status, installed_at, version
		 FROM sensors WHERE cage_id = ?`+where+` ORDER BY id LIMIT ?`,
		append(append([]any{cageID}, args...), p.Limit+1)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Sensor
	for rows.Next() {
		var s domain.Sensor
		if err := rows.Scan(&s.ID, &s.CageID, &s.Code, &s.Model, &s.Metric, &s.Status, &s.InstalledAt, &s.Version); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

type readingRepo struct{ db DBTX }

func (r *readingRepo) Insert(ctx context.Context, rd *domain.SensorReading) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO sensor_readings(id, sensor_id, cage_id, metric, value, measured_at, created_at) VALUES(?,?,?,?,?,?,?)`,
		rd.ID, rd.SensorID, rd.CageID, rd.Metric, rd.Value, rd.MeasuredAt, rd.CreatedAt)
	return err
}

func (r *readingRepo) ListByCage(ctx context.Context, cageID, metric string, p domain.Page) ([]domain.SensorReading, error) {
	where, args := pageClause(p.Cursor)
	base := `SELECT id, sensor_id, cage_id, metric, value, measured_at, created_at FROM sensor_readings WHERE cage_id = ?`
	args = append([]any{cageID}, args...)
	if metric != "" {
		base += ` AND metric = ?`
		args = append(args, metric)
	}
	rows, err := r.db.QueryContext(ctx, base+where+` ORDER BY id LIMIT ?`, append(args, p.Limit+1)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanReadings(rows)
}

// RecentByCage 返回该网箱该指标最近 limit 条读数（按测量时间倒序）。
func (r *readingRepo) RecentByCage(ctx context.Context, cageID, metric string, limit int) ([]domain.SensorReading, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, sensor_id, cage_id, metric, value, measured_at, created_at
		 FROM sensor_readings WHERE cage_id = ? AND metric = ?
		 ORDER BY measured_at DESC, id DESC LIMIT ?`, cageID, metric, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanReadings(rows)
}

func (r *readingRepo) ListCageIDsWithReadings(ctx context.Context, metric string) ([]string, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT DISTINCT cage_id FROM sensor_readings WHERE metric = ? ORDER BY cage_id`, metric)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func scanReadings(rows interface {
	Next() bool
	Scan(...any) error
	Err() error
}) ([]domain.SensorReading, error) {
	var out []domain.SensorReading
	for rows.Next() {
		var rd domain.SensorReading
		if err := rows.Scan(&rd.ID, &rd.SensorID, &rd.CageID, &rd.Metric, &rd.Value, &rd.MeasuredAt, &rd.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, rd)
	}
	return out, rows.Err()
}
