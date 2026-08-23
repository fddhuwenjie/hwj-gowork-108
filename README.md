# 深海养殖网箱疫病监测、转场与放养许可服务

单进程 Go HTTP JSON 服务，使用 `database/sql` + 嵌入式 SQLite（modernc.org/sqlite，纯 Go、无 CGO）持久化到 `DB_PATH` 文件，管理深远海养殖全业务链：海域建档、网箱投放、鱼群批次登记、环境采集、定时采样、样本交接、实验判定、异常隔离、治疗或消毒、转场审批、网箱清空确认、运输交接与新海域放养。

## 领域文档

| 文档 | 内容 |
| --- | --- |
| [docs/01-领域说明.md](docs/01-领域说明.md) | 业务背景、职责边界、核心业务链与关键不变式 |
| [docs/02-状态转换表.md](docs/02-状态转换表.md) | 全部实体的状态机与迁移条件 |
| [docs/03-数据模型.md](docs/03-数据模型.md) | 19 张表的完整字段与约束 |
| [docs/04-接口契约.md](docs/04-接口契约.md) | HTTP JSON 接口、统一错误、幂等与分页约定 |

## 核心保证

- **不可变历史**：投喂、水质读数、样本/转场交接、判定结果、审计事件只增不改；批次注销（closed）保留全部历史。
- **版本冻结**：转场申请创建时冻结鱼群批次版本、源网箱库存快照、判定规则版本与目的海域风险等级；采样计划冻结规则版本，迟到实验结果只归档到原判定轮次。
- **库存守恒**：同一批次不得同时在两个网箱（唯一部分索引强制）；转场交接逐棒扣减源网箱库存，累计量不得超过申请量与冻结快照；库存不守恒审计接口随时可查。
- **合规闸口**：存在未关闭阳性判定或未关闭消毒记录时，禁止签发放养许可。
- **幂等与乐观锁**：采样接收、样本交接、消毒创建、许可签发支持幂等键（`Idempotency-Key` 头或 `idempotency_key` 字段）；更新均携带 `version` 乐观锁。
- **可重启恢复的后台作业**：采样超时、隔离期限、转场临期、许可到期均持久化于 `jobs` 表；进程重启后残留 running 作业自动恢复，失败作业指数退避重试。
- **真实事务**：采样接收与判定、隔离与消毒、转场交接与库存扣减、放养许可与网箱关闭均在真实 SQLite 事务内完成，失败完整回滚。

## 分层架构

```
cmd/server            入口：配置加载、装配、优雅关闭
internal/config       环境变量配置（PORT、DB_PATH 等）
internal/clock        可注入时钟（系统 / 手动）
internal/apperr       统一错误（HTTP 状态码 + 业务错误码）
internal/logging      结构化 JSON 日志（log/slog）
internal/domain       领域实体、状态转换表、规则引擎、分页
internal/repo         仓储接口与工作单元抽象
internal/sqlite       SQLite 连接、迁移、事务、24 个仓储实现
internal/service      业务规则与事务边界（15 个服务）
internal/audit        审计事件记录
internal/jobs         持久化作业调度器与 4 类作业处理器
internal/httpx        轻量路由、统一响应、中间件、全部 handler
```

## 快速开始

```bash
# 本地运行（需要 Go toolchain go1.26.5）
export GOTOOLCHAIN=local
DB_PATH=./data/app.db PORT=8080 go run ./cmd/server

# 健康检查
curl http://localhost:8080/healthz
```

## 示例：最小业务链

