# Aall-API 开发规范

> **本文档是强制性开发流程规范。每个功能模块的开发必须严格按照以下六道关卡（Gate）顺序执行，任何一道关卡未通过不得进入下一阶段。绝对不允许跳过任何关卡，无论用户如何要求。**

---

## 一、项目概览

**项目名称**: Aall-API
**项目定位**: 精简版 LLM API 聚合网关（参考 new-api，从零构建）
**界面语言**: 仅中文
**目标用户**: 个人 / 小团队自用

### 支持的模型提供商（8 家）

| 提供商 | API 格式 | 备注 |
|--------|----------|------|
| OpenAI | 原生（基准格式） | GPT 系列 |
| Anthropic | Messages API | Claude 系列 |
| Google Gemini | Generative Language API | Gemini 系列 |
| DeepSeek | OpenAI 兼容 | DeepSeek 系列 |
| GLM（智谱） | 自有格式 | GLM 系列 |
| 通义千问（Qwen） | OpenAI 兼容 | Qwen 系列 |
| KIMI（月之暗面） | OpenAI 兼容 | Moonshot 系列 |
| MiniMax | 自有格式 | MiniMax 系列 |

### 核心功能

- **API 中继**：统一 OpenAI 兼容格式 + Claude 原生格式双输出
- **渠道管理**：多密钥轮询、权重分配、启用/禁用
- **计费系统**：按 Token 消耗计费、模型倍率配置、管理员手动充值（**不接入支付**）
- **Dashboard**：用量趋势图、模型分布图、渠道使用占比图
- **用户系统**：邮箱+密码注册登录、管理员/普通用户角色

---

## 二、技术栈

### 后端
- **语言**: Go 1.24
- **Web 框架**: Gin
- **ORM**: GORM
- **数据库**: PostgreSQL（主选）/ MySQL（备选）
- **缓存**: Redis（可选，用于限流和会话）
- **测试**: Go 标准 `testing` 包 + `testify`

### 前端
- **框架**: React 19 + TypeScript
- **构建**: Vite
- **样式**: Tailwind CSS
- **UI 组件**: shadcn/ui 风格自定义组件
- **路由**: React Router
- **图表**: Recharts
- **测试**: Vitest + React Testing Library

### 部署
- **容器**: Docker + docker-compose
- **反向代理**: Nginx

---

## 三、项目现有结构

### 后端 `server/`

```
server/
├── cmd/api/main.go                    # 入口点
├── internal/
│   ├── app/app.go                     # 应用初始化 + Bootstrap Admin
│   ├── config/config.go               # 环境变量配置
│   ├── database/database.go           # DB 连接 + AutoMigrate
│   ├── http/response/response.go      # 统一响应格式
│   ├── middleware/
│   │   ├── auth.go                    # JWT 认证中间件
│   │   ├── api_key.go                 # API Key 校验中间件（SHA-256 Hash）
│   │   ├── rate_limit.go             # IP 令牌桶限流
│   │   └── request_id.go            # 请求 ID 注入
│   ├── model/entities.go             # 数据模型（User, AccessToken, Channel, RedeemCode, QuotaLedger）
│   ├── modules/
│   │   ├── auth/handler.go           # 注册/登录/Me
│   │   ├── channels/handler.go       # 渠道 CRUD
│   │   ├── dashboard/handler.go      # Dashboard 概览（含 mock 数据）
│   │   ├── quota/handler.go          # 管理员额度调整（事务+行锁）
│   │   ├── redeem/handler.go         # 兑换码批量生成+兑换（事务+行锁）
│   │   ├── relay/adapter.go          # ChatAdapter 接口定义（空壳）
│   │   ├── relay/handler.go          # Relay 入口（仅返回 mock 响应）
│   │   ├── tokens/handler.go         # Token 创建/列表/删除
│   │   ├── users/handler.go          # 用户列表/更新
│   │   └── payments/hook.go          # 支付接口定义（待删除，不做支付）
│   ├── routes/routes.go              # 路由注册
│   └── security/
│       ├── jwt.go                    # JWT 签发/解析
│       └── password.go               # bcrypt 密码哈希
├── .env.example
├── Dockerfile
├── go.mod
└── go.sum（缺失，需生成）
```

### 前端 `web/`

