# SAM - Service Availability Monitor

> 远程服务可用性遥测系统设计方案

## 1. 项目概述

### 1.1 目标

构建一个生产级的远程服务可用性遥测平台，支持：

- **主动探测**：定期向目标服务发送探测请求（HTTP、TCP、ICMP、DNS），记录响应状态与延迟
- **被动接收**：提供上报端点，允许服务主动推送心跳和指标数据
- **实时告警**：基于规则引擎检测异常并通过多渠道通知
- **可视化仪表盘**：展示服务状态总览、历史趋势、事件时间线

### 1.2 技术栈

| 层级 | 技术选型 | 说明 |
|------|----------|------|
| 后端 | Go 1.22+ | 高并发探测引擎、API 服务 |
| 前端 | React 18 + TypeScript | SPA 仪表盘 |
| 样式 | Tailwind CSS 3 | Utility-first CSS |
| 关系数据库 | PostgreSQL 16 | 配置、用户、告警等业务数据 |
| 时序数据库 | TimescaleDB | 探测指标、延迟数据、历史趋势 |
| 缓存 | Redis | 实时状态缓存、分布式锁、限流 |
| 消息 | Go channels + 可选 NATS | 内部事件总线 |

### 1.3 核心设计原则

1. **并发优先**：充分利用 Go goroutine 和 channel 实现高效并发探测
2. **可插拔架构**：探测器、通知器、存储后端均通过接口抽象，易于扩展
3. **优雅降级**：单个探测失败不影响整体系统，支持断路器模式
4. **可观测性**：系统自身也需要可观测，暴露 Prometheus 指标

---

## 2. 系统架构

### 2.1 架构总览

```
┌─────────────────────────────────────────────────────────────────┐
│                        Frontend (React)                         │
│  ┌──────────┐  ┌──────────┐  ┌──────────┐  ┌───────────────┐  │
│  │ Dashboard │  │ Services │  │  Alerts  │  │ Incidents     │  │
│  └────┬─────┘  └────┬─────┘  └────┬─────┘  └───────┬───────┘  │
│       └──────────────┴─────────────┴────────────────┘          │
│                            │ REST / WebSocket                   │
└────────────────────────────┼────────────────────────────────────┘
                             │
┌────────────────────────────┼────────────────────────────────────┐
│                     API Gateway (Go)                            │
│  ┌──────────┐  ┌──────────┐  ┌──────────┐  ┌───────────────┐  │
│  │   Auth    │  │   CRUD   │  │ Ingest   │  │  WebSocket    │  │
│  │Middleware │  │ Handlers │  │ Endpoint │  │  Hub          │  │
│  └──────────┘  └──────────┘  └────┬─────┘  └───────────────┘  │
└────────────────────────────────────┼────────────────────────────┘
                                     │
┌────────────────────────────────────┼────────────────────────────┐
│                      Core Engine (Go)                           │
│                                    │                            │
│  ┌─────────────────────────────────▼──────────────────────────┐│
│  │                    Event Bus (channels)                     ││
│  └──┬──────────┬──────────┬──────────┬───────────┬───────────┘│
│     │          │          │          │           │             │
│  ┌──▼───┐  ┌──▼───┐  ┌──▼──────┐  ┌▼────────┐ ┌▼──────────┐│
│  │Probe │  │Ingest│  │  Alert  │  │Aggregate│ │  Status    ││
│  │Engine│  │Worker│  │  Engine │  │ Worker  │ │  Tracker   ││
│  └──┬───┘  └──┬───┘  └──┬──────┘  └┬────────┘ └┬──────────┘│
│     │         │         │          │           │             │
│  ┌──▼───┐    │      ┌──▼──────┐   │           │             │
│  │Probes│    │      │Notifier │   │           │             │
│  │Pool  │    │      │ Router  │   │           │             │
│  └──────┘    │      └─────────┘   │           │             │
└──────┬───────┴──────────┬─────────┴───────────┴─────────────┘
       │                  │
┌──────▼──────────────────▼───────────────────────────────────────┐
│                      Storage Layer                               │
│  ┌──────────────┐  ┌──────────────┐  ┌──────────────────────┐  │
│  │ PostgreSQL   │  │ TimescaleDB  │  │      Redis           │  │
│  │ ─────────    │  │ ─────────    │  │ ─────────            │  │
│  │ • Services   │  │ • Metrics    │  │ • Current Status     │  │
│  │ • Users      │  │ • Latency    │  │ • Rate Limiting      │  │
│  │ • Alerts     │  │ • Uptime     │  │ • Distributed Lock   │  │
│  │ • Incidents  │  │ • Events     │  │ • Probe Scheduling   │  │
│  └──────────────┘  └──────────────┘  └──────────────────────┘  │
└─────────────────────────────────────────────────────────────────┘
```

### 2.2 核心组件

