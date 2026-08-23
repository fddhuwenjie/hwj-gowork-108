package sqlite

import (
	"database/sql"
	"errors"

	"hwj-gowork-108/internal/apperr"
)

// notFoundOnNoRows 将 sql.ErrNoRows 映射为统一 404。
func notFoundOnNoRows(err error, entity string) error {
	if errors.Is(err, sql.ErrNoRows) {
		return apperr.NotFound(entity)
	}
	return err
}

// optimistic 校验乐观锁更新结果：影响行数为 0 表示版本冲突或状态不满足。
func optimistic(res sql.Result, entity string) error {
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return apperr.VersionConflict(entity)
	}
	return nil
}

// stateGuard 校验带状态条件的更新结果：影响行数为 0 表示状态/版本不满足。
func stateGuard(res sql.Result, entity, message string) error {
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return apperr.StateConflict(message)
	}
	return nil
}

// nullInt64 int64 ←→ sql NULL 互转辅助。
func nullInt64(v *int64) any {
	if v == nil {
		return nil
	}
	return *v
}

func scanNullInt64(v *sql.NullInt64) *int64 {
	if v.Valid {
		n := v.Int64
		return &n
	}
	return nil
}

// pageArgs 构造 keyset 分页的 WHERE 片段：cursor 为上一页末条主键。
func pageClause(cursor string) (string, []any) {
	if cursor == "" {
		return "", nil
	}
	return " AND id > ?", []any{cursor}
}