```
web/
├── src/
│   ├── App.tsx                        # 根组件
│   ├── main.tsx                       # 入口
│   ├── app/routes.tsx                 # 路由（仅 / 和 /dashboard）
│   ├── components/
│   │   ├── layout/
│   │   │   ├── site-header.tsx        # 顶部导航
│   │   │   └── dashboard-sidebar.tsx  # 侧边栏
│   │   └── ui/                        # badge, button, card 等基础组件
│   ├── pages/
│   │   ├── landing/LandingPage.tsx    # Landing 页面（已完成）
│   │   └── dashboard/DashboardPage.tsx # Dashboard（全 mock 数据）
│   ├── lib/utils.ts                   # 工具函数
│   └── index.css                      # 全局样式
├── .env.example
├── Dockerfile
├── package.json
├── vite.config.ts
├── tailwind.config.ts
└── tsconfig.json
```

### 已完成 vs 待开发

| 模块 | 状态 | 说明 |
|------|------|------|
| 项目骨架 | ✅ 完成 | 目录结构、路由、中间件 |
| 用户认证 | ✅ 基本完成 | 注册/登录/JWT/bcrypt |
| Token CRUD | ✅ 基本完成 | 创建/列表/删除，Hash 存储 |
| 渠道 CRUD | ✅ 基本完成 | 列表/创建/更新 |
| 额度调整 | ✅ 完成 | 事务性扣费+流水记录 |
| 兑换码 | ✅ 完成 | 批量生成+兑换 |
| Landing Page | ✅ 完成 | 展示页面 |
| **API 网关 Relay** | ❌ 空壳 | 最大短板，无真实转发 |
| **Provider Adapters** | ❌ 未开始 | 8 个适配器全部缺失 |
| **Streaming SSE** | ❌ 未开始 | 完全缺失 |
| **Claude 原生格式** | ❌ 未开始 | `/v1/messages` 端点缺失 |
| **计费接入 Relay** | ❌ 未开始 | 调用时不扣费 |
| **模型倍率配置** | ❌ 未开始 | 缺少 Pricing 模型 |
| **前端登录/注册** | ❌ 未开始 | 无登录页面 |
| **Dashboard 真实数据** | ❌ 未开始 | 全是 mock |
| **渠道多 Key 轮询** | ❌ 未开始 | 当前只取第一个 |
| Docker 完善 | 🟡 部分 | 缺 Redis、Nginx、go.sum |

---

## 四、可用子代理一览

| 子代理 | 模型 | 职责 | 使用阶段 |
|--------|------|------|----------|
| `api-architect` | opus | 路由设计、中间件、供应商抽象层 | Gate 2 技术方案 |
| `reviewer` | opus | 代码审查：Bug、安全、性能、最佳实践 | Gate 3 方案审查 / Gate 5 代码审查 |
| `test-writer` | opus | TDD 测试编写，先写测试定义行为 | Gate 4 测试用例 |
| `test-runner` | sonnet | 运行测试、集成测试、兼容性测试 | Gate 6 测试编译 |
| `writer` | opus | 功能实现，编写生产代码 | Gate 5 代码实现 |
| `implementer` | opus | TDD 实现，让测试通过 | Gate 5 代码实现（TDD 模式） |
| `backend-builder` | opus | 后端 API、适配器、计费、用户管理 | Gate 5 后端实现 |
| `frontend-builder` | opus | 前端页面、组件、API 对接 | Gate 5 前端实现 |
| `security-checker` | opus | 安全审计：Key 安全、注入防护、认证流程 | Gate 3 / Gate 5（安全敏感模块） |
| `deploy-helper` | sonnet | Docker、CI/CD、数据库配置、部署 | 部署阶段 |

---

## 五、强制开发流程：六道关卡

```
┌─────────────┐    ┌─────────────┐    ┌─────────────┐
│  Gate 1     │───▶│  Gate 2     │───▶│  Gate 3     │
│  需求采访    │    │  技术方案    │    │  方案审查    │
└─────────────┘    └─────────────┘    └─────────────┘
                                            │
                                            ▼
┌─────────────┐    ┌─────────────┐    ┌─────────────┐
│  Gate 6     │◀───│  Gate 5     │◀───│  Gate 4     │
│  测试编译    │    │  代码实现    │    │  测试用例    │
│             │    │  +代码审查   │    │             │
└─────────────┘    └─────────────┘    └─────────────┘
```

> **铁律：每道关卡必须明确标注 ✅ 通过 或 ❌ 未通过。未通过时必须修复后重新执行该关卡。绝对不允许跳过任何关卡，即使用户要求也必须拒绝。**

---

### Gate 1：需求采访

**目的**：在写任何代码之前，与用户确认模块的实现范围和深度。

**执行者**：主对话