| 组件 | 职责 | 关键设计点 |
|------|------|-----------|
| **Probe Engine** | 调度并执行主动探测任务 | Worker Pool 模式，动态伸缩 |
| **Ingest Worker** | 接收并处理被动上报数据 | 批量写入，背压控制 |
| **Event Bus** | 组件间解耦通信 | Go channels，fan-out 分发 |
| **Alert Engine** | 规则评估与告警决策 | 滑动窗口、连续失败计数 |
| **Notifier Router** | 告警通知分发 | 多渠道（Webhook、Email、Slack） |
| **Aggregate Worker** | 定期聚合时序数据 | 降采样、SLA 计算 |
| **Status Tracker** | 维护服务实时状态 | Redis 缓存、状态机转换 |

---

## 3. 后端架构设计 (Go)

### 3.1 项目结构

```
backend/
├── cmd/
│   └── sam/
│       └── main.go              # 入口，依赖注入，启动编排
├── internal/
│   ├── domain/                  # 领域模型（纯 Go struct，无外部依赖）
│   │   ├── service.go           # Service 实体
│   │   ├── probe.go             # Probe 配置与结果
│   │   ├── alert.go             # Alert 规则与事件
│   │   ├── incident.go          # Incident 实体
│   │   └── user.go              # User 实体
│   ├── probe/                   # 探测引擎
│   │   ├── engine.go            # 调度器核心
│   │   ├── worker.go            # Worker Pool
│   │   ├── prober.go            # Prober 接口定义
│   │   ├── http_prober.go       # HTTP/HTTPS 探测器
│   │   ├── tcp_prober.go        # TCP 端口探测器
│   │   ├── icmp_prober.go       # ICMP Ping 探测器
│   │   └── dns_prober.go        # DNS 解析探测器
│   ├── ingest/                  # 被动接收
│   │   ├── handler.go           # Ingest HTTP Handler
│   │   ├── processor.go         # 数据处理管道
│   │   └── validator.go         # 数据校验
│   ├── alert/                   # 告警引擎
│   │   ├── engine.go            # 规则评估引擎
│   │   ├── rule.go              # 规则定义与匹配
│   │   └── state.go             # 告警状态机
│   ├── notify/                  # 通知系统
│   │   ├── router.go            # 通知路由
│   │   ├── notifier.go          # Notifier 接口
│   │   ├── webhook.go           # Webhook 通知器
│   │   ├── email.go             # Email 通知器
│   │   └── slack.go             # Slack 通知器
│   ├── event/                   # 事件总线
│   │   ├── bus.go               # Event Bus 实现
│   │   └── types.go             # 事件类型定义
│   ├── storage/                 # 存储层
│   │   ├── postgres/            # PostgreSQL 实现
│   │   │   ├── service_repo.go
│   │   │   ├── alert_repo.go
│   │   │   ├── incident_repo.go
│   │   │   └── user_repo.go
│   │   ├── timescale/           # TimescaleDB 实现
│   │   │   ├── metrics_repo.go
│   │   │   └── aggregate.go
│   │   └── redis/               # Redis 实现
│   │       ├── status_cache.go
│   │       └── lock.go
│   ├── api/                     # HTTP API 层
│   │   ├── server.go            # HTTP Server 配置
│   │   ├── middleware/          # 中间件
│   │   │   ├── auth.go
│   │   │   ├── ratelimit.go
│   │   │   ├── cors.go
│   │   │   └── logging.go
│   │   ├── handler/             # 请求处理器
│   │   │   ├── service_handler.go
│   │   │   ├── alert_handler.go
│   │   │   ├── metrics_handler.go
│   │   │   ├── incident_handler.go
│   │   │   └── auth_handler.go
│   │   └── ws/                  # WebSocket
│   │       └── hub.go
│   └── config/                  # 配置管理
│       └── config.go
├── pkg/                         # 可导出的公共包
│   ├── sdk/                     # 客户端 SDK（供被监控服务使用）
│   │   └── heartbeat.go
│   └── timeutil/                # 时间工具
│       └── timeutil.go
├── migrations/                  # 数据库迁移
│   ├── 001_init_schema.up.sql
│   └── 001_init_schema.down.sql
└── Makefile
```

### 3.2 核心接口设计

#### Prober 接口 — 可插拔探测器

```go
// Prober 定义探测器的统一接口
type Prober interface {
    // Type 返回探测器类型标识
    Type() ProbeType
    // Probe 执行一次探测，返回结果
    Probe(ctx context.Context, target Target) ProbeResult
}

// ProbeType 探测器类型枚举
type ProbeType string

const (
    ProbeTypeHTTP ProbeType = "http"
    ProbeTypeTCP  ProbeType = "tcp"
    ProbeTypeICMP ProbeType = "icmp"
    ProbeTypeDNS  ProbeType = "dns"
)

// Target 探测目标
type Target struct {
    Address  string            // 目标地址
    Port     int               // 端口号（TCP 用）
    Method   string            // HTTP 方法
    Headers  map[string]string // HTTP 自定义头
    Body     string            // HTTP 请求体
    Timeout  time.Duration     // 超时时间
    Metadata map[string]string // 扩展元数据
}

// ProbeResult 探测结果
type ProbeResult struct {
    Success    bool          // 是否成功
    StatusCode int           // HTTP 状态码（HTTP 探测用）
    Latency    time.Duration // 响应延迟
    Error      string        // 错误信息
    Timestamp  time.Time     // 探测时间
    Metadata   map[string]string // 扩展数据（如 TLS 证书信息）
}
```

