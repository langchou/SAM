# SAM — Service Availability Monitor

<p align="center">
  <strong>轻量级服务可用性监控平台</strong><br>
  主动探测 · 实时告警 · 可视化面板
</p>

<p align="center">
  <img src="https://img.shields.io/badge/Go-1.24-00ADD8?logo=go" alt="Go">
  <img src="https://img.shields.io/badge/React-18-61DAFB?logo=react" alt="React">
  <img src="https://img.shields.io/badge/PostgreSQL-16-4169E1?logo=postgresql" alt="PostgreSQL">
  <img src="https://img.shields.io/badge/TimescaleDB-latest-FDB515?logo=timescale" alt="TimescaleDB">
  <img src="https://img.shields.io/badge/Redis-7-DC382D?logo=redis" alt="Redis">
  <img src="https://img.shields.io/badge/License-MIT-green" alt="License">
</p>

---

## 功能特性

**探测引擎**
- 支持 HTTP / TCP / ICMP / DNS 四种探测协议
- Worker Pool 并发执行，默认 50 并发、30 秒间隔
- 服务增删改实时热更新，无需重启
- 被动心跳上报端点（Ingest API）

**告警系统**
- 三种规则类型：连续失败 / 延迟阈值 / SLA 违规
- 告警状态机：OK → FIRING → ACKNOWLEDGED → OK
- 通知渠道：Webhook / 钉钉 / 飞书（支持加签验证）
- 冷却期防止告警风暴，自动创建和关闭 Incident

**数据存储**
- TimescaleDB 时序存储，自动分区与数据保留
- Redis 实时状态缓存（服务状态 + 告警状态机）
- 启动自动执行数据库迁移

**前端面板**
- 中英文双语 i18n 支持，一键切换
- 服务卡片：实时状态、延迟、P95、可用率、60 点心跳图
- 告警规则管理（含通知渠道配置）
- Incident 全生命周期管理（确认 / 解决 / 添加备注）
- 深色主题，响应式布局

**运维特性**
- Prometheus 指标暴露（`/metrics`）
- WebSocket 实时事件推送
- JWT 认证（Access Token + Refresh Token）
- Docker 多架构构建（amd64 / arm64）
- GitHub Actions 自动发布 GHCR 镜像

---

## 架构概览

```
┌──────────────────────────────────────────────────────┐
│                Frontend (React + Tailwind)            │
│   Services · Alerts · Incidents · i18n (zh/en)       │
└──────────────────────┬───────────────────────────────┘
                       │ REST / WebSocket
┌──────────────────────┼───────────────────────────────┐
│               API Gateway (Go + Chi)                  │
│  Auth Middleware · CRUD Handlers · Ingest · WS Hub    │
└──────────────────────┼───────────────────────────────┘
                       │ Event Bus (Go channels)
       ┌───────────────┼───────────────┐
       │               │               │
┌──────▼──────┐ ┌──────▼──────┐ ┌──────▼──────┐
│ Probe Engine│ │Alert Engine │ │   Status    │
│ HTTP/TCP/   │ │ Rules +     │ │  Tracker    │
│ ICMP/DNS    │ │ Notifiers   │ │  (Redis)    │
└──────┬──────┘ └──────┬──────┘ └─────────────┘
       │               │
┌──────▼───────────────▼───────────────────────┐
│              Storage Layer                    │
│  PostgreSQL · TimescaleDB · Redis            │
└──────────────────────────────────────────────┘
```

---

## 技术栈

| 层级 | 技术 | 说明 |
|------|------|------|
| 后端 | Go 1.24, Chi, pgx, squirrel | API 服务 + 探测引擎 |
| 前端 | React 18, TypeScript, Tailwind CSS | SPA 暗色主题 |
| 数据库 | PostgreSQL 16 + TimescaleDB | 业务数据 + 时序指标 |
| 缓存 | Redis 7 | 实时状态 + 告警状态机 |
| 部署 | Docker, GitHub Actions, GHCR | 多架构镜像 |

---

## 快速开始

### Docker Compose 部署

```bash
# 克隆仓库
git clone https://github.com/langchou/SAM.git
cd SAM

# 使用预构建镜像启动（推荐）
SAM_VERSION=0.1.0 docker compose up -d

# 或从源码构建启动
docker compose up -d --build
```

服务启动后：
- **前端面板**：http://localhost:3000
- **后端 API**：http://localhost:8080
- **Prometheus 指标**：http://localhost:8080/metrics

### 环境变量

| 变量 | 默认值 | 说明 |
|------|--------|------|
| `SAM_VERSION` | `latest` | Docker 镜像版本 |
| `SAM_DB_PASSWORD` | `password` | PostgreSQL 密码 |
| `SAM_JWT_SECRET` | `change-me-in-production` | JWT 签名密钥 |
| `SAM_INGEST_API_KEY` | `changeme` | 被动上报 API Key |

---

## 本地开发

### 前置依赖

- Go 1.24+
- Node.js 22+
- PostgreSQL 16（TimescaleDB 扩展）
- Redis 7

### 后端

