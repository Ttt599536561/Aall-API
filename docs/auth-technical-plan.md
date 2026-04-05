# Auth 模块技术方案 — v2（审查修订版）

## 现状分析

已有基础设施：
- `User` 模型（Name, Email, PasswordHash, Role, Status, Quota）
- `JWTManager`（固定 TTL 签发/验证）
- Auth handler（Register, Login, Me — 无邮箱验证、无密码强度校验）
- Users handler（List, Update — 无 Delete、无独立充值接口）
- Config（Bootstrap Admin 通过 email+password 创建账号）
- 中间件（AuthRequired, AdminRequired）
- 密码 bcrypt 哈希

## 增量变更清单

### 1. 新增数据模型

#### 1.1 VerificationCode 表
```go
type VerificationCode struct {
    gorm.Model
    Email      string    `gorm:"size:160;index;not null"`
    Code       string    `gorm:"size:6;not null"`
    Purpose    string    `gorm:"size:24;not null"` // "register", "rebind_email"
    Attempts   int       `gorm:"default:0;not null"` // 已尝试验证次数
    ExpiresAt  time.Time `gorm:"not null"`
    UsedAt     *time.Time
}
```
- 6 位数字验证码，10 分钟有效期
- Purpose 区分注册验证和换绑邮箱，**仅允许 "register"、"rebind_email" 两个值**
- `Attempts` 字段记录验证尝试次数，**超过 5 次自动失效**（防暴力破解）
- UsedAt 标记是否已使用
- **清理策略**：定期清理超过 24 小时的过期/已使用验证码（启动时 goroutine）

#### 1.2 User 表变更
```go
// 新增字段
EmailVerified bool            `gorm:"default:false;not null"`
Balance       decimal.Decimal `gorm:"type:decimal(16,6);default:0;not null"`
```
- `EmailVerified`：邮箱是否已验证。未验证的用户无法登录
- `Balance`：余额字段，decimal(16,6) 满足计费精度

**Quota vs Balance 的关系**：
- `Quota`（int64）：保留，表示 Token 配额（整数，用于未来限制 Token 创建数量等）
- `Balance`（decimal）：新增，表示账户余额（货币单位，用于计费扣费）
- 两者独立，`Quota` 不参与本模块的充值逻辑
- `QuotaLedger` 表保留给 Quota 相关变动
- 新增 `BalanceLedger` 表用于记录 Balance 变动

#### 1.3 BalanceLedger 表（新增）
```go
type BalanceLedger struct {
    gorm.Model
    UserID      uint            `gorm:"index;not null"`
    Amount      decimal.Decimal `gorm:"type:decimal(16,6);not null"` // 正数=充值，负数=扣费
    Type        string          `gorm:"size:32;not null"`            // "admin_topup", "api_usage" 等
    Description string          `gorm:"size:255"`
    OperatorID  *uint           `gorm:"index"`                       // 操作者（管理员充值时记录）
}
```

**Decimal 库**：使用 `github.com/shopspring/decimal`

### 2. 新增文件

| 文件 | 职责 |
|------|------|
| `internal/modules/auth/email.go` | Resend 邮件服务，发送验证码 |
| `internal/modules/auth/verification.go` | 验证码生成、校验、清理逻辑 |
| `internal/modules/auth/password.go` | 密码强度校验（替代原有的 len<8 检查） |

### 3. 修改文件

| 文件 | 变更 |
|------|------|
| `internal/model/entities.go` | 添加 VerificationCode + BalanceLedger 模型、User 新增 EmailVerified + Balance 字段 |
| `internal/config/config.go` | 添加 EmailConfig（Resend API Key + From Email）、AdminEmail，去掉 Bootstrap |
| `internal/security/jwt.go` | 添加 `IssueWithTTL(userID, role, ttl)` 方法 |
| `internal/modules/auth/handler.go` | 重写 Register（两步验证流程）、修改 Login（记住我）、添加 Profile/Password/Rebind 接口 |
| `internal/modules/users/handler.go` | 添加 Delete、TopUp（事务性）、分页，更新序列化字段 |
| `internal/routes/routes.go` | 注册新路由，auth 公开路由加限流 |
| `internal/app/app.go` | 去掉 ensureBootstrapAdmin，注入 EmailService + Config，启动验证码清理 goroutine |
| `internal/database/migrate.go` | 添加 VerificationCode + BalanceLedger 到 AutoMigrate |

