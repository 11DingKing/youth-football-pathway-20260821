# Pathway - 青少年足球人才培养协同平台

Pathway 面向地方足协、青训中心、体校、校园足球项目和社会俱乐部，管理青少年球员从报名建档、资格核验、教练评估、学训计划执行到赛事检验和梯队晋级的完整路径。平台把文化学习、训练负荷、伤病保护、监护人知情和赛风赛纪纳入同一套状态与审计约束，不是比赛比分展示或简单资料 CRUD。

- Go 1.26，纯后端 HTTP 服务
- 默认端口 `49660`
- SQLite 关系索引与按日期分片的 JSONL 原始记录
- 可撤销服务端会话，支持 `guardian`、`coach`、`coordinator`、`regulator` 四类角色

## Architecture

```text
cmd/pathway/        HTTP 服务、信号处理与优雅关闭
cmd/pathwayctl/     初始化、导入导出、核对、索引重建和诊断工具
internal/auth/      bcrypt 账号、会话撤销与过期生命周期
internal/domain/    球员、培养周期、训练中心、评估、计划、晋级状态机
internal/service/   资格约束、事务、幂等、错误链和跨实体编排
internal/store/     持久化接口与事务边界
internal/repo/      JSONL 分片与 SQLite 索引的复合存储
internal/index/     migration、约束、查询和乐观更新
internal/httpapi/   路由、统一错误、请求 ID、鉴权和角色控制
internal/worker/    培养政策重评估、取消、重试和停止
internal/scheduler/ 超期计划升级、核对巡检、退避和永久失败
migrations/        可从空库顺序执行的版本化迁移
```

依赖方向为 `httpapi -> service -> store -> repo -> index/shard`。领域层不依赖 HTTP 或具体数据库，HTTP handler 不直接拼 SQL。

## Data And Invariants

核心关系表包括：

- `athletes`：球员发展档案，外部注册号唯一，带当前培养项目、状态和版本。
- `training_cycles`：市级或区级选材培养周期及开放窗口。
- `training_centers`：足协青训中心、体校或校园足球承办点，带状态和每日接收容量。
- `invited_coaches`：教练及专项、覆盖区域和待评配额。
- `athlete_enrollments`：球员、周期、中心与幂等请求的绑定。
- `coach_assessments`：教练评估分配、结论与证据。
- `development_plans`：兼顾文化课与足球训练的培养承诺及状态流转。
- `promotion_decisions`：梯队晋级建议、复核与发布。
- `guardian_notices`、`outbox_events`：监护人通知及可靠投递租约。
- `development_policies`、`placements`、`escalations`：培养项目匹配、当前去向和逾期升级。
- `audit_entries`、`permanent_failures`、`import_batches`：监管审计、失败处置与批量建档。

迁移包含外键、唯一约束、业务索引、状态检查和并发容量触发器。报名使用周期级幂等键；中心容量和教练待评配额由数据库约束兜底；可变聚合使用版本号阻止静默覆盖。晋级发布后的监护人通知与 outbox 事件在同一事务内落库，失败整体回滚。服务重启后从 SQLite 和 JSONL 恢复，损坏分片会在核对与重建报告中明确列出。

## Authentication And Roles

除健康检查和登录外，默认要求 Bearer 会话。`regulator` 配置培养周期、中心和培养政策；`coach` 负责专业评估；`coordinator` 推进培养计划和晋级流程；`guardian` 提交并跟踪球员档案。退出会立即撤销服务端会话，重启后撤销仍有效；过期和权限不足映射为不同稳定错误码。

首次启动通过环境变量注入账号，明文口令仅用于生成 bcrypt 哈希：

```bash
go run ./cmd/pathwayctl init -data-dir ./data

PATHWAY_AUTH_BOOTSTRAP_USERS='[{"id":"u-regulator","username":"regulator","password":"<strong-password>","role":"regulator"}]' \
  go run ./cmd/pathway config.example.yaml
```

存活检查为 `GET /healthz`。就绪检查为 `GET /readyz`，并实时检查数据库、数据目录、调度器和政策重评 worker。

## Public Workflows

培养周期和中心：

```text
POST /api/training_cycles
POST /api/training_cycles/{id}/training-centers
POST /api/training-centers/{id}/activate
POST /api/training_cycles/{id}/transition
GET  /api/training_cycles/{id}/training-centers
```

球员培养路径：

```text
POST /api/athletes
POST /api/athletes/{id}/intake
POST /api/athletes/{id}/assessments
POST /api/assessments/{id}/decision
POST /api/athletes/{id}/development-plans
POST /api/development-plans/{id}/transition
POST /api/athletes/{id}/promotion
POST /api/athletes/{id}/promotion/verify
POST /api/athletes/{id}/guardian_notice
```

监管和恢复：

```text
GET  /api/athletes
GET  /api/athletes/{id}
GET  /api/stats/backlog
GET  /api/audit
GET  /api/failures
POST /api/failures/{id}/retry
POST /api/batches/import
GET  /api/batches/export
```

创建北京市青少年足球培养周期示例：

```bash
curl -s -X POST http://localhost:49660/api/training_cycles \
  -H 'Authorization: Bearer <token>' \
  -H 'Content-Type: application/json' \
  -d '{
    "code":"BJ-YOUTH-2026-AUTUMN",
    "title":"北京市青少年足球秋季培养周期",
    "theme":"学训赛一体化后备人才培养",
    "opens_at":"2026-08-20T08:00:00+08:00",
    "closes_at":"2026-09-20T18:00:00+08:00",
    "actor":"北京市足球青训中心"
  }'
```

## Build And Verification

```bash
go mod tidy
go fmt ./...
go vet ./...
go build ./...
go test -timeout=300s -count=1 ./...
go test -race -timeout=420s -count=1 ./...
docker build -t youth-football-pathway:local .
```

测试使用临时真实 SQLite 数据库和可注入时钟，不依赖在线服务或随机等待，覆盖状态机、跨实体资格、事务回滚、幂等、并发容量、乐观冲突、会话生命周期、分页过滤、重启恢复、worker 重试取消及 HTTP 错误契约。

## Operations

```bash
go run ./cmd/pathwayctl init -data-dir ./data
go run ./cmd/pathwayctl import -file athletes.json
go run ./cmd/pathwayctl export -out athletes.jsonl
go run ./cmd/pathwayctl reconcile
go run ./cmd/pathwayctl rebuild-index
go run ./cmd/pathwayctl diagnose
```

`reconcile` 比较 JSONL 分片与 SQLite 索引，`rebuild-index` 从可读取分片恢复索引，`diagnose` 汇总存储可写性、球员与政策数量、逾期档案、schema 版本和损坏分片。