```bash
cd backend

# 安装依赖
go mod download

# 启动基础设施（仅数据库和 Redis）
docker compose up -d postgres redis

# 运行后端（自动执行数据库迁移）
go run ./cmd/sam

# 运行测试
go test ./...
```

### 前端

```bash
cd frontend

# 安装依赖
npm ci

# 启动开发服务器（HMR 热更新）
npm run dev

# 构建生产版本
npm run build
```

---

## 配置说明

后端配置通过 `backend/config.yaml` 或环境变量（`SAM_` 前缀）：

```yaml
server:
  port: 8080

probe:
  worker_count: 50          # 探测并发数
  default_timeout: 10s      # 默认超时
  default_interval: 30s     # 默认探测间隔

alert:
  evaluation_interval: 10s  # 规则评估间隔
  default_cooldown: 5m      # 告警冷却期

retention:
  enabled: true
  period: 720h              # 数据保留 30 天
  interval: 24h             # 清理检查间隔
```

---

## API 概览

### 认证

| 方法 | 路径 | 说明 |
|------|------|------|
| POST | `/api/v1/auth/register` | 注册 |
| POST | `/api/v1/auth/login` | 登录，返回 JWT |
| POST | `/api/v1/auth/refresh` | 刷新 Token |

### 服务管理

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/api/v1/services` | 服务列表（分页） |
| POST | `/api/v1/services` | 创建服务 |
| GET | `/api/v1/services/:id` | 服务详情 |
| PUT | `/api/v1/services/:id` | 更新服务 |
| DELETE | `/api/v1/services/:id` | 删除服务 |

### 指标查询

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/api/v1/services/:id/metrics` | 时序指标 |
| GET | `/api/v1/services/:id/uptime` | 可用率统计 |
| GET | `/api/v1/dashboard/overview` | 全局总览 |

### 告警规则

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/api/v1/services/:id/alerts` | 规则列表 |
| POST | `/api/v1/services/:id/alerts` | 创建规则 |
| PUT | `/api/v1/alerts/:id` | 更新规则 |
| DELETE | `/api/v1/alerts/:id` | 删除规则 |

### Incident 管理

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/api/v1/incidents` | Incident 列表 |
| POST | `/api/v1/incidents/:id/acknowledge` | 确认 |
| POST | `/api/v1/incidents/:id/resolve` | 解决 |
| POST | `/api/v1/incidents/:id/notes` | 添加备注 |

### 被动上报

| 方法 | 路径 | 说明 |
|------|------|------|
| POST | `/api/v1/ingest/heartbeat` | 心跳上报 |
| POST | `/api/v1/ingest/metrics` | 指标上报 |

### WebSocket

```
ws://host/api/v1/ws?token=JWT_TOKEN
```

推送事件类型：`service.status_changed`、`alert.triggered`、`probe.result`

---

## 项目结构

```
SAM/
├── backend/
│   ├── cmd/sam/main.go              # 入口，依赖注入
│   ├── internal/
│   │   ├── domain/                  # 领域模型
│   │   ├── probe/                   # 探测引擎 (HTTP/TCP/ICMP/DNS)
│   │   ├── alert/                   # 告警引擎 + 状态机
│   │   ├── notify/                  # 通知器 (钉钉/飞书)
│   │   ├── status/                  # Redis 状态追踪
│   │   ├── event/                   # 事件总线
│   │   ├── api/                     # HTTP 路由 + 中间件
│   │   ├── storage/postgres/        # PostgreSQL 仓储
│   │   ├── storage/timescale/       # TimescaleDB 指标
│   │   ├── websocket/               # WebSocket Hub
│   │   ├── metrics/                 # Prometheus 指标
│   │   └── config/                  # 配置加载
│   ├── migrations/                  # SQL 迁移文件
│   └── Dockerfile
├── frontend/
│   ├── src/
│   │   ├── api/                     # API 客户端
│   │   ├── components/              # 组件 (ServiceCard, HeartbeatBar...)
│   │   ├── pages/                   # 页面 (Services, Alerts, Incidents...)
│   │   ├── hooks/                   # useApi, useAuth
│   │   └── i18n/                    # 国际化 (en, zh-CN)
│   ├── nginx.conf                   # 反向代理配置
│   └── Dockerfile
├── docker-compose.yml
└── .github/workflows/               # CI/CD
```

---

## Docker 镜像

镜像发布在 GitHub Container Registry：

```bash
# 后端
docker pull ghcr.io/langchou/sam-backend:0.1.0

# 前端
docker pull ghcr.io/langchou/sam-frontend:0.1.0
```

支持架构：`linux/amd64`、`linux/arm64`

打 tag 自动触发构建：

```bash
git tag v0.2.0
git push origin v0.2.0
```

---

## 通知渠道配置

### 钉钉机器人

1. 在钉钉群中添加自定义机器人，获取 Webhook URL
2. 如启用加签，将密钥填入 Secret 字段
3. 在告警规则中选择「钉钉」渠道，填入 URL 和密钥

### 飞书机器人

1. 在飞书群中添加自定义机器人，获取 Webhook URL
2. 如启用签名校验，将密钥填入 Secret 字段
3. 在告警规则中选择「飞书」渠道，填入 URL 和密钥

---

## License

MIT