---

## 4. API 设计

**所有邮箱输入统一 `strings.ToLower(strings.TrimSpace(...))` 归一化。**

### 4.1 注册流程（两步）

**Step 1：发送验证码**
```
POST /api/v1/auth/send-code
Body: { "email": "user@example.com", "purpose": "register" }
Response 200: { "success": true, "data": { "message": "验证码已发送" } }
```
- 校验 `purpose` 必须是 `"register"`（此接口为公开接口，仅允许 register）
- 验证邮箱格式（含 @ 和 . 的基本校验）
- 检查邮箱未被注册（`db.Unscoped()` 查询，含软删除用户）
- 同一邮箱 60 秒内不能重复发送（防滥用）
- 生成 6 位随机数字码，Attempts=0，存入 verification_codes 表
- 调用 Resend API 发送邮件

错误码：

| 状态码 | Code | 场景 |
|--------|------|------|
| 400 | invalid_email | 邮箱格式不合法 |
| 400 | invalid_purpose | purpose 不是允许的值 |
| 409 | email_exists | 邮箱已被注册 |
| 429 | cooldown_active | 60 秒冷却期未过 |
| 500 | send_email_failed | Resend API 调用失败 |

**Step 2：注册**
```
POST /api/v1/auth/register
Body: { "name": "张三", "email": "user@example.com", "password": "MyP@ss123", "code": "123456" }
Response 201: { "success": true, "data": { "user": {...} } }
```
- 校验验证码：匹配 email + code + purpose=register + 未过期 + 未使用 + Attempts<5
- 验证失败时 Attempts += 1，**超过 5 次标记该验证码失效**
- 校验密码强度（`ValidatePassword` 替代原有的 `len<8` 检查）
- 创建用户，EmailVerified=true
- 若 email 匹配 `ADMIN_EMAIL` 环境变量，自动 Role=admin
- 标记验证码已使用（UsedAt）
- **邮箱唯一性由 DB uniqueIndex 保障**，捕获 duplicate key 错误返回 409

错误码：

| 状态码 | Code | 场景 |
|--------|------|------|
| 400 | invalid_payload | 请求体格式错误 |
| 400 | invalid_code | 验证码不匹配/过期/超过尝试次数 |
| 400 | weak_password | 密码不满足强度要求 |
| 409 | email_exists | 邮箱已被注册（DB 唯一约束） |

### 4.2 登录
```
POST /api/v1/auth/login
Body: { "email": "user@example.com", "password": "MyP@ss123", "remember_me": true }
Response 200: { "success": true, "data": { "token": "jwt...", "user": {...} } }
```
- 检查 EmailVerified=true（否则 403 "email_not_verified"）
- 检查 Status=active（否则 403 "user_disabled"）
- 验证密码
- `remember_me=true` → JWT TTL 30 天，`false/省略` → 24 小时
- 使用 `IssueWithTTL()` 签发

### 4.3 个人信息（需登录态）

**修改昵称**
```
PATCH /api/v1/auth/profile
Body: { "name": "新昵称" }
Response 200: { "success": true, "data": { "user": {...} } }
```

**修改密码**
```
POST /api/v1/auth/change-password
Body: { "old_password": "OldP@ss", "new_password": "NewP@ss123" }
Response 200: { "success": true, "data": { "message": "密码已修改" } }
```
- 验证旧密码（bcrypt 比较）
- 新密码通过 `ValidatePassword` 校验

**重新绑定邮箱 — Step 1：发送验证码**（需登录态，独立接口）
```
POST /api/v1/auth/rebind-email/send-code
Body: { "email": "new@example.com" }
Response 200: { "success": true, "data": { "message": "验证码已发送" } }
```
- 自动设置 purpose=rebind_email
- 检查新邮箱未被其他人使用（`db.Unscoped()`）
- 60 秒冷却
- 需要登录态（放在 secured 路由组下）