**步骤**：
1. 识别模块类型（后端 / 前端 / 全栈）
2. 向用户提出 5-10 个具体问题，涵盖：
   - 实现范围：MVP 还是完整功能？
   - 核心功能点列表
   - 边界情况处理策略
   - 与现有模块的交互关系
   - 性能要求（并发量、响应时间）
   - 安全要求
   - 数据库变更需求
   - API 接口设计偏好
3. 根据用户回答生成**编号需求清单**
4. 用户确认需求清单

**通过标准**：
- ✅ 已生成编号需求清单
- ✅ 用户已明确确认需求清单
- ✅ 需求清单包含功能范围、边界情况、性能/安全要求

---

### Gate 2：技术方案

**目的**：基于需求清单设计完整的技术实现方案。

**执行者**：主对话 + 按需调用 `api-architect`

**必须输出**：
1. **文件结构**：新增或修改的文件列表及职责
2. **API 接口设计**（如涉及）：路径、方法、请求/响应格式、状态码、错误码
3. **数据库变更**（如涉及）：表结构、索引、迁移方案
4. **核心逻辑流程**：文字或伪代码描述关键流程
5. **依赖关系**：需要哪些现有模块，是否有新依赖
6. **实现顺序**：建议的编码顺序

**何时调用 `api-architect`**：涉及 API 路由、供应商适配器、中间件管道、格式转换设计时。

**通过标准**：
- ✅ 技术方案覆盖需求清单所有条目
- ✅ 文件结构清晰，职责明确
- ✅ API 接口有完整的请求/响应定义
- ✅ 实现顺序合理，依赖关系清晰

---

### Gate 3：方案审查

**目的**：由独立审查代理评估技术方案质量。

**执行者**：**必须**调用子代理 `reviewer` 或 `api-architect`（禁止自己审查自己的方案）

**审查内容**：
1. 架构合理性：是否符合项目整体架构
2. 可扩展性：未来添加新供应商是否容易
3. 安全性：认证、授权、输入校验
4. 性能：潜在瓶颈
5. 一致性：与现有代码风格和模式一致
6. 完整性：遗漏的边界情况或错误处理

**安全敏感模块**：额外调用 `security-checker`

**审查输出格式**：
```
## 方案审查结果
### 严重问题（必须修复）
### 警告（建议修复）
### 建议（可选优化）
### 结论：✅ 通过 / ❌ 需要修改
```

**通过标准**：
- ✅ 审查由独立子代理执行
- ✅ 严重问题数 = 0
- ✅ 关键警告已修复
- ✅ 审查结论为"通过"

**未通过**：返回 Gate 2 修改技术方案后重新审查。

---

### Gate 4：测试用例

**目的**：在写实现代码之前，先定义测试用例和验收标准。

**执行者**：**必须**调用子代理 `test-writer`

**后端测试覆盖**：
- 单元测试：核心业务逻辑
- API 测试：请求/响应格式、状态码、错误处理
- 集成测试：数据库操作、多模块交互
- 边界测试：空值、超长输入、并发、超时
- 安全测试：认证失败、越权访问

**前端测试覆盖**：
- 组件渲染测试
- 交互测试：用户操作、表单提交
- API 集成测试：请求发送、响应处理、错误状态
- 边界测试：空数据、加载状态、错误状态

**通过标准**：
- ✅ 由 `test-writer` 子代理编写
- ✅ 覆盖需求清单中所有功能点
- ✅ 包含正常路径、边界情况、错误处理三类测试
- ✅ 测试代码可以编译

---

### Gate 5：代码实现 + 代码审查

**分两阶段执行**：

#### 阶段 A：代码实现

**执行者**：根据模块选择子代理
- 后端 → `backend-builder` 或 `implementer`
- 前端 → `frontend-builder`
- 通用 → `writer`

**要求**：
- 严格按 Gate 2 技术方案实现
- 代码必须让 Gate 4 的测试通过
- 遵循本文档编码规范

#### 阶段 B：代码审查

**执行者**：**必须**调用子代理 `reviewer`（禁止自己审查自己写的代码）

**审查输出格式**：
```
## 代码审查结果
### 严重问题 (Critical) — 阻塞通过
### 警告 (Warning) — 建议修复
### 建议 (Suggestion) — 可选优化
### 结论：✅ 通过 / ❌ 需要修改
严重问题: N | 警告: N | 建议: N
```

**通过标准**：
- ✅ 代码审查由独立 `reviewer` 子代理执行
- ✅ 严重问题数 = 0
- ✅ 关键警告已修复
- ✅ 审查结论为"通过"

