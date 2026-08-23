# Yangquan Summer Care

阳泉暑期托管协同服务面向双职工家庭的暑期照护需求，为矿区 37 个暑托班统一编排课业辅导、非遗体验、体能锻炼、安全研学和户外活动。返乡大学生、退役军人、消防救援人员等导师以统一的身份、场地、课程资源和安全事件流程协作，后台任务负责物资与活动执行，审计记录保证每次关键操作可追溯。

系统把“暑托项目—矿区服务点—学生报名—课程物资—安全事件”作为相互关联的业务链：项目需要先激活，服务点按容量和无障碍条件接收报名，课程物资以批次和有效期分配，安全事件必须完成处置动作才能关闭。所有写操作支持幂等键、乐观版本和事务回滚，适合持续扩展更多暑托班和独立运行边界。

## Architecture

HTTP 进程从 `cmd/server/main.go` 启动。请求先经过 request-ID、恢复、结构化日志、Bearer 会话认证和角色授权，再进入应用服务。服务层通过 repository 接口执行跨实体不变量；SQLite 实现执行真实 SQL 和版本化 migration。课程物资 worker 领取带租约的持久化任务，支持重试、退避、永久失败记录和 context 取消。

Main packages:

- `internal/domain/response`: 暑托项目、课程等级、矿区服务点和项目-服务点关联。
- `internal/domain/shelter`: 托管服务点容量、报名、预留、签到和取消生命周期。
- `internal/domain/resource`: 课程物资批次、领用任务、租约、重试和送达终态。
- `internal/domain/incident`: 安全事件、处置动作、升级、解决和复核关闭。
- `internal/domain/identity`: users, business roles, password verification, expiring sessions, and revocation.
- `internal/service`: cross-aggregate transactions, role checks, idempotency, audit writes, and context propagation.
- `internal/storage/sqlite`: real SQL migrations, optimistic updates, conditional capacity changes, pagination, recovery, and repositories.
- `internal/httpapi`: JSON contracts, stable public error codes, health/readiness probes, and API handlers.
- `internal/worker`: bounded parallel dispatch, leases, retry scheduling, cancellation, and graceful stop.

## Persistence

嵌入式 migration 创建 18 张有关联的表，包括租户、用户、会话、矿区、暑托项目、服务点、报名、物资仓、物资批次与任务、安全事件、审计和幂等记录。外键、唯一约束、检查约束和业务索引均启用；启动 migration 可重复执行，关闭后重新打开数据库仍能恢复报名、物资和事件状态。

Critical multi-write operations run through `WithinTransaction`. For example, shelter placement updates the application and reserves capacity in the same transaction; resource approval reserves eligible lots, updates task items, changes the task state, and appends its audit event atomically. Any later error rolls the whole transaction back.

SQLite uses WAL, foreign keys, a five-second busy timeout, serializable transactions, optimistic versions, conditional updates, and uniqueness constraints. These mechanisms protect capacity, ownership, task leases, tenant boundaries, and idempotency under concurrent requests.

## Identity And Roles

Sessions are stored server-side as token hashes. Authentication checks expiry, revocation, user activity, tenant identity, and the current role on every request. Logout persists revocation immediately. The business roles are:

- `commander`: 暑托项目负责人，可创建/变更项目、注册导师并审批课程物资。
- `liaison`: 服务点联络员，管理本矿区服务点、学生报名和安全事件。
- `dispatcher`: 课程物资调度员，领取、重试并完成物资任务和安全动作。
- `auditor`: 审计人员，读取受保护记录并执行复核后事件关闭。

For local bootstrap only, set both `CARE_BOOTSTRAP_USERNAME` and `CARE_BOOTSTRAP_PASSWORD`. No credential is committed or supplied by default.

## HTTP API

Public probes:

- `GET /healthz`: process liveness.
- `GET /readyz`: verifies the required database dependency with a bounded context.

Core authenticated routes:

- `POST /v1/sessions/login`, `POST /v1/sessions/logout`, `POST /v1/users`.
- `GET|POST /v1/care-programs`（兼容 `/v1/plans`）以及项目激活、待命、升级、关闭和服务点绑定。
- `/v1/host-sites`（兼容 `/v1/shelters`）覆盖服务点创建、开放、关闭、容量检索、学生报名、分配、签到和取消。
- `/v1/course-tasks`（兼容 `/v1/resource-tasks`）覆盖课程物资任务创建、审批、排队、取消、分页、worker 租约、重试和送达。
- `/v1/safety-incidents`（兼容 `/v1/incidents`）覆盖安全事件上报、分派、升级、动作完成、解决、关闭、过滤和分页。

Errors use a stable JSON envelope with `code`, a public message, and `request_id`. Conflict, validation, authentication, authorization, not-found, cancellation, and deadline outcomes remain distinguishable without exposing internal SQL or credentials.

## Configuration

Copy values from `.env.example` into the process environment as needed:

```text
CARE_ADDR=:8080
CARE_DB_PATH=./data/summer-care.db
CARE_SESSION_TTL=8h
CARE_WORKER_POLL=2s
CARE_WORKER_LEASE=30s
CARE_SHUTDOWN_TIMEOUT=10s
```

`CARE_WORKER_LEASE` must exceed the polling interval. Shutdown stops new HTTP work, cancels worker polling and active deliveries, waits within the configured timeout, and closes SQLite.

## Build And Run

The module declares Go 1.24. Use the installed local toolchain explicitly:

```sh
GOTOOLCHAIN=local go build ./...
GOTOOLCHAIN=local go run ./cmd/server
```

The checked-in Dockerfile uses `golang:1.24-bookworm`, builds the real `cmd/server` package with CGO enabled for SQLite, and starts `/app/summer-care-server` as an unprivileged user:

```sh
docker build -t yangquan-summer-care:foundation .
docker run --rm -p 18080:8080 yangquan-summer-care:foundation
curl --fail http://127.0.0.1:18080/readyz
```

## Verification

All core tests are local and deterministic. SQLite integration tests use temporary real database files and never skip because an online service is absent.

```sh
GOTOOLCHAIN=local go test ./... -count=1
GOTOOLCHAIN=local go test -race ./... -count=1
GOTOOLCHAIN=local go vet ./...
GOTOOLCHAIN=local go build ./...
```

Coverage includes domain state machines and illegal transitions, service transactions, role enforcement, idempotency, rollback, conditional capacity under concurrency, optimistic conflicts, migration and restart recovery, HTTP status/error/request-ID contracts, session revocation, worker lease behavior, retry scheduling, and cancellation.
