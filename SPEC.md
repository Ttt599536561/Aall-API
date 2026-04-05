# Aall-API 需求规格说明书

## 1. 项目背景

本项目旨在开发一个精简版的 LLM API 聚合与分发平台，参考 [QuantumNous/new-api](https://github.com/QuantumNous/new-api) 的核心逻辑，但剔除冗余功能，追求代码整洁与高性能，采用现代化技术栈从零构建。

**目标用户**：个人 / 小团队自用
**界面语言**：仅中文

---

## 2. 核心功能需求

### 2.1 协议转换与中继（Core Engine）

- **统一接口（双格式输出）**：
  - **OpenAI 兼容格式**：`POST /v1/chat/completions` — 所有提供商的请求/响应统一转换为 OpenAI Chat Completions 格式
  - **Claude 原生格式**：`POST /v1/messages` — 保留 Anthropic Messages API 原生格式
  - **Embeddings 接口**：`POST /v1/embeddings` — 文本嵌入
- **Streaming SSE**：所有接口支持流式输出，严格遵循 OpenAI 的 `data: {...}\n\n` 格式
- **请求路由**：根据模型名自动路由到对应提供商

### 2.2 模型提供商（8 家）

| 提供商 | API 格式 | 备注 |
|--------|----------|------|
| OpenAI | 原生 | GPT 系列，基准格式 |
| Anthropic | Messages API | Claude 系列 |
| Google Gemini | Generative Language API | Gemini 系列 |
| DeepSeek | OpenAI 兼容 | DeepSeek 系列 |
| GLM（智谱） | 自有格式 | GLM 系列 |
| 通义千问（Qwen） | OpenAI 兼容 | Qwen 系列 |
| KIMI（月之暗面） | OpenAI 兼容 | Moonshot 系列 |
| MiniMax | 自有格式 | MiniMax 系列 |

### 2.3 渠道管理（Channel）

- 每个渠道可配置：名称、提供商类型、API Key、Endpoint（Base URL）、支持的模型列表
- **多 Key 轮询**（Round Robin）：同一提供商可配多个 Key，按轮询策略分发
- **权重分配**（Weighted Routing）：支持按权重比例分配请求
- 渠道启用/禁用开关
- 渠道列表、创建、更新、删除

### 2.4 API Token 管理

- 用户可创建多个 API Token
- Token 绑定可用模型范围
- Token 独立额度限制
- Token 有效期设置
- Token 创建/列表/删除/禁用
- Token 使用 SHA-256 哈希存储，创建时仅展示一次明文

### 2.5 用户与认证系统

- **注册/登录**：仅邮箱 + 密码（不支持第三方登录）
- **角色**：管理员 / 普通用户 两种角色
- **JWT 认证**：Bearer Token 方式
- **管理员功能**：用户列表、编辑用户、禁用用户、调整角色和额度
- **个人信息**：修改密码、查看额度和消费记录

### 2.6 计费系统（无在线支付）

- **按 Token 消耗量计费**：记录每次 API 调用的 prompt_tokens 和 completion_tokens
- **模型倍率配置**：不同模型不同单价（如 GPT-4 倍率高于 GPT-3.5）
- **用户余额管理**：Quota 形式管理余额
- **管理员手动充值/扣费**：后台调整用户额度，记录流水
- **兑换码**：管理员批量生成兑换码，用户输入代码自主充值
- **消费记录查询**：按时间、模型、Token 维度查询
- **余额不足拒绝请求**：调用 API 时如余额不足，返回 402 错误
- **不做在线支付**：不接入支付宝、微信、Stripe 等任何支付渠道

### 2.7 数据分析 Dashboard

- **数据概览卡片**：总调用次数、总 Token 消耗、总花费、活跃 Token 数
- **用量趋势图**：按日/周/月的调用次数和 Token 消耗趋势（折线图/柱状图）
- **模型调用分布**：各模型的调用占比（饼图）
- **渠道使用占比**：各渠道的请求量分布
- **请求成功率**：成功 vs 失败的比例
- **管理员视图**：全局数据总览
- **用户视图**：个人使用数据

### 2.8 前端站点

- **Landing Page**：项目介绍、功能特性展示、快速开始引导
- **用户后台**：Dashboard、Token 管理、消费记录、个人设置
- **管理后台**：渠道管理、用户管理、兑换码管理、系统设置、数据总览

---

## 3. 用户故事

- **作为用户**，我希望注册后能生成自己的 API Key，并在各种 AI 工具中使用统一入口。
- **作为用户**，我希望通过输入管理员发放的兑换码，快速补充账户额度。
- **作为用户**，我希望在 Dashboard 看到自己的用量趋势和花费明细。
- **作为管理员**，我希望监控全局使用情况，管理渠道健康状态，手动调整用户额度。
- **作为开发者**，我希望系统架构足够简单，未来能快速接入新的模型提供商。

---

## 4. 技术决策

### 4.1 后端

- **语言/框架**：Go 1.24 + Gin
- **ORM**：GORM
- **数据库**：PostgreSQL（主选）/ MySQL（备选）
- **缓存**：Redis（可选，用于限流和会话）
- **架构**：模块化设计，协议中转逻辑与业务逻辑解耦

### 4.2 前端

- **技术栈**：React 19 + TypeScript + Vite
- **样式/UI**：Tailwind CSS + shadcn/ui 风格自定义组件
- **图表**：Recharts
- **结构**：Landing Page + 用户后台 + 管理后台

### 4.3 部署

- **容器化**：Docker + docker-compose 一键部署
- **服务组成**：Go API + React 静态文件 + PostgreSQL + Redis + Nginx

---

## 5. 明确不做的功能

- ❌ Midjourney / Suno / TTS / STT / 视频生成代理
- ❌ 实时对话 API（Realtime API）
- ❌ Gemini 格式输出（仅保留 Gemini 作为上游提供商）
- ❌ 多语言支持（仅中文）
- ❌ 第三方登录（OIDC、Discord、LinuxDO、Telegram）
- ❌ 在线支付（EPay、Stripe、支付宝、微信）
- ❌ SQLite 支持
- ❌ 非选定提供商（Azure OpenAI、百度文心、讯飞等）
- ❌ Token 分组管理
- ❌ Pyroscope 性能分析集成
- ❌ 缓存计费

---

## 6. 开发原则

- **从零开始**：不使用 new-api 的现成代码库，仅参考其协议处理逻辑
- **简洁至上**：不添加非必要的配置项，保持系统轻量
- **安全防范**：严格校验请求头，API Key 哈希存储，上游 Key 不暴露给用户
- **六道关卡**：所有模块开发必须遵循 CLAUDE.md 中定义的强制开发流程