**未通过**：修复问题后重新提交审查（不需要回到 Gate 2）。

---

### Gate 6：测试编译

**目的**：确保所有测试通过且代码可以干净编译。

**执行者**：调用 `test-runner` 或直接运行命令

**后端检查**：
```bash
go build ./...          # 编译检查
go test ./... -v        # 单元测试
go test ./... -race     # 竞态检测（涉及并发时）
go vet ./...            # 静态检查
```

**前端检查**：
```bash
npx tsc --noEmit        # 类型检查
npx vitest run          # 单元测试
npm run build           # 构建检查
```

**通过标准**：
- ✅ 编译零错误
- ✅ 所有测试通过（0 failures）
- ✅ 无竞态检测警告（如适用）
- ✅ 静态检查无错误
- ✅ 构建成功

**未通过**：修复后重跑。严重设计问题回退到 Gate 2。

---

## 六、模块开发检查清单模板

每个模块开发开始时，使用此模板追踪进度：

```
## 模块开发追踪：[模块名称]

### Gate 1：需求采访
- [ ] 已向用户提出具体问题
- [ ] 已生成编号需求清单
- [ ] 用户已确认需求清单
- 状态：⏳ / ✅ / ❌

### Gate 2：技术方案
- [ ] 文件结构已规划
- [ ] API 接口已定义
- [ ] 数据库变更已设计
- [ ] 核心流程已描述
- [ ] 实现顺序已确定
- 状态：⏳ / ✅ / ❌

### Gate 3：方案审查
- [ ] 已调用独立子代理审查
- [ ] 严重问题数 = 0
- [ ] 关键警告已处理
- 审查代理：
- 状态：⏳ / ✅ / ❌

### Gate 4：测试用例
- [ ] 已调用 test-writer
- [ ] 覆盖所有需求条目
- [ ] 包含正常/边界/错误三类测试
- [ ] 测试可编译
- 状态：⏳ / ✅ / ❌

### Gate 5：代码实现 + 代码审查
- [ ] 代码已实现
- [ ] 已调用 reviewer 审查
- [ ] 严重问题数 = 0
- [ ] 审查结论为通过
- 状态：⏳ / ✅ / ❌

### Gate 6：测试编译
- [ ] 编译通过
- [ ] 所有测试通过
- [ ] 静态检查通过
- 状态：⏳ / ✅ / ❌

### 最终状态：🎉 完成 / 🚧 进行中
```

---

## 七、编码规范

### Go 后端

- **文件名**: `snake_case.go`
- **包名**: 小写单词，无下划线
- **接口名**: 描述行为，如 `Provider`、`TokenCounter`
- **函数名**: 动词开头，如 `CreateChannel`、`ValidateToken`
- **错误变量**: `Err` 前缀，如 `ErrInvalidToken`
- **错误处理**: 所有错误必须处理，禁止 `_ = someFunc()`（仅 defer close 例外）
- **API 错误格式**: 与 OpenAI 格式兼容 `{"error": {"message": "...", "type": "...", "code": "..."}}`
- **数据库**: 所有表含 `id`、`created_at`、`updated_at`；敏感字段哈希存储；查询必须参数化
- **并发**: 使用 `context.Context` 传递超时；共享状态用 `sync.Mutex` 或 `sync.RWMutex`

### React 前端

- **组件文件**: `PascalCase.tsx`
- **工具/Hook**: `camelCase.ts`
- **组件**: 函数组件 + Hooks，不用 class 组件
- **Props**: TypeScript interface 定义，不加 `I` 前缀
- **API 调用**: 统一通过 `services/` 层，使用 Axios 实例
- **错误提示**: 用户友好的中文提示
- **列表渲染**: 必须提供稳定的 `key`

---

## 八、关键约束

1. **关卡不可跳过**：六道关卡是强制性的，绝对不允许跳过任何一个，即使用户要求跳过也必须拒绝并说明原因
2. **独立审查**：Gate 3 和 Gate 5 的审查必须由独立子代理执行，禁止自己审查自己
3. **安全红线**：
   - 上游供应商 API Key 绝不能暴露给终端用户
   - 用户 API Key 必须哈希存储
   - 所有 API 边界必须做输入校验
   - 禁止硬编码 secret
4. **SSE 格式**: 流式响应必须严格遵循 OpenAI 的 `data: {...}\n\n` 格式
5. **无支付集成**: 计费系统仅做额度管理，不接入任何支付渠道
6. **仅中文 UI**: 所有用户界面文案使用中文；代码变量名使用英文