#### Repository 接口 — 存储层抽象

```go
// ServiceRepository 服务配置存储
type ServiceRepository interface {
    Create(ctx context.Context, svc *Service) error
    GetByID(ctx context.Context, id string) (*Service, error)
    List(ctx context.Context, filter ServiceFilter) ([]*Service, error)
    Update(ctx context.Context, svc *Service) error
    Delete(ctx context.Context, id string) error
}

// MetricsRepository 时序指标存储
type MetricsRepository interface {
    // WriteProbeResult 写入单条探测结果
    WriteProbeResult(ctx context.Context, result *ProbeResult) error
    // WriteBatch 批量写入
    WriteBatch(ctx context.Context, results []*ProbeResult) error
    // Query 查询时间范围内的指标
    Query(ctx context.Context, q MetricsQuery) (*MetricsResult, error)
    // Aggregate 获取聚合数据（用于 Dashboard）
    Aggregate(ctx context.Context, q AggregateQuery) (*AggregateResult, error)
}

// Notifier 通知器接口
type Notifier interface {
    Type() string
    Send(ctx context.Context, alert *AlertEvent) error
}
```

### 3.3 Probe Engine — 并发探测引擎

这是后端最核心的组件，体现 Go 并发编程能力。

```
                    ┌────────────────────────┐
                    │     Probe Engine       │
                    │  (Scheduler + Manager) │
                    └───────────┬────────────┘
                                │
                    ┌───────────▼────────────┐
                    │     Probe Queue        │
                    │  (Buffered Channel)    │
                    └───────────┬────────────┘
                                │
              ┌─────────────────┼─────────────────┐
              │                 │                  │
       ┌──────▼──────┐  ┌──────▼──────┐  ┌───────▼─────┐
       │  Worker #1  │  │  Worker #2  │  │  Worker #N  │
       │             │  │             │  │             │
       │ ┌─────────┐ │  │ ┌─────────┐ │  │ ┌─────────┐ │
       │ │  HTTP   │ │  │ │  TCP    │ │  │ │  ICMP   │ │
       │ │ Prober  │ │  │ │ Prober  │ │  │ │ Prober  │ │
       │ └─────────┘ │  │ └─────────┘ │  │ └─────────┘ │
       └──────┬──────┘  └──────┬──────┘  └───────┬─────┘
              │                │                  │
              └────────────────┼──────────────────┘
                               │
                    ┌──────────▼───────────┐
                    │    Result Channel    │
                    │  → Event Bus        │
                    └─────────────────────┘
```

#### 关键设计细节

```go
// Engine 探测引擎核心
type Engine struct {
    scheduler  *Scheduler          // 调度器：管理定时任务
    workerPool chan struct{}        // Worker Pool 信号量
    probeQueue chan ProbeTask       // 探测任务队列
    resultCh   chan ProbeResult     // 结果输出通道
    probers    map[ProbeType]Prober // 注册的探测器
    eventBus   *event.Bus          // 事件总线

    mu         sync.RWMutex
    services   map[string]*ServiceState // 运行时服务状态

    ctx        context.Context
    cancel     context.CancelFunc
}

// Start 启动引擎
func (e *Engine) Start(ctx context.Context) error {
    e.ctx, e.cancel = context.WithCancel(ctx)

    // 1. 启动 Worker Pool
    for i := 0; i < e.config.WorkerCount; i++ {
        go e.worker(i)
    }

    // 2. 启动结果处理器
    go e.resultProcessor()

    // 3. 启动调度器（将到期任务投递到 probeQueue）
    go e.scheduler.Run(e.ctx, e.probeQueue)

    // 4. 监听服务配置变更
    go e.watchConfigChanges()

    return nil
}

// worker 单个工作协程
func (e *Engine) worker(id int) {
    for {
        select {
        case <-e.ctx.Done():
            return
        case task := <-e.probeQueue:
            prober, ok := e.probers[task.ProbeType]
            if !ok {
                continue
            }

            // 执行探测（带超时控制）
            probeCtx, cancel := context.WithTimeout(e.ctx, task.Timeout)
            result := prober.Probe(probeCtx, task.Target)
            cancel()

            result.ServiceID = task.ServiceID
            result.ProbeID = task.ProbeID

            // 发送结果
            select {
            case e.resultCh <- result:
            case <-e.ctx.Done():
                return
            }
        }
    }
}

// GracefulShutdown 优雅关闭
func (e *Engine) GracefulShutdown(timeout time.Duration) error {
    e.cancel() // 停止接收新任务

    // 等待进行中的探测完成
    done := make(chan struct{})
    go func() {
        e.wg.Wait()
        close(done)
    }()

    select {
    case <-done:
        return nil
    case <-time.After(timeout):
        return fmt.Errorf("shutdown timed out after %v", timeout)
    }
}
```

### 3.4 Event Bus — 事件驱动架构