**重新绑定邮箱 — Step 2：确认**
```
POST /api/v1/auth/rebind-email
Body: { "email": "new@example.com", "code": "654321" }
Response 200: { "success": true, "data": { "user": {...} } }
```
- 验证码校验（含 Attempts 限制）
- 更新用户邮箱 + EmailVerified=true

### 4.4 管理员接口

**删除用户**
```
DELETE /api/v1/admin/users/:id
Response 200: { "success": true, "data": { "message": "用户已删除" } }
```
- 不允许删除自己
- 软删除（GORM 默认 `deleted_at`）
- **软删除后，该邮箱可以重新注册**（注册时用 `db.Unscoped()` 查重，如果找到已软删的同邮箱用户，允许注册新账号 — DB 需要处理 uniqueIndex 与软删除的兼容性，使用 `WHERE deleted_at IS NULL` 的 partial unique index）

**手动充值**
```
POST /api/v1/admin/users/:id/topup
Body: { "amount": 100.00, "description": "管理员手动充值" }
Response 200: { "success": true, "data": { "user": {...} } }
```
- **使用 DB 事务**：
  1. `UPDATE users SET balance = balance + ? WHERE id = ?`（原子 SQL，避免并发 race）
  2. 插入 `BalanceLedger` 记录（同一事务）
- `amount` 必须 > 0
- `description` 可选

**用户列表增强**
```
GET /api/v1/admin/users?page=1&per_page=20
Response 200: { "success": true, "data": { "items": [...], "total": 100, "page": 1, "per_page": 20 } }
```
- 默认 page=1, per_page=20, 最大 per_page=100
- 返回中增加 `balance`、`email_verified` 字段

---

## 5. 邮件服务设计

### 5.1 Resend 集成
```go
type EmailService struct {
    apiKey     string
    fromEmail  string
    httpClient *http.Client
}

func NewEmailService(apiKey, fromEmail string) *EmailService
func (s *EmailService) SendVerificationCode(to, code string) error
```
- 调用 Resend REST API：`POST https://api.resend.com/emails`
- Headers: `Authorization: Bearer <RESEND_API_KEY>`
- Body: `{ "from": "<RESEND_FROM_EMAIL>", "to": [to], "subject": "您的验证码", "html": "..." }`
- 环境变量：`RESEND_API_KEY`（**必填，无默认值**）、`RESEND_FROM_EMAIL`（**必填，无默认值**）
- **启动时校验**：如果 `RESEND_API_KEY` 或 `RESEND_FROM_EMAIL` 为空，日志打印警告（发送验证码时返回 500）

### 5.2 邮件模板
简单 HTML：
```html
<div style="font-family: sans-serif; padding: 20px;">
  <h2>Aall-API 验证码</h2>
  <p>您的验证码是：</p>
  <p style="font-size: 32px; font-weight: bold; letter-spacing: 8px;">123456</p>
  <p>有效期 10 分钟，请勿泄露给他人。</p>
</div>
```

---

## 6. 密码强度校验

```go
func ValidatePassword(password string) error
```
规则：
- 最少 8 个字符
- 至少包含 1 个字母（a-z 或 A-Z）
- 至少包含 1 个符号（非字母、非数字字符，如 !@#$%^&* 等）

**注意**：此函数替代原 handler 中的 `len(req.Password) < 8` 检查，旧检查删除。

---

## 7. JWT 变更

现有 `JWTManager.Issue(userID, role)` 使用固定 TTL。新增：
```go
func (m *JWTManager) IssueWithTTL(userID uint, role string, ttl time.Duration) (string, error)
```
- Login 中根据 `remember_me` 选择 TTL（24h vs 30d）
- 保留原 `Issue()` 方法（内部调用 `IssueWithTTL(userID, role, m.ttl)`），其他调用点不受影响

---

## 8. Config 变更

