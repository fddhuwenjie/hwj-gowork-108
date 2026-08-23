package sqlite

import (
	"context"

	"hwj-gowork-108/internal/domain"
)

type farmRepo struct{ db DBTX }

func (r *farmRepo) Create(ctx context.Context, f *domain.Farm) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO farms(id, name, owner, contact, created_at, version) VALUES(?,?,?,?,?,?)`,
		f.ID, f.Name, f.Owner, f.Contact, f.CreatedAt, f.Version)
	return err
}

func (r *farmRepo) Get(ctx context.Context, id string) (*domain.Farm, error) {
	var f domain.Farm
	err := r.db.QueryRowContext(ctx,
		`SELECT id, name, owner, contact, created_at, version FROM farms WHERE id = ?`, id).
		Scan(&f.ID, &f.Name, &f.Owner, &f.Contact, &f.CreatedAt, &f.Version)
	if err != nil {
		return nil, notFoundOnNoRows(err, "养殖场")
	}
	return &f, nil
}

func (r *farmRepo) List(ctx context.Context, p domain.Page) ([]domain.Farm, error) {
	where, args := pageClause(p.Cursor)
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, name, owner, contact, created_at, version FROM farms WHERE 1=1`+where+` ORDER BY id LIMIT ?`,
		append(args, p.Limit+1)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Farm
	for rows.Next() {
		var f domain.Farm
		if err := rows.Scan(&f.ID, &f.Name, &f.Owner, &f.Contact, &f.CreatedAt, &f.Version); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func (r *farmRepo) Update(ctx context.Context, f *domain.Farm) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE farms SET name=?, owner=?, contact=?, version=version+1 WHERE id=? AND version=?`,
		f.Name, f.Owner, f.Contact, f.ID, f.Version)
	if err != nil {
		return err
	}
	return optimistic(res, "养殖场")
}
