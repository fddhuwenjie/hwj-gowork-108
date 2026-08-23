package sqlite

import (
	"context"
	"database/sql"
)

// Migrate 创建全部表与索引（幂等，IF NOT EXISTS）。
// schema 与 docs/03-数据模型.md 保持一致。
func Migrate(ctx context.Context, db *sql.DB) error {
	for _, stmt := range schema {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

var schema = []string{
	`CREATE TABLE IF NOT EXISTS farms (
		id TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		owner TEXT NOT NULL DEFAULT '',
		contact TEXT NOT NULL DEFAULT '',
		created_at INTEGER NOT NULL,
		version INTEGER NOT NULL DEFAULT 1
	)`,

	`CREATE TABLE IF NOT EXISTS sea_areas (
		id TEXT PRIMARY KEY,
		code TEXT NOT NULL UNIQUE,
		name TEXT NOT NULL,
		depth_m REAL NOT NULL DEFAULT 0,
		current_speed REAL NOT NULL DEFAULT 0,
		risk_level TEXT NOT NULL DEFAULT 'low',
		status TEXT NOT NULL DEFAULT 'active',
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL,
		version INTEGER NOT NULL DEFAULT 1
	)`,

	`CREATE TABLE IF NOT EXISTS risk_zones (
		id TEXT PRIMARY KEY,
		sea_area_id TEXT NOT NULL REFERENCES sea_areas(id),
		name TEXT NOT NULL,
		risk_level TEXT NOT NULL DEFAULT 'low',
		reason TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL DEFAULT 'active',
		created_at INTEGER NOT NULL,
		version INTEGER NOT NULL DEFAULT 1
	)`,
	`CREATE INDEX IF NOT EXISTS idx_risk_zones_area ON risk_zones(sea_area_id, id)`,

	`CREATE TABLE IF NOT EXISTS cages (
		id TEXT PRIMARY KEY,
		farm_id TEXT NOT NULL REFERENCES farms(id),
		sea_area_id TEXT NOT NULL REFERENCES sea_areas(id),
		code TEXT NOT NULL UNIQUE,
		capacity INTEGER NOT NULL,
		current_quantity INTEGER NOT NULL DEFAULT 0,
		status TEXT NOT NULL DEFAULT 'planned',
		deployed_at INTEGER,
		cleared_at INTEGER,
		closed_at INTEGER,
		created_at INTEGER NOT NULL,
		version INTEGER NOT NULL DEFAULT 1
	)`,
	`CREATE INDEX IF NOT EXISTS idx_cages_area ON cages(sea_area_id, id)`,

	`CREATE TABLE IF NOT EXISTS fish_batches (
		id TEXT PRIMARY KEY,
		farm_id TEXT NOT NULL REFERENCES farms(id),
		species TEXT NOT NULL,
		source TEXT NOT NULL DEFAULT '',
		initial_quantity INTEGER NOT NULL,
		status TEXT NOT NULL DEFAULT 'registered',
		registered_at INTEGER NOT NULL,
		closed_at INTEGER,
		close_reason TEXT NOT NULL DEFAULT '',
		version INTEGER NOT NULL DEFAULT 1
	)`,
	`CREATE INDEX IF NOT EXISTS idx_batches_farm ON fish_batches(farm_id, id)`,
	`CREATE INDEX IF NOT EXISTS idx_batches_status ON fish_batches(status, id)`,

	`CREATE TABLE IF NOT EXISTS cage_stock (
		id TEXT PRIMARY KEY,
		cage_id TEXT NOT NULL REFERENCES cages(id),
		batch_id TEXT NOT NULL REFERENCES fish_batches(id),
		quantity INTEGER NOT NULL,
		stocked_at INTEGER NOT NULL,
		released_at INTEGER
	)`,
	// 不变式：同一批次不得同时出现在两个网箱
	`CREATE UNIQUE INDEX IF NOT EXISTS idx_stock_active_batch ON cage_stock(batch_id) WHERE released_at IS NULL`,
	`CREATE INDEX IF NOT EXISTS idx_stock_cage ON cage_stock(cage_id) WHERE released_at IS NULL`,

	`CREATE TABLE IF NOT EXISTS feeding_records (
		id TEXT PRIMARY KEY,
		cage_id TEXT NOT NULL REFERENCES cages(id),
		batch_id TEXT NOT NULL REFERENCES fish_batches(id),
		feed_type TEXT NOT NULL,
		amount_kg REAL NOT NULL,
		fed_at INTEGER NOT NULL,
		operator TEXT NOT NULL DEFAULT '',
		created_at INTEGER NOT NULL
	)`,
	`CREATE INDEX IF NOT EXISTS idx_feeding_cage ON feeding_records(cage_id, id)`,

	`CREATE TABLE IF NOT EXISTS sensors (
		id TEXT PRIMARY KEY,
		cage_id TEXT NOT NULL REFERENCES cages(id),
		code TEXT NOT NULL UNIQUE,
		model TEXT NOT NULL DEFAULT '',
		metric TEXT NOT NULL,
		status TEXT NOT NULL DEFAULT 'active',
		installed_at INTEGER NOT NULL,
		version INTEGER NOT NULL DEFAULT 1
	)`,
	`CREATE INDEX IF NOT EXISTS idx_sensors_cage ON sensors(cage_id, id)`,

	`CREATE TABLE IF NOT EXISTS sensor_readings (
		id TEXT PRIMARY KEY,
		sensor_id TEXT NOT NULL REFERENCES sensors(id),
		cage_id TEXT NOT NULL REFERENCES cages(id),
		metric TEXT NOT NULL,
		value REAL NOT NULL,
		measured_at INTEGER NOT NULL,
		created_at INTEGER NOT NULL
	)`,
	`CREATE INDEX IF NOT EXISTS idx_readings_cage_metric ON sensor_readings(cage_id, metric, measured_at, id)`,

	`CREATE TABLE IF NOT EXISTS rule_versions (
		id TEXT PRIMARY KEY,
		code TEXT NOT NULL,
		version_no INTEGER NOT NULL,
		status TEXT NOT NULL DEFAULT 'draft',
		min_dissolved_oxygen REAL NOT NULL DEFAULT 0,
		max_ammonia REAL NOT NULL DEFAULT 0,
		max_nitrite REAL NOT NULL DEFAULT 0,
		min_ph REAL NOT NULL DEFAULT 0,
		max_ph REAL NOT NULL DEFAULT 0,
		max_turbidity REAL NOT NULL DEFAULT 0,
		pathogens TEXT NOT NULL DEFAULT '[]',
		effective_from INTEGER,
		created_at INTEGER NOT NULL,
		version INTEGER NOT NULL DEFAULT 1,
		UNIQUE(code, version_no)
	)`,
	// 不变式：同一编码仅一个生效版本
	`CREATE UNIQUE INDEX IF NOT EXISTS idx_rule_active_code ON rule_versions(code) WHERE status = 'active'`,

	`CREATE TABLE IF NOT EXISTS sampling_plans (
		id TEXT PRIMARY KEY,
		cage_id TEXT NOT NULL REFERENCES cages(id),
		batch_id TEXT NOT NULL REFERENCES fish_batches(id),
		rule_version_id TEXT NOT NULL REFERENCES rule_versions(id),
		window_start INTEGER NOT NULL,
		window_end INTEGER NOT NULL,
		status TEXT NOT NULL DEFAULT 'scheduled',
		created_by TEXT NOT NULL DEFAULT '',
		created_at INTEGER NOT NULL,
		version INTEGER NOT NULL DEFAULT 1
	)`,
	`CREATE INDEX IF NOT EXISTS idx_plans_cage ON sampling_plans(cage_id, id)`,
	`CREATE INDEX IF NOT EXISTS idx_plans_status_window ON sampling_plans(status, window_end)`,

	`CREATE TABLE IF NOT EXISTS samples (
		id TEXT PRIMARY KEY,
		plan_id TEXT NOT NULL UNIQUE REFERENCES sampling_plans(id),
		sample_no TEXT NOT NULL UNIQUE,
		collected_at INTEGER NOT NULL,
		collector TEXT NOT NULL,
		status TEXT NOT NULL DEFAULT 'collected',
		created_at INTEGER NOT NULL,
		version INTEGER NOT NULL DEFAULT 1
	)`,

	`CREATE TABLE IF NOT EXISTS sample_handovers (
		id TEXT PRIMARY KEY,
		sample_id TEXT NOT NULL REFERENCES samples(id),
		seq INTEGER NOT NULL,
		from_party TEXT NOT NULL,
		to_party TEXT NOT NULL,
		handed_at INTEGER NOT NULL,
		created_at INTEGER NOT NULL,
		UNIQUE(sample_id, seq)
	)`,

	`CREATE TABLE IF NOT EXISTS determination_rounds (
		id TEXT PRIMARY KEY,
		sample_id TEXT NOT NULL UNIQUE REFERENCES samples(id),
		rule_version_id TEXT NOT NULL REFERENCES rule_versions(id),
		round_no INTEGER NOT NULL DEFAULT 1,
		status TEXT NOT NULL DEFAULT 'pending',
		created_at INTEGER NOT NULL,
		completed_at INTEGER
	)`,

	`CREATE TABLE IF NOT EXISTS determination_results (
		id TEXT PRIMARY KEY,
		round_id TEXT NOT NULL REFERENCES determination_rounds(id),
		result TEXT NOT NULL,
		pathogen TEXT NOT NULL DEFAULT '',
		lab TEXT NOT NULL DEFAULT '',
		decided_at INTEGER NOT NULL,
		archived INTEGER NOT NULL DEFAULT 0,
		closed INTEGER NOT NULL DEFAULT 0,
		closed_at INTEGER,
		note TEXT NOT NULL DEFAULT ''
	)`,
	`CREATE INDEX IF NOT EXISTS idx_results_round ON determination_results(round_id, id)`,

	`CREATE TABLE IF NOT EXISTS quarantine_zones (
		id TEXT PRIMARY KEY,
		sea_area_id TEXT NOT NULL REFERENCES sea_areas(id),
		name TEXT NOT NULL,
		capacity INTEGER NOT NULL DEFAULT 0,
		status TEXT NOT NULL DEFAULT 'active',
		created_at INTEGER NOT NULL,
		version INTEGER NOT NULL DEFAULT 1
	)`,

	`CREATE TABLE IF NOT EXISTS quarantine_records (
		id TEXT PRIMARY KEY,
		batch_id TEXT NOT NULL REFERENCES fish_batches(id),
		zone_id TEXT NOT NULL REFERENCES quarantine_zones(id),
		result_id TEXT NOT NULL REFERENCES determination_results(id),
		reason TEXT NOT NULL DEFAULT '',
		started_at INTEGER NOT NULL,
		deadline INTEGER NOT NULL,
		status TEXT NOT NULL DEFAULT 'active',
		released_at INTEGER,
		version INTEGER NOT NULL DEFAULT 1
	)`,
	// 不变式：同一批次仅一条进行中的隔离
	`CREATE UNIQUE INDEX IF NOT EXISTS idx_quarantine_active_batch ON quarantine_records(batch_id) WHERE status = 'active'`,
	`CREATE INDEX IF NOT EXISTS idx_quarantine_status_deadline ON quarantine_records(status, deadline)`,

	`CREATE TABLE IF NOT EXISTS disinfection_batches (
		id TEXT PRIMARY KEY,
		target_type TEXT NOT NULL,
		target_id TEXT NOT NULL,
		batch_id TEXT NOT NULL DEFAULT '',
		agent TEXT NOT NULL,
		dose TEXT NOT NULL DEFAULT '',
		operator TEXT NOT NULL DEFAULT '',
		started_at INTEGER NOT NULL,
		expires_at INTEGER NOT NULL,
		status TEXT NOT NULL DEFAULT 'active',
		closed_at INTEGER,
		version INTEGER NOT NULL DEFAULT 1
	)`,
	`CREATE INDEX IF NOT EXISTS idx_disinfection_target ON disinfection_batches(target_type, target_id, status)`,
	`CREATE INDEX IF NOT EXISTS idx_disinfection_expiry ON disinfection_batches(status, expires_at)`,

	`CREATE TABLE IF NOT EXISTS transfer_requests (
		id TEXT PRIMARY KEY,
		batch_id TEXT NOT NULL REFERENCES fish_batches(id),
		source_cage_id TEXT NOT NULL REFERENCES cages(id),
		dest_sea_area_id TEXT NOT NULL REFERENCES sea_areas(id),
		quantity INTEGER NOT NULL,
		status TEXT NOT NULL DEFAULT 'pending',
		frozen_batch_version INTEGER NOT NULL,
		frozen_source_quantity INTEGER NOT NULL,
		frozen_rule_version_id TEXT NOT NULL,
		frozen_dest_risk_level TEXT NOT NULL,
		scheduled_at INTEGER NOT NULL,
		deadline INTEGER NOT NULL,
		reason TEXT NOT NULL DEFAULT '',
		created_at INTEGER NOT NULL,
		version INTEGER NOT NULL DEFAULT 1
	)`,
	// 不变式：同一批次仅一张进行中的转场申请
	`CREATE UNIQUE INDEX IF NOT EXISTS idx_transfer_active_batch ON transfer_requests(batch_id) WHERE status IN ('pending','approved','in_transit')`,
	`CREATE INDEX IF NOT EXISTS idx_transfer_status_schedule ON transfer_requests(status, scheduled_at)`,

	`CREATE TABLE IF NOT EXISTS transfer_handovers (
		id TEXT PRIMARY KEY,
		transfer_id TEXT NOT NULL REFERENCES transfer_requests(id),
		seq INTEGER NOT NULL,
		from_party TEXT NOT NULL,
		to_party TEXT NOT NULL,
		quantity INTEGER NOT NULL,
		handed_at INTEGER NOT NULL,
		created_at INTEGER NOT NULL,
		UNIQUE(transfer_id, seq)
	)`,

	`CREATE TABLE IF NOT EXISTS stocking_permits (
		id TEXT PRIMARY KEY,
		permit_no TEXT NOT NULL UNIQUE,
		transfer_id TEXT NOT NULL REFERENCES transfer_requests(id),
		batch_id TEXT NOT NULL REFERENCES fish_batches(id),
		dest_cage_id TEXT NOT NULL REFERENCES cages(id),
		quantity INTEGER NOT NULL,
		status TEXT NOT NULL DEFAULT 'issued',
		issued_at INTEGER NOT NULL,
		expires_at INTEGER NOT NULL,
		used_at INTEGER,
		version INTEGER NOT NULL DEFAULT 1
	)`,
	// 不变式：同一转场单仅一张有效许可
	`CREATE UNIQUE INDEX IF NOT EXISTS idx_permit_issued_transfer ON stocking_permits(transfer_id) WHERE status = 'issued'`,
	`CREATE INDEX IF NOT EXISTS idx_permit_status_expiry ON stocking_permits(status, expires_at)`,

	`CREATE TABLE IF NOT EXISTS audit_events (
		id TEXT PRIMARY KEY,
		entity_type TEXT NOT NULL,
		entity_id TEXT NOT NULL,
		action TEXT NOT NULL,
		actor TEXT NOT NULL DEFAULT '',
		payload TEXT NOT NULL DEFAULT '{}',
		created_at INTEGER NOT NULL
	)`,
	`CREATE INDEX IF NOT EXISTS idx_audit_entity ON audit_events(entity_type, entity_id, id)`,

	`CREATE TABLE IF NOT EXISTS idempotency_keys (
		scope TEXT NOT NULL,
		key TEXT NOT NULL,
		request_hash TEXT NOT NULL,
		status_code INTEGER NOT NULL,
		response TEXT NOT NULL DEFAULT '',
		created_at INTEGER NOT NULL,
		PRIMARY KEY (scope, key)
	)`,

	`CREATE TABLE IF NOT EXISTS jobs (
		id TEXT PRIMARY KEY,
		type TEXT NOT NULL,
		payload TEXT NOT NULL DEFAULT '{}',
		status TEXT NOT NULL DEFAULT 'pending',
		attempts INTEGER NOT NULL DEFAULT 0,
		max_attempts INTEGER NOT NULL DEFAULT 5,
		run_at INTEGER NOT NULL,
		last_error TEXT NOT NULL DEFAULT '',
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL
	)`,
	`CREATE INDEX IF NOT EXISTS idx_jobs_due ON jobs(status, run_at)`,
}