```go
type AuthConfig struct {
    JWTSecret      string        // JWT_SECRET
    AccessTokenTTL time.Duration // JWT_TTL，默认 24h
    RememberMeTTL  time.Duration // REMEMBER_ME_TTL，默认 720h (30天)
    AdminEmail     string        // ADMIN_EMAIL — 该邮箱注册自动成为管理员
}

type EmailConfig struct {
    ResendAPIKey string // RESEND_API_KEY（必填）
    FromEmail    string // RESEND_FROM_EMAIL（必填）
}
```
- 去掉 `BootstrapAdminEmail` + `BootstrapAdminPassword`
- Config 结构体新增 `Email EmailConfig` 字段

---

## 9. 管理员分配机制变更

**现有**：`ensureBootstrapAdmin()` 在启动时用 env email+password 创建管理员账号
**改为**：去掉 `ensureBootstrapAdmin()`。在 Register handler 中：
```go
if cfg.Auth.AdminEmail != "" && email == strings.ToLower(strings.TrimSpace(cfg.Auth.AdminEmail)) {
    user.Role = model.RoleAdmin
}
```
管理员通过正常注册流程创建，仅根据邮箱匹配自动分配角色。

---

## 10. 路由变更

```go
// 公开路由（加限流：5 RPS per IP）
authPublic := api.Group("/auth")
authPublic.Use(middleware.RateLimit(5, 10))
authPublic.POST("/send-code", authHandler.SendCode)
authPublic.POST("/register", authHandler.Register)
authPublic.POST("/login", authHandler.Login)

// 需登录路由
secured.GET("/auth/me", authHandler.Me)
secured.PATCH("/auth/profile", authHandler.UpdateProfile)
secured.POST("/auth/change-password", authHandler.ChangePassword)
secured.POST("/auth/rebind-email/send-code", authHandler.RebindEmailSendCode)
secured.POST("/auth/rebind-email", authHandler.RebindEmail)

// 管理员路由
admin.DELETE("/users/:id", usersHandler.Delete)
admin.POST("/users/:id/topup", usersHandler.TopUp)
```

**注意**：auth 公开路由（send-code, register, login）单独加限流中间件（5 RPS, burst 10），防暴力破解。

---

## 11. Auth Handler 依赖变更

```go
type Handler struct {
    db           *gorm.DB
    jwtManager   *security.JWTManager
    emailService *EmailService
    adminEmail   string           // 从 config 注入
    rememberTTL  time.Duration    // 从 config 注入
    defaultTTL   time.Duration    // 从 config 注入
}

func NewHandler(db *gorm.DB, jwtManager *security.JWTManager, emailService *EmailService, cfg config.AuthConfig) *Handler
```

User 序列化函数更新，增加 `balance` 和 `email_verified` 字段：
```go
func serializeUser(user model.User) gin.H {
    return gin.H{
        "id":             user.ID,
        "name":           user.Name,
        "email":          user.Email,
        "role":           user.Role,
        "status":         user.Status,
        "quota":          user.Quota,
        "balance":        user.Balance.String(),
        "email_verified": user.EmailVerified,
        "created_at":     user.CreatedAt.Format(time.RFC3339),
    }
}
```

Users handler 序列化也同步更新。

---

## 12. App 启动变更

```go
func New() (*App, error) {
    cfg := config.Load()
    db, err := database.Connect(cfg.Database)
    // ... auto migrate (含 VerificationCode + BalanceLedger) ...

    // 去掉 ensureBootstrapAdmin(db, cfg)

    // 启动验证码清理 goroutine
    go cleanupExpiredCodes(db)

    engine := routes.NewEngine(cfg, db)
    return &App{cfg: cfg, engine: engine}, nil
}

func cleanupExpiredCodes(db *gorm.DB) {
    ticker := time.NewTicker(1 * time.Hour)
    for range ticker.C {
        db.Where("expires_at < ? OR used_at IS NOT NULL", time.Now().Add(-24*time.Hour)).
            Delete(&model.VerificationCode{})
    }
}
```

---

## 13. 实现顺序

