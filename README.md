# Aall API

基于 [SPEC.md](./SPEC.md) 搭建的前后端分离项目骨架，一个面向多模型 API 聚合与分发的精简平台，设计目标参考 `new-api`，但从零重建目录、配置与模块边界。

## 技术栈

- 后端：Go + Gin + GORM
- 数据库：PostgreSQL / MySQL
- 前端：React + Vite + Tailwind CSS
- UI 约定：shadcn 风格组件组织
- 部署：Dockerfile + Docker Compose

## 目录结构

```text
.
├─ server/                    # Go API 服务
│  ├─ cmd/api/                # 入口
│  └─ internal/
│     ├─ app/                 # 启动与 bootstrap admin
│     ├─ config/              # 环境变量配置
│     ├─ database/            # GORM 连接与迁移
│     ├─ middleware/          # JWT / API Key / 限流 / Request ID
│     ├─ model/               # 核心实体
│     ├─ modules/             # auth / tokens / channels / redeem / quota / dashboard / relay
│     ├─ routes/              # 路由装配
│     └─ security/            # JWT 与密码哈希
├─ web/                       # React 前端
│  ├─ src/app/                # 路由装配
│  ├─ src/components/         # layout / ui
│  ├─ src/pages/              # Landing Page / Dashboard
│  └─ tailwind.config.ts      # Tailwind 配置
├─ docker-compose.yml         # 本地一键启动
└─ SPEC.md                    # 原始需求规格
```

## 当前已搭好的内容

- 后端模块骨架：
  `auth`、`users`、`tokens`、`channels`、`redeem`、`quota`、`dashboard`、`relay`、`payments`
- 后端基础能力：
  JWT 登录鉴权、API Key 哈希存储、请求 ID、核心路径限流、数据库自动迁移、Bootstrap Admin
- 前端页面骨架：
  Landing Page、Dashboard、Tailwind 主题、基础 UI 组件、路由结构
- 部署文件：
  `server/Dockerfile`、`web/Dockerfile`、根目录 `docker-compose.yml`

## 本地开发

### 前端

```bash
cd web
cp .env.example .env
npm install
npm run dev
```

### 后端

```bash
cd server
cp .env.example .env
go mod tidy
go run ./cmd/api
```

## Docker 启动

```bash
docker compose up --build
```

默认端口：

- Web: `http://localhost:4173`
- API: `http://localhost:8080`
- PostgreSQL: `localhost:5432`

## 推荐的下一步

1. 在 `server/internal/modules/relay` 中接入真实的 provider adapter。
2. 把 `web/src/pages/dashboard/DashboardPage.tsx` 的 mock 数据替换成真实接口调用。
3. 在 `server/internal/modules/payments` 中补第三方支付 Hook。
