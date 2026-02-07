# SAM Development TODO

## Progress Tracker

### Phase 1: 项目初始化与基础框架 - DONE
- [x] Go Module & 项目结构
- [x] Docker Compose (PostgreSQL + TimescaleDB + Redis)
- [x] 配置管理 (YAML + env override)
- [x] 数据库迁移 (4组, 含 TimescaleDB 超级表)
- [x] 领域模型 (Service, User, Alert, Incident, Probe)
- [x] 存储层 (ServiceRepo, UserRepo)
- [x] API 框架 (chi router, middleware chain)
- [x] JWT 认证 (register, login, refresh)
- [x] Service CRUD API
- [x] 测试 (domain 98.8%, middleware 93.1%, config 83.3%)
- [x] 代码审查 (12项修复)

### Phase 2: 探测引擎核心 - DONE
- [x] Event Bus (Go channels, fan-out, non-blocking publish) — coverage 100%
- [x] Probe Engine 核心 (调度器, Worker Pool, graceful shutdown) — coverage 87.4%
- [x] HTTP Prober 实现 (GET/POST, custom headers, TLS, redirects)
- [x] TCP Prober 实现 (dial with timeout, port reachability)
- [x] 探测结果写入 TimescaleDB (batch writer, single write, query, aggregate)
- [x] 实时状态追踪 (Redis hash, state transitions, consecutive failures) — coverage 92.0%
- [x] Metrics Query API (metrics, uptime, latency, dashboard overview)
- [x] main.go 完整接线 (event bus → engine → writer → tracker → API)
- [x] 单元测试 (httptest, net.Listen, miniredis, mock repos)
- [x] 代码审查 (2项修复: interface{}→any, 移除未使用mutex)

### Phase 3: 告警与通知系统 - DONE
- [x] Alert Engine (consecutive_failure, latency_threshold 规则评估) — coverage 82.4%
- [x] 告警状态机 (OK → FIRING → ACKNOWLEDGED → OK, Redis持久化)
- [x] Webhook 通知器 (POST JSON, 指数退避重试3次)
- [x] NotifierRegistry 多通道分发
- [x] Alert Rule CRUD API (POST/GET/PUT/DELETE)
- [x] Incident 生命周期 API (list/get/ack/resolve/notes)
- [x] 自动 Incident 创建/解析 (alert fire → open, resolve → resolved)
- [x] AlertRuleRepository + IncidentRepository (PostgreSQL, squirrel)
- [x] Mock repos (MockAlertRuleRepository, MockIncidentRepository)
- [x] main.go 完整接线 (alert engine → state machine → notifier → API)
- [x] 代码审查 (1项修复: errors.Is() for http.ErrServerClosed)

### Phase 4: 前端仪表盘 - DONE
- [x] React 18 + TypeScript + Tailwind CSS v4 + Vite 项目初始化
- [x] API 客户端层 (Axios, JWT拦截器, 7个模块: auth/services/metrics/alerts/incidents)
- [x] 认证流程 (useAuth Context, JWT payload解析, ProtectedRoute)
- [x] Dashboard 总览页 (状态计数, 饼图, 最近事件)
- [x] 服务列表页 (搜索, 状态筛选, 分页)
- [x] 服务详情页 (延迟折线图 Recharts, 可用率/延迟指标卡片, 告警规则)
- [x] 告警规则管理 (CRUD, 启用/禁用, 创建弹窗)
- [x] 事件管理 (列表/筛选/分页, 确认/解决, 笔记时间线)
- [x] 登录/注册页面 (表单验证, 错误显示)
- [x] 共享组件 (Layout, Sidebar, StatusBadge, MetricCard, DataTable, Modal)
- [x] 代码审查 (3项修复: JWT base64url解码, 2处未处理Promise rejection)

### Phase 5: 高级功能 - DONE
- [x] Ingest Pipeline (POST /api/v1/ingest, X-API-Key认证, constant-time比较, body size limit)
- [x] WebSocket 实时推送 (Hub模式, JWT认证, 7种事件订阅, ping/pong心跳)
- [x] ICMP Prober (golang.org/x/net/icmp, macOS udp4, 丢包率/延迟统计)
- [x] DNS Prober (net.Resolver, A/AAAA/CNAME/MX, 自定义DNS服务器, 预期结果验证)
- [x] 数据保留策略 (RetentionManager, TimescaleDB drop_chunks(), 可配置周期)
- [x] 新事件类型 (alert.fired/resolved, incident.created/resolved, metrics.ingested)
- [x] main.go 完整接线 (新Prober注册, WS Hub, Retention, errgroup生命周期)
- [x] 代码审查 (4项修复: API key timing attack, body size limit, SQL注入防御, time.After资源泄漏)

### Phase 6: 打磨与部署 - DONE
- [x] Prometheus 指标暴露 (7个指标: probes_total, http_requests_total, probe_latency, http_duration, services_total, ws_connections, alerts_firing)
- [x] HTTP 指标中间件 (自动instrument, UUID路径归一化防label爆炸)
- [x] Docker 多阶段构建 (Go → distroless, Node → nginx:alpine)
- [x] docker-compose 全栈编排 (backend + frontend + postgres + redis)
- [x] Nginx SPA路由 + API反向代理 + WebSocket升级 + /metrics内网限制
- [x] /healthz 健康检查端点
- [x] 集成测试 (//go:build integration, 服务生命周期/认证流程/Ingest管道)
- [x] 代码审查 (3项修复: 2处response body泄漏, nginx /metrics公开暴露)

## Code Review Notes (Phase 1)
- CORS AllowedOrigins 需在生产环境收紧
- Rate limiting middleware 尚未实现
- URL 验证可更严格 (scheme check)
- HTTPConfig 内容未做深度校验
- 数据库缺少 updated_at 自动触发器