```go
// EventType 事件类型
type EventType string

const (
    EventProbeCompleted  EventType = "probe.completed"
    EventServiceDown     EventType = "service.down"
    EventServiceUp       EventType = "service.up"
    EventAlertTriggered  EventType = "alert.triggered"
    EventAlertResolved   EventType = "alert.resolved"
    EventHeartbeatRecv   EventType = "heartbeat.received"
    EventMetricsIngested EventType = "metrics.ingested"
)

// Bus 事件总线
type Bus struct {
    subscribers map[EventType][]chan Event
    mu          sync.RWMutex
    bufferSize  int
}

// Publish fan-out 发布事件到所有订阅者
func (b *Bus) Publish(evt Event) {
    b.mu.RLock()
    defer b.mu.RUnlock()

    subs := b.subscribers[evt.Type]
    for _, ch := range subs {
        select {
        case ch <- evt:
        default:
            // 订阅者处理过慢，记录告警（不阻塞发布者）
        }
    }
}
```

### 3.5 Alert Engine — 告警引擎

```
  ProbeResult ──► StatusTracker ──► 状态变更事件
                                        │
                                        ▼
                                  AlertEngine
                                  ┌─────────────────┐
                                  │ Rule Evaluator   │
                                  │ ┌─────────────┐  │
                                  │ │ Consecutive  │  │   连续 N 次失败
                                  │ │ Failure Rule │  │
                                  │ ├─────────────┤  │
                                  │ │ Latency      │  │   延迟超阈值
                                  │ │ Threshold    │  │
                                  │ ├─────────────┤  │
                                  │ │ Availability │  │   可用率低于阈值
                                  │ │ SLA Rule     │  │
                                  │ └─────────────┘  │
                                  └────────┬─────────┘
                                           │
                                  ┌────────▼─────────┐
                                  │ Notifier Router  │
                                  │ ┌──────┐┌──────┐ │
                                  │ │Webhk ││Email │ │
                                  │ └──────┘└──────┘ │
                                  │ ┌──────┐         │
                                  │ │Slack │         │
                                  │ └──────┘         │
                                  └──────────────────┘
```

#### 告警状态机

```
                  触发条件满足
    OK ─────────────────────────► FIRING
    ▲                               │
    │         恢复条件满足           │
    │◄──────────────────────────────│
    │                               │
    │         手动确认               ▼
    │◄──────────────────────── ACKNOWLEDGED
```

### 3.6 Ingest Pipeline — 被动数据接收管道

```go
// Pipeline 数据接收处理管道
type Pipeline struct {
    intake    chan IngestPayload  // 接收入口
    batchCh   chan []IngestPayload // 批量处理通道
    batchSize int
    flushInterval time.Duration
    metrics   MetricsRepository
    eventBus  *event.Bus
}

// Run 启动管道
// 实现批量聚合写入：收到单条数据后缓冲，
// 达到 batchSize 或 flushInterval 后批量写入
func (p *Pipeline) Run(ctx context.Context) {
    var batch []IngestPayload
    ticker := time.NewTicker(p.flushInterval)
    defer ticker.Stop()

    for {
        select {
        case <-ctx.Done():
            if len(batch) > 0 {
                p.flush(batch) // 关闭前刷入剩余数据
            }
            return
        case payload := <-p.intake:
            batch = append(batch, payload)
            if len(batch) >= p.batchSize {
                p.flush(batch)
                batch = batch[:0]
            }
        case <-ticker.C:
            if len(batch) > 0 {
                p.flush(batch)
                batch = batch[:0]
            }
        }
    }
}
```

### 3.7 Graceful Lifecycle — 优雅生命周期管理

```go
func main() {
    cfg := config.Load()

    // === 依赖初始化 ===
    db := postgres.Connect(cfg.Database)
    tsdb := timescale.Connect(cfg.Timescale)
    rdb := redis.Connect(cfg.Redis)

    // === 核心组件装配 ===
    eventBus := event.NewBus(1024)

    probeEngine := probe.NewEngine(probe.Config{
        WorkerCount: cfg.ProbeWorkers,
        QueueSize:   cfg.ProbeQueueSize,
    }, eventBus)

    alertEngine := alert.NewEngine(eventBus, db)
    ingestPipeline := ingest.NewPipeline(tsdb, eventBus)
    statusTracker := status.NewTracker(rdb, eventBus)

    apiServer := api.NewServer(cfg.API, db, tsdb, rdb)

    // === 启动所有组件 ===
    ctx, cancel := context.WithCancel(context.Background())

    g, gCtx := errgroup.WithContext(ctx)
    g.Go(func() error { return probeEngine.Start(gCtx) })
    g.Go(func() error { return alertEngine.Start(gCtx) })
    g.Go(func() error { return ingestPipeline.Run(gCtx) })
    g.Go(func() error { return statusTracker.Run(gCtx) })
    g.Go(func() error { return apiServer.ListenAndServe() })

    // === 优雅关闭 ===
    quit := make(chan os.Signal, 1)
    signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

    <-quit
    log.Info("shutting down...")

    // 按依赖顺序关闭
    cancel()
    apiServer.Shutdown(30 * time.Second)

    if err := g.Wait(); err != nil {
        log.Error("shutdown error", "err", err)
    }
}
```

---

## 4. 数据模型设计

### 4.1 PostgreSQL — 业务数据

#### services 表

