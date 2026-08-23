package repo

import "context"

// UnitOfWork 工作单元：在事务内或只读上下文中提供仓储集合。
// Within 内返回错误（或 panic）时事务完整回滚。
type UnitOfWork interface {
	// Within 在写事务中执行 fn，fn 返回错误则回滚，否则提交。
	Within(ctx context.Context, fn func(ctx context.Context, r *Repos) error) error
	// Read 在只读上下文中执行 fn（不写事务）。
	Read(ctx context.Context, fn func(ctx context.Context, r *Repos) error) error
}