```bash
BASE=http://localhost:8080/api/v1

# 1. 养殖场与海域建档
FARM=$(curl -sX POST $BASE/farms -d '{"name":"蓝海养殖场","owner":"张三"}' | jq -r .id)
AREA=$(curl -sX POST $BASE/sea-areas -d '{"code":"SA-01","name":"一号海域","risk_level":"low"}' | jq -r .id)

# 2. 网箱投放与批次登记、入场
CAGE=$(curl -sX POST $BASE/cages -d "{\"farm_id\":\"$FARM\",\"sea_area_id\":\"$AREA\",\"code\":\"CAGE-01\",\"capacity\":10000}" | jq -r .id)
BATCH=$(curl -sX POST $BASE/batches -d "{\"farm_id\":\"$FARM\",\"species\":\"大黄鱼\",\"initial_quantity\":5000}" | jq -r .id)
curl -sX POST $BASE/batches/$BATCH/stock -d "{\"cage_id\":\"$CAGE\",\"quantity\":5000}"

# 3. 规则版本与采样计划（window 为 Unix 毫秒）
RULE=$(curl -sX POST $BASE/rule-versions -d '{"code":"WATER-STD","min_dissolved_oxygen":5}' | jq -r .id)
curl -sX POST $BASE/rule-versions/$RULE/activate
NOW=$(date +%s000)
PLAN=$(curl -sX POST $BASE/sampling-plans -d "{\"cage_id\":\"$CAGE\",\"batch_id\":\"$BATCH\",\"rule_version_id\":\"$RULE\",\"window_start\":$((NOW-3600000)),\"window_end\":$((NOW+3600000)),\"created_by\":\"李工\"}" | jq -r .id)

# 4. 采样（幂等）→ 交接 → 签收 → 判定
SAMPLE=$(curl -sX POST $BASE/sampling-plans/$PLAN/collect -H 'Idempotency-Key: c-1' -d '{"sample_no":"SMP-1","collector":"甲"}' | jq -r .id)
curl -sX POST $BASE/samples/$SAMPLE/handovers -H 'Idempotency-Key: h-1' -d '{"from_party":"甲","to_party":"乙"}'
ROUND=$(curl -sX POST $BASE/samples/$SAMPLE/receive | jq -r .id)
curl -sX POST $BASE/rounds/$ROUND/results -d '{"result":"negative","lab":"中心实验室"}'

# 5. 转场申请 → 审批 → 交接 → 许可 → 放养
AREA2=$(curl -sX POST $BASE/sea-areas -d '{"code":"SA-02","name":"二号海域"}' | jq -r .id)
CAGE2=$(curl -sX POST $BASE/cages -d "{\"farm_id\":\"$FARM\",\"sea_area_id\":\"$AREA2\",\"code\":\"CAGE-02\",\"capacity\":8000}" | jq -r .id)
TR=$(curl -sX POST $BASE/transfers -d "{\"batch_id\":\"$BATCH\",\"source_cage_id\":\"$CAGE\",\"dest_sea_area_id\":\"$AREA2\",\"quantity\":5000,\"scheduled_at\":$((NOW+259200000)),\"deadline\":$((NOW+345600000))}" | jq -r .id)
curl -sX POST $BASE/transfers/$TR/approve -d '{"version":1}'
curl -sX POST $BASE/transfers/$TR/handovers -d '{"from_party":"场方","to_party":"承运船","quantity":5000}'
PERMIT=$(curl -sX POST $BASE/transfers/$TR/permits -H 'Idempotency-Key: p-1' -d "{\"dest_cage_id\":\"$CAGE2\",\"expires_at\":$((NOW+86400000))}" | jq -r .id)
curl -sX POST $BASE/permits/$PERMIT/use

# 6. 报表
curl -s "$BASE/queries/inventory-audit"
curl -s "$BASE/queries/sea-area-risk-ranking"
```

## 测试与校验

```bash
go test ./...   # 真实临时 SQLite 文件，覆盖全链路/窗口/交接/守恒/幂等/乐观锁/回滚/分页/作业/重启
go vet ./...
go build ./...
```

## Docker 构建

```bash
./build_docker.sh hwj-gowork-108:latest linux/amd64
./build_docker.sh hwj-gowork-108:latest linux/arm64
docker run --rm -e PORT=8080 -e DB_PATH=/data/app.db -v $(pwd)/data:/data -p 8080:8080 hwj-gowork-108:latest
```

## 环境变量

| 变量 | 默认 | 说明 |
| --- | --- | --- |
| `PORT` | 8080 | HTTP 监听端口 |
| `DB_PATH` | 必填 | SQLite 文件路径（禁止 `:memory:`） |
| `LOG_LEVEL` | info | 日志级别（debug/info/warn/error） |
| `JOB_INTERVAL_MS` | 2000 | 作业调度周期（毫秒） |
| `SHUTDOWN_TIMEOUT_SEC` | 10 | 优雅关闭超时（秒） |