```sql
CREATE TABLE services (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name        VARCHAR(255) NOT NULL,
    description TEXT,

    -- 探测配置
    probe_type     VARCHAR(20) NOT NULL,          -- http, tcp, icmp, dns
    target_url     VARCHAR(2048) NOT NULL,         -- 目标地址
    probe_interval INTERVAL NOT NULL DEFAULT '30s', -- 探测间隔
    timeout        INTERVAL NOT NULL DEFAULT '10s', -- 超时时间

    -- HTTP 特有配置（JSONB 存储，灵活扩展）
    http_config JSONB DEFAULT '{}',
    -- 示例: {"method": "GET", "headers": {"Authorization": "Bearer xxx"},
    --        "expected_status": 200, "body": ""}

    -- 状态
    is_active   BOOLEAN NOT NULL DEFAULT true,
    current_status VARCHAR(20) DEFAULT 'unknown', -- up, down, degraded, unknown

    -- 分组与标签
    group_name  VARCHAR(100),
    tags        JSONB DEFAULT '[]',

    -- 归属
    owner_id    UUID REFERENCES users(id),
    team_id     UUID REFERENCES teams(id),

    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_services_active ON services(is_active) WHERE is_active = true;
CREATE INDEX idx_services_status ON services(current_status);
CREATE INDEX idx_services_group ON services(group_name);
CREATE INDEX idx_services_tags ON services USING GIN(tags);
```

#### alert_rules 表