1. **Model + Config 变更**（基础层，无依赖）
2. **密码校验 `password.go`**（纯函数，无依赖）
3. **JWTManager.IssueWithTTL**（纯方法，无依赖）
4. **EmailService `email.go`**（Resend HTTP 调用）
5. **VerificationService `verification.go`**（生成/校验/清理验证码，依赖 DB + EmailService）
6. **Auth handler 重写**（Register 两步、Login 记住我、Profile/Password/RebindEmail）
7. **Users handler 增强**（Delete、TopUp 事务、分页、序列化更新）
8. **Routes 注册**（含 auth 公开路由限流）
9. **App 启动改造**（去掉 bootstrap，注入依赖，启动清理 goroutine）

---

## 14. 测试计划

| 测试文件 | 覆盖内容 |
|----------|---------|
| `auth/password_test.go` | 密码强度校验：合法（多种组合）、缺字母、缺符号、太短、空字符串 |
| `auth/verification_test.go` | 验证码生成、过期判定、已使用判定、不匹配、超过 5 次尝试失效 |
| `auth/email_test.go` | Resend 请求构建（mock HTTP server）、API Key 注入、错误处理 |
| `auth/handler_test.go` | 注册两步流程（含验证码、密码校验）、登录（含 remember_me TTL 验证）、密码修改（旧密码校验）、换绑邮箱、Profile 更新、ADMIN_EMAIL 自动分配 |
| `users/handler_test.go` | 管理员删除（含不能删自己）、TopUp 事务性、分页列表、序列化字段 |
| `security/jwt_test.go` | IssueWithTTL 不同过期时间、Issue 保持原行为 |

---

## 15. 安全考虑

- **验证码暴力破解防护**：
  - 同一邮箱 60 秒冷却（限发送频率）
  - 单个验证码最多 5 次尝试（超过自动失效）
  - auth 公开路由 IP 限流 5 RPS（防分布式暴力）
- 验证码不在 response 中返回
- 密码 bcrypt 哈希，不可逆
- JWT 签名密钥从环境变量注入
- Resend API Key 仅在服务端使用，不暴露
- 删除用户为软删除（保留审计记录）
- **Balance 更新使用原子 SQL + 事务**，避免并发 race condition
- **邮箱唯一性由 DB uniqueIndex 保障**，handler 捕获 duplicate key 返回 409
- **所有邮箱输入统一 lowercase 归一化**

---

## 附录：审查修订记录

v1 → v2 修订内容（基于独立子代理审查）：

| # | 严重度 | 问题 | 修复 |
|---|--------|------|------|
| 1 | Critical | 验证码无尝试次数限制 | 新增 Attempts 字段，最多 5 次 |
| 2 | Critical | TopUp 无并发保护 | 指定原子 SQL + DB 事务 |
| 3 | Critical | 注册邮箱竞态条件 | 明确依赖 DB uniqueIndex，捕获 duplicate key |
| 4 | Warning | rebind_email 的 send-code 认证不明确 | 拆分为独立认证接口 `/auth/rebind-email/send-code` |
| 5 | Warning | Balance 与 Quota 关系不清 | 明确 Quota=Token配额，Balance=余额，新增 BalanceLedger |
| 6 | Warning | Quota 字段未说明 | 明确两者独立 |
| 7 | Warning | auth 路由无限流 | auth 公开路由加 5 RPS 限流 |
| 8 | Warning | 邮箱大小写不一致 | 全局邮箱 lowercase 归一化 |
| 9 | Warning | serializeUser 缺字段 | 更新返回 balance + email_verified |
| 10 | Warning | 验证码无清理策略 | 添加 hourly 清理 goroutine |
| 11 | Suggestion | 密码校验替代旧检查 | 明确删除旧 len<8 检查 |
| 12 | Suggestion | send-code 错误码未列出 | 添加完整错误码表 |
| 13 | Suggestion | RESEND_FROM_EMAIL 不应有默认值 | 改为必填，无默认值 |
| 14 | Suggestion | 软删除用户重新注册 | 用 db.Unscoped() 查重 + partial unique index |
| 15 | Suggestion | Handler 构造函数签名变化 | 明确新签名和依赖注入 |
| 16 | Suggestion | purpose 未校验 | 明确校验 purpose 合法值 |