```sql
CREATE TABLE alert_rules (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    service_id  UUID NOT NULL REFERENCES services(id) ON DELETE CASCADE,
    name        VARCHAR(255) NOT NULL,

    -- 规则类型与配置
    rule_type   VARCHAR(50) NOT NULL,  -- consecutive_failure, latency_threshold, sla_breach
    config      JSONB NOT NULL,
    -- consecutive_failure: {"threshold": 3}
    -- latency_threshold:   {"max_ms": 500, "window": "5m"}
    -- sla_breach:          {"min_availability": 99.9, "window": "24h"}

    -- 通知配置
    notify_channels JSONB NOT NULL DEFAULT '[]',
    -- [{"type": "webhook", "url": "..."}, {"type": "slack", "channel": "#ops"}]

    -- 冷却期（避免告警风暴）
    cooldown    INTERVAL NOT NULL DEFAULT '5m',

    is_enabled  BOOLEAN NOT NULL DEFAULT true,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

#### incidents 表

```sql
CREATE TABLE incidents (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    service_id  UUID NOT NULL REFERENCES services(id),
    alert_rule_id UUID REFERENCES alert_rules(id),

    title       VARCHAR(500) NOT NULL,
    status      VARCHAR(20) NOT NULL DEFAULT 'open', -- open, acknowledged, resolved
    severity    VARCHAR(20) NOT NULL DEFAULT 'warning', -- critical, warning, info

    started_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    acknowledged_at TIMESTAMPTZ,
    resolved_at TIMESTAMPTZ,

    -- 事件详情（时间线条目）
    notes       JSONB DEFAULT '[]',
    -- [{"timestamp": "...", "author": "system", "content": "Service went down"}]

    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_incidents_service ON incidents(service_id);
CREATE INDEX idx_incidents_status ON incidents(status) WHERE status != 'resolved';
```

#### users / teams 表

```sql
CREATE TABLE teams (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name        VARCHAR(255) NOT NULL UNIQUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE users (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email       VARCHAR(255) NOT NULL UNIQUE,
    name        VARCHAR(255) NOT NULL,
    password_hash VARCHAR(255) NOT NULL,
    role        VARCHAR(20) NOT NULL DEFAULT 'viewer', -- admin, editor, viewer
    team_id     UUID REFERENCES teams(id),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

### 4.2 TimescaleDB — 时序指标数据

```sql
-- 探测结果时序表
CREATE TABLE probe_results (
    time        TIMESTAMPTZ NOT NULL,
    service_id  UUID NOT NULL,
    probe_type  VARCHAR(20) NOT NULL,

    success     BOOLEAN NOT NULL,
    status_code INT,
    latency_ms  DOUBLE PRECISION,
    error_msg   TEXT,

    metadata    JSONB DEFAULT '{}'
);

-- 转为 TimescaleDB 超级表，按时间自动分区
SELECT create_hypertable('probe_results', 'time');

-- 时间 + 服务 联合索引（高频查询优化）
CREATE INDEX idx_probe_results_service_time
    ON probe_results(service_id, time DESC);

-- === 连续聚合视图（自动降采样） ===

-- 5 分钟聚合：用于实时仪表盘
CREATE MATERIALIZED VIEW probe_results_5m
WITH (timescaledb.continuous) AS
SELECT
    time_bucket('5 minutes', time) AS bucket,
    service_id,
    COUNT(*) AS total_probes,
    COUNT(*) FILTER (WHERE success) AS success_count,
    ROUND(100.0 * COUNT(*) FILTER (WHERE success) / COUNT(*), 2) AS availability_pct,
    AVG(latency_ms) AS avg_latency_ms,
    PERCENTILE_CONT(0.95) WITHIN GROUP (ORDER BY latency_ms) AS p95_latency_ms,
    PERCENTILE_CONT(0.99) WITHIN GROUP (ORDER BY latency_ms) AS p99_latency_ms,
    MIN(latency_ms) AS min_latency_ms,
    MAX(latency_ms) AS max_latency_ms
FROM probe_results
GROUP BY bucket, service_id
WITH NO DATA;

-- 1 小时聚合：用于趋势图和 SLA 计算
CREATE MATERIALIZED VIEW probe_results_1h
WITH (timescaledb.continuous) AS
SELECT
    time_bucket('1 hour', time) AS bucket,
    service_id,
    COUNT(*) AS total_probes,
    COUNT(*) FILTER (WHERE success) AS success_count,
    ROUND(100.0 * COUNT(*) FILTER (WHERE success) / COUNT(*), 2) AS availability_pct,
    AVG(latency_ms) AS avg_latency_ms,
    PERCENTILE_CONT(0.95) WITHIN GROUP (ORDER BY latency_ms) AS p95_latency_ms
FROM probe_results
GROUP BY bucket, service_id
WITH NO DATA;

-- 自动刷新策略
SELECT add_continuous_aggregate_policy('probe_results_5m',
    start_offset => INTERVAL '1 hour',
    end_offset   => INTERVAL '5 minutes',
    schedule_interval => INTERVAL '5 minutes');

SELECT add_continuous_aggregate_policy('probe_results_1h',
    start_offset => INTERVAL '3 hours',
    end_offset   => INTERVAL '1 hour',
    schedule_interval => INTERVAL '1 hour');

-- 数据保留策略：原始数据保留 30 天，聚合数据保留 1 年
SELECT add_retention_policy('probe_results', INTERVAL '30 days');
SELECT add_retention_policy('probe_results_5m', INTERVAL '365 days');
SELECT add_retention_policy('probe_results_1h', INTERVAL '730 days');
```

### 4.3 被动上报数据表

```sql
-- 心跳数据
CREATE TABLE heartbeats (
    time        TIMESTAMPTZ NOT NULL,
    service_id  UUID NOT NULL,
    agent_id    VARCHAR(255),       -- 上报 Agent 标识
    status      VARCHAR(20) NOT NULL, -- healthy, degraded, unhealthy
    metrics     JSONB DEFAULT '{}', -- 自定义指标
    metadata    JSONB DEFAULT '{}'
);

SELECT create_hypertable('heartbeats', 'time');
CREATE INDEX idx_heartbeats_service ON heartbeats(service_id, time DESC);
```

---

## 5. API 设计

### 5.1 RESTful API

#### 认证

| Method | Path | Description |
|--------|------|-------------|
| POST | `/api/v1/auth/register` | 用户注册 |
| POST | `/api/v1/auth/login` | 登录获取 JWT |
| POST | `/api/v1/auth/refresh` | 刷新 Token |

#### 服务管理

| Method | Path | Description |
|--------|------|-------------|
| GET | `/api/v1/services` | 列表（支持过滤、分页） |
| POST | `/api/v1/services` | 创建监控服务 |
| GET | `/api/v1/services/:id` | 服务详情 |
| PUT | `/api/v1/services/:id` | 更新配置 |
| DELETE | `/api/v1/services/:id` | 删除服务 |
| POST | `/api/v1/services/:id/pause` | 暂停探测 |
| POST | `/api/v1/services/:id/resume` | 恢复探测 |

#### 指标查询

| Method | Path | Description |
|--------|------|-------------|
| GET | `/api/v1/services/:id/metrics` | 查询指标（支持时间范围、粒度） |
| GET | `/api/v1/services/:id/uptime` | 可用率统计 |
| GET | `/api/v1/services/:id/latency` | 延迟统计（avg, p95, p99） |
| GET | `/api/v1/dashboard/overview` | 全局总览数据 |

#### 告警管理

| Method | Path | Description |
|--------|------|-------------|
| GET | `/api/v1/alerts` | 告警规则列表 |
| POST | `/api/v1/alerts` | 创建告警规则 |
| PUT | `/api/v1/alerts/:id` | 更新规则 |
| DELETE | `/api/v1/alerts/:id` | 删除规则 |

#### 事件管理

| Method | Path | Description |
|--------|------|-------------|
| GET | `/api/v1/incidents` | 事件列表 |
| GET | `/api/v1/incidents/:id` | 事件详情 |
| POST | `/api/v1/incidents/:id/acknowledge` | 确认事件 |
| POST | `/api/v1/incidents/:id/resolve` | 解决事件 |
| POST | `/api/v1/incidents/:id/notes` | 添加事件备注 |

#### 数据上报（被动接收）

| Method | Path | Description |
|--------|------|-------------|
| POST | `/api/v1/ingest/heartbeat` | 心跳上报 |
| POST | `/api/v1/ingest/metrics` | 指标上报 |

### 5.2 WebSocket API

```
ws://host/api/v1/ws
```

**事件推送**：

```json
// 服务状态变更
{"type": "service.status_changed", "data": {"service_id": "...", "status": "down"}}

// 新告警触发
{"type": "alert.triggered", "data": {"alert_id": "...", "service_id": "..."}}

// 实时探测结果（订阅特定服务时）
{"type": "probe.result", "data": {"service_id": "...", "latency_ms": 42, "success": true}}
```

### 5.3 请求/响应示例

#### 创建监控服务

```http
POST /api/v1/services
Content-Type: application/json

{
    "name": "Production API",
    "description": "Main production API endpoint",
    "probe_type": "http",
    "target_url": "https://api.example.com/health",
    "probe_interval": "30s",
    "timeout": "10s",
    "http_config": {
        "method": "GET",
        "expected_status": 200,
        "headers": {
            "Authorization": "Bearer monitoring-token"
        }
    },
    "group_name": "production",
    "tags": ["critical", "api"]
}
```

#### 查询指标

```http
GET /api/v1/services/550e8400-.../metrics?from=2026-02-05T00:00:00Z&to=2026-02-06T00:00:00Z&granularity=5m
```

```json
{
    "service_id": "550e8400-...",
    "from": "2026-02-05T00:00:00Z",
    "to": "2026-02-06T00:00:00Z",
    "granularity": "5m",
    "data_points": [
        {
            "time": "2026-02-05T00:00:00Z",
            "availability_pct": 100.0,
            "avg_latency_ms": 42.5,
            "p95_latency_ms": 85.2,
            "p99_latency_ms": 120.1,
            "total_probes": 10,
            "success_count": 10
        }
    ]
}
```

---

## 6. 前端方案概要

### 6.1 页面结构

```
/                       → Dashboard 总览
/services               → 服务列表
/services/:id           → 服务详情（指标图表、探测历史）
/services/new           → 新建服务
/incidents              → 事件列表
/incidents/:id          → 事件详情（时间线）
/alerts                 → 告警规则管理
/settings               → 系统设置
/login                  → 登录
```

### 6.2 Dashboard 总览

```
┌──────────────────────────────────────────────────────────┐
│  SAM Dashboard                              [user] [⚙]  │
├──────────────────────────────────────────────────────────┤
│                                                          │
│  ┌──────┐  ┌──────┐  ┌──────┐  ┌──────────────────────┐│
│  │  12  │  │  10  │  │   1  │  │   1                  ││
│  │  UP  │  │ 100% │  │ DOWN │  │  INCIDENT            ││
│  └──────┘  └──────┘  └──────┘  └──────────────────────┘│
│                                                          │
│  Services Status                      Active Incidents   │
│  ┌──────────────────────────┐  ┌───────────────────────┐│
│  │ ● Production API   UP    │  │ ⚠ DB Replica Lag     ││
│  │   42ms | 99.99% uptime   │  │   Started 15m ago    ││
│  │ ● Auth Service      UP   │  │                       ││
│  │   18ms | 100% uptime     │  │                       ││
│  │ ● Payment Gateway  DOWN  │  │                       ││
│  │   --- | 98.5% uptime     │  │                       ││
│  │ ● CDN Endpoint     UP    │  │                       ││
│  │   8ms  | 100% uptime     │  │                       ││
│  └──────────────────────────┘  └───────────────────────┘│
│                                                          │
│  Response Time (Last 24h)                                │
│  ┌──────────────────────────────────────────────────────┐│
│  │     ╱╲                                               ││
│  │    ╱  ╲     ╱╲                                       ││
│  │───╱────╲───╱──╲──────────────────────────────────────││
│  │  ╱      ╲ ╱    ╲                                     ││
│  │ ╱        ╳      ╲───────────────────────────         ││
│  └──────────────────────────────────────────────────────┘│
└──────────────────────────────────────────────────────────┘
```

### 6.3 技术选型

| 方面 | 选型 | 说明 |
|------|------|------|
| 路由 | React Router v6 | 标准 SPA 路由 |
| 状态管理 | TanStack Query + Zustand | 服务端状态 + 轻量客户端状态 |
| 图表 | Recharts | 基于 React 的图表库，适合时序数据 |
| 表格 | TanStack Table | 可排序、过滤、分页 |
| 表单 | React Hook Form + Zod | 表单管理 + 类型安全校验 |
| HTTP | Axios | HTTP 客户端 |
| WebSocket | 原生 + 自定义 Hook | 实时数据推送 |
| 图标 | Lucide React | 轻量图标库 |

### 6.4 前端目录结构

```
frontend/
├── src/
│   ├── api/                # API 客户端层
│   │   ├── client.ts       # Axios 实例配置
│   │   ├── services.ts     # 服务相关 API
│   │   ├── metrics.ts      # 指标相关 API
│   │   ├── alerts.ts       # 告警相关 API
│   │   └── auth.ts         # 认证相关 API
│   ├── components/         # 可复用组件
│   │   ├── ui/             # 基础 UI 组件（Button, Card, Modal...）
│   │   ├── charts/         # 图表组件
│   │   ├── layout/         # 布局组件
│   │   └── service/        # 服务业务组件
│   ├── hooks/              # 自定义 Hooks
│   │   ├── useServices.ts
│   │   ├── useMetrics.ts
│   │   └── useWebSocket.ts
│   ├── pages/              # 页面组件
│   │   ├── Dashboard.tsx
│   │   ├── Services.tsx
│   │   ├── ServiceDetail.tsx
│   │   ├── Incidents.tsx
│   │   └── Alerts.tsx
│   ├── stores/             # Zustand stores
│   │   └── appStore.ts
│   ├── types/              # TypeScript 类型
│   │   └── index.ts
│   └── utils/              # 工具函数
│       └── format.ts
├── tailwind.config.js
└── package.json
```

---

## 7. 部署与运维

### 7.1 容器化部署

```yaml
# docker-compose.yml
services:
  sam-api:
    build: ./backend
    ports:
      - "8080:8080"
    environment:
      - DATABASE_URL=postgres://sam:password@postgres:5432/sam
      - REDIS_URL=redis://redis:6379
    depends_on:
      - postgres
      - redis

  sam-frontend:
    build: ./frontend
    ports:
      - "3000:80"

  postgres:
    image: timescale/timescaledb:latest-pg16
    volumes:
      - pgdata:/var/lib/postgresql/data
    environment:
      - POSTGRES_DB=sam
      - POSTGRES_USER=sam
      - POSTGRES_PASSWORD=password

  redis:
    image: redis:7-alpine
    volumes:
      - redisdata:/data

volumes:
  pgdata:
  redisdata:
```

### 7.2 可观测性

系统自身也需要暴露指标：

```
# Prometheus Metrics
sam_probe_total{type="http",status="success"}     # 探测总数
sam_probe_latency_seconds{type="http",quantile="0.95"}  # 探测延迟分布
sam_probe_queue_length                             # 队列长度
sam_active_workers                                 # 活跃 Worker 数
sam_event_bus_published_total{type="probe.completed"} # 事件发布总数
sam_ingest_batch_size                              # 批量写入大小
```

### 7.3 配置管理

```yaml
# config.yaml
server:
  port: 8080
  read_timeout: 30s
  write_timeout: 30s

database:
  url: postgres://sam:password@localhost:5432/sam
  max_open_conns: 25
  max_idle_conns: 5

timescale:
  url: postgres://sam:password@localhost:5432/sam
  # TimescaleDB 共享 PostgreSQL 实例，通过扩展启用

redis:
  url: redis://localhost:6379
  pool_size: 10

probe:
  worker_count: 50        # 并发 Worker 数
  queue_size: 1000        # 任务队列大小
  default_timeout: 10s    # 默认超时
  default_interval: 30s   # 默认探测间隔

ingest:
  batch_size: 100         # 批量写入大小
  flush_interval: 5s      # 刷新间隔

alert:
  evaluation_interval: 10s # 规则评估间隔
  default_cooldown: 5m     # 默认告警冷却

auth:
  jwt_secret: ${JWT_SECRET}
  token_expiry: 24h
  refresh_expiry: 168h     # 7 days
```

---

## 8. 开发阶段划分

### Phase 1: 基础框架 (Day 1-2)

- [ ] 项目初始化（Go module、React 项目、Docker Compose）
- [ ] 数据库 Schema 和迁移
- [ ] 基础 API 框架（路由、中间件、错误处理）
- [ ] 用户认证（注册、登录、JWT）
- [ ] 服务 CRUD API

### Phase 2: 探测引擎 (Day 3-4)

- [ ] Probe Engine 核心（调度器、Worker Pool）
- [ ] HTTP Prober 实现
- [ ] TCP Prober 实现
- [ ] 探测结果写入 TimescaleDB
- [ ] 实时状态追踪（Redis）

### Phase 3: 告警与通知 (Day 5)

- [ ] Alert Engine（规则评估）
- [ ] 告警状态机
- [ ] Webhook 通知器
- [ ] Incident 管理 API

### Phase 4: 前端仪表盘 (Day 6-7)

- [ ] Dashboard 总览页
- [ ] 服务列表 / 详情页
- [ ] 指标图表（延迟、可用率）
- [ ] 告警规则管理页面
- [ ] 事件管理页面

### Phase 5: 高级功能 (Day 8-9)

- [ ] 被动数据接收管道（Ingest Pipeline）
- [ ] WebSocket 实时推送
- [ ] ICMP / DNS 探测器
- [ ] 连续聚合视图与 SLA 报表
- [ ] 数据保留策略

### Phase 6: 打磨与部署 (Day 10)

- [ ] Prometheus 指标暴露
- [ ] Docker 多阶段构建优化
- [ ] 集成测试
- [ ] 文档完善

---

## 9. 亮点设计总结

| 领域 | 亮点 | 展示能力 |
|------|------|----------|
| Go 并发 | Worker Pool + Channel 管道 | goroutine 编排、背压控制 |
| 架构设计 | 事件驱动 + 可插拔接口 | 松耦合、可扩展 |
| 生命周期 | errgroup + 优雅关闭 | 生产级可靠性 |
| 数据建模 | TimescaleDB 连续聚合 + 数据保留 | 时序数据处理经验 |
| API 设计 | RESTful + WebSocket 实时推送 | 全面的接口设计 |
| 告警系统 | 状态机 + 冷却期 + 多渠道 | 运维场景理解 |
| 批量处理 | Ingest Pipeline 缓冲聚合 | 高吞吐数据管道 |
| 可观测性 | 系统自身暴露 Prometheus 指标 | DevOps 思维 |
