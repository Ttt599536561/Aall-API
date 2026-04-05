# Provider Adapters + Relay 模块技术方案（v2 — 审查修订版）

## 需求摘要

| ID | 需求 |
|----|------|
| R-01 | 先做 2 个 Adapter：OpenAI + Anthropic |
| R-02 | 仅 OpenAI 兼容格式：`POST /v1/chat/completions` |
| R-03 | 仅非流式响应（无 SSE） |
| R-04 | 请求格式转换：OpenAI 格式 → 提供商原生格式 |
| R-05 | 响应格式转换：提供商原生响应 → OpenAI Chat Completions 格式 |
| R-06 | 模型名路由：model 字段 → 提供商 → 渠道 |
| R-07 | 渠道选择：加权轮询（Weighted Round-Robin） |
| R-08 | 错误处理：同渠道重试 1 次 → 换渠道 → 全部失败返回错误 |
| R-09 | 上游超时 30 秒 |
| R-10 | 不做计费 |
| R-11 | 错误格式统一为 OpenAI 兼容 |
| R-12 | Adapter 接口可扩展 |

---

## 审查修复记录

| 严重度 | 问题 | 修复方式 |
|--------|------|---------|
| Critical | `supported_models` 逗号匹配会误匹配 gpt-4 → gpt-4o | 应用层 `strings.Split` 精确匹配（§4） |
| Critical | 429 重试策略自相矛盾 | 明确三类错误策略（§6） |
| Critical | `Message.Content` 只支持 string，部分 SDK 发数组 | 使用 `json.RawMessage` 双格式（§3.1） |
| Warning | Header 构建职责不明 | Adapter 增加 `BuildHeaders` 方法（§2） |
| Warning | Anthropic DTO 缺 temperature/top_p | 补充完整（§3.2） |
| Warning | `/v1` 认证错误格式非 OpenAI 兼容 | relay 用独立的 OpenAI 格式认证中间件（§10） |
| Warning | `stream: true` 未拦截 | handler 显式检查返回 400（§9） |
| Warning | UpstreamClient 不是接口 | 抽取 `Sender` 接口（§7） |
| Warning | 混合 Provider 路由歧义 | 去掉 Resolve 返回 providerType，选中渠道后动态获取 Adapter（§4, §6） |
| Warning | Selector 缓存与 DB 不一致 | Select 时检测 candidates 变化并重置（§5） |
| Warning | context deadline 未与超时联动 | 使用 `http.NewRequestWithContext`（§7） |
| Warning | 上游返回非 JSON 未处理 | Content-Type 检查（§7） |
| Warning | 请求体大小未限制 | handler 增加 `MaxBytesReader`（§9） |
| Suggestion | last_used_at 逻辑保留 | handler 中保留更新（§9） |

---

## 1. 文件结构

```
server/internal/
├── modules/relay/
│   ├── adapter.go              # ProviderAdapter 接口 + ChatRequest/ChatResponse
│   ├── handler.go              # HTTP handler（重写）
│   ├── errors.go               # OpenAI 兼容错误格式 + 分类
│   ├── router.go               # 模型名 → 可用渠道列表
│   ├── selector.go             # 加权轮询选择器
│   ├── sender.go               # Sender 接口 + UpstreamClient 实现
│   ├── executor.go             # 重试 + 换渠道编排器
│   ├── middleware.go            # /v1 专用的 OpenAI 格式认证中间件
│   ├── dto/
│   │   ├── openai.go           # OpenAI Chat Completions DTO
│   │   └── anthropic.go        # Anthropic Messages API DTO
│   └── providers/
│       ├── registry.go         # Provider 注册表
│       ├── openai.go           # OpenAI adapter
│       └── anthropic.go        # Anthropic adapter
```

与 v1 的区别：
- `upstream.go` → `sender.go`（改为接口+实现）
- `retry.go` → `executor.go`（更准确的命名）
- 新增 `errors.go`（集中错误处理）
- 新增 `middleware.go`（/v1 专用认证中间件）

---

## 2. Adapter 接口设计

```go
// server/internal/modules/relay/adapter.go
package relay

import (
    "context"
    "encoding/json"
)

// --- 中间表示 ---

type ChatRequest struct {
    Model       string
    Messages    []Message
    MaxTokens   int
    Temperature *float64
    TopP        *float64
    Stop        []string
}

type Message struct {
    Role    string
    Content json.RawMessage // ★ 修复 Critical: 支持 string 和 []ContentPart 两种格式
}

// ContentAsText 从 Content 中提取纯文本
// 如果 Content 是 "hello" 返回 "hello"
// 如果 Content 是 [{"type":"text","text":"hello"}] 返回 "hello"
func (m *Message) ContentAsText() string {
    // 先尝试作为 string 解析
    var s string
    if err := json.Unmarshal(m.Content, &s); err == nil {
        return s
    }
    // 再尝试作为 []ContentPart 解析
    var parts []struct {
        Type string `json:"type"`
        Text string `json:"text"`
    }
    if err := json.Unmarshal(m.Content, &parts); err == nil {
        var text string
        for _, p := range parts {
            if p.Type == "text" {
                text += p.Text
            }
        }
        return text
    }
    return ""
}

type ChatResponse struct {
    ID               string
    Model            string
    Content          string
    FinishReason     string
    PromptTokens     int
    CompletionTokens int
    TotalTokens      int
}

// --- Adapter 接口 ---

type ProviderAdapter interface {
    // Name 返回提供商标识符，如 "openai", "anthropic"
    Name() string

    // BuildHeaders 返回该提供商要求的 HTTP Header
    // 每个 Adapter 自己决定如何用 apiKey 构建认证头
    // ★ 修复 Warning: Header 构建职责归 Adapter
    BuildHeaders(apiKey string) map[string]string

    // BuildRequest 将统一 ChatRequest 转为提供商原生请求体
    // 返回 API path 和 JSON body
    BuildRequest(ctx context.Context, req *ChatRequest) (path string, body []byte, err error)

    // ParseResponse 将提供商原生响应解析为统一 ChatResponse
    // statusCode 用于区分上游 4xx/5xx
    ParseResponse(ctx context.Context, statusCode int, body []byte) (*ChatResponse, error)
}
```

**设计要点**：
- `Message.Content` 使用 `json.RawMessage`，兼容 OpenAI SDK 发送 string 或 array 两种格式
- `BuildHeaders` 让每个 Adapter 自管认证头，新增 Provider 无需修改 Executor
- `ParseResponse` 在上游 4xx/5xx 时应返回 `*UpstreamError`（见 §6 错误分类）

---

## 3. DTO 定义

### 3.1 OpenAI Chat Completions（dto/openai.go）

```go
package dto

import "encoding/json"

// --- 请求 ---

type OpenAIChatRequest struct {
    Model       string              `json:"model"`
    Messages    []OpenAIMessage     `json:"messages"`
    MaxTokens   int                 `json:"max_tokens,omitempty"`
    Temperature *float64            `json:"temperature,omitempty"`
    TopP        *float64            `json:"top_p,omitempty"`
    Stop        json.RawMessage     `json:"stop,omitempty"`       // string 或 []string
    Stream      bool                `json:"stream,omitempty"`
    // 以下参数识别但透传给支持的提供商，不做转换
    // frequency_penalty, presence_penalty, n, user, seed 等未支持参数静默忽略
}

type OpenAIMessage struct {
    Role    string          `json:"role"`
    Content json.RawMessage `json:"content"`  // ★ string 或 []ContentPart
}

// --- 响应 ---

type OpenAIChatResponse struct {
    ID      string         `json:"id"`
    Object  string         `json:"object"`
    Created int64          `json:"created"`
    Model   string         `json:"model"`
    Choices []OpenAIChoice `json:"choices"`
    Usage   OpenAIUsage    `json:"usage"`
}

type OpenAIChoice struct {
    Index        int                `json:"index"`
    Message      OpenAIRespMessage  `json:"message"`
    FinishReason string             `json:"finish_reason"`
}

type OpenAIRespMessage struct {
    Role    string `json:"role"`
    Content string `json:"content"`
}

type OpenAIUsage struct {
    PromptTokens     int `json:"prompt_tokens"`
    CompletionTokens int `json:"completion_tokens"`
    TotalTokens      int `json:"total_tokens"`
}

// --- 错误 ---

type OpenAIErrorResponse struct {
    Error OpenAIErrorDetail `json:"error"`
}

type OpenAIErrorDetail struct {
    Message string `json:"message"`
    Type    string `json:"type"`
    Code    string `json:"code,omitempty"`
}
```

**对未支持参数的策略**：静默忽略。使用 `json.Decoder` 绑定已定义字段，未定义字段自动忽略，符合 OpenAI 兼容网关惯例。

### 3.2 Anthropic Messages API（dto/anthropic.go）

```go
package dto

// --- 请求 ---

type AnthropicRequest struct {
    Model         string              `json:"model"`
    Messages      []AnthropicMessage  `json:"messages"`
    MaxTokens     int                 `json:"max_tokens"`
    System        string              `json:"system,omitempty"`
    Temperature   *float64            `json:"temperature,omitempty"`   // ★ 修复 Warning: 补充参数
    TopP          *float64            `json:"top_p,omitempty"`         // ★ 修复
    StopSequences []string            `json:"stop_sequences,omitempty"` // ★ 修复
}

type AnthropicMessage struct {
    Role    string `json:"role"`
    Content string `json:"content"`
}

// --- 响应 ---

type AnthropicResponse struct {
    ID         string             `json:"id"`
    Type       string             `json:"type"`
    Role       string             `json:"role"`
    Content    []AnthropicContent `json:"content"`
    Model      string             `json:"model"`
    StopReason string             `json:"stop_reason"`
    Usage      AnthropicUsage     `json:"usage"`
}

type AnthropicContent struct {
    Type string `json:"type"`
    Text string `json:"text"`
}

type AnthropicUsage struct {
    InputTokens  int `json:"input_tokens"`
    OutputTokens int `json:"output_tokens"`
}

// --- 错误 ---

type AnthropicErrorResponse struct {
    Type  string               `json:"type"`
    Error AnthropicErrorDetail `json:"error"`
}

type AnthropicErrorDetail struct {
    Type    string `json:"type"`
    Message string `json:"message"`
}
```

---

## 4. 模型名路由（router.go）

```go
package relay

import (
    "strings"
    "github.com/example/aall-api/server/internal/model"
    "gorm.io/gorm"
)

type ModelRouter struct {
    db *gorm.DB
}

func NewModelRouter(db *gorm.DB) *ModelRouter {
    return &ModelRouter{db: db}
}

// Resolve 返回支持该模型的所有健康渠道
// ★ 修复: 不再返回 providerType，由调用方根据选中渠道动态获取 Adapter
func (r *ModelRouter) Resolve(modelName string) ([]model.Channel, error) {
    var allHealthy []model.Channel
    if err := r.db.Where("status = ?", model.ChannelStatusHealthy).Find(&allHealthy).Error; err != nil {
        return nil, err
    }

    var matched []model.Channel
    for _, ch := range allHealthy {
        // ★ 修复 Critical: 精确匹配，避免 gpt-4 匹配到 gpt-4o
        models := strings.Split(ch.SupportedModels, ",")
        for _, m := range models {
            if strings.TrimSpace(m) == modelName {
                matched = append(matched, ch)
                break
            }
        }
    }

    if len(matched) == 0 {
        return nil, &RelayError{
            StatusCode: 404,
            Type:       "invalid_request_error",
            Code:       "model_not_found",
            Message:    "model '" + modelName + "' is not available on any healthy channel",
        }
    }

    return matched, nil
}
```

**设计变更（对比 v1）**：
- 去掉返回值 `providerType`，因为同一模型可能存在于不同 Provider 的渠道中
- 在 Executor 中，选中渠道后根据 `channel.Provider` 动态获取 Adapter
- 应用层精确匹配：`strings.Split` + 逐个比较，杜绝子串误匹配
- 当前渠道规模（<100），全量查询+应用层过滤性能足够

---

## 5. 渠道选择器：加权轮询（selector.go）

```go
package relay

import (
    "sort"
    "sync"
    "github.com/example/aall-api/server/internal/model"
)

type ChannelSelector struct {
    mu    sync.Mutex
    state map[string]*weightedGroup // key: 由 candidates 的 ID 排序拼接生成的 fingerprint
}

type weightedGroup struct {
    fingerprint    string
    entries        []weightedEntry
    currentWeights []int
}

type weightedEntry struct {
    channelID uint
    weight    int
}

func NewChannelSelector() *ChannelSelector {
    return &ChannelSelector{state: make(map[string]*weightedGroup)}
}

// Select 从候选渠道中按加权轮询选出一个，返回选中的和剩余备选
func (s *ChannelSelector) Select(candidates []model.Channel) (selected model.Channel, fallbacks []model.Channel) {
    if len(candidates) == 1 {
        return candidates[0], nil
    }

    fp := fingerprint(candidates)

    s.mu.Lock()
    defer s.mu.Unlock()

    group, exists := s.state[fp]
    if !exists || !matchesFingerprint(group, candidates) {
        // ★ 修复 Warning: 渠道列表变化时重置轮询状态
        group = newWeightedGroup(fp, candidates)
        s.state[fp] = group
    }

    // Nginx 式平滑加权轮询
    totalWeight := 0
    for _, e := range group.entries {
        totalWeight += e.weight
    }

    bestIdx := 0
    for i := range group.entries {
        group.currentWeights[i] += group.entries[i].weight
        if group.currentWeights[i] > group.currentWeights[bestIdx] {
            bestIdx = i
        }
    }
    group.currentWeights[bestIdx] -= totalWeight

    // 构建返回值：selected + fallbacks（按权重降序）
    selected = findChannel(candidates, group.entries[bestIdx].channelID)
    for i, e := range group.entries {
        if i != bestIdx {
            fallbacks = append(fallbacks, findChannel(candidates, e.channelID))
        }
    }
    return
}
```

**fingerprint 生成**：将 candidates 的 `(ID, Weight)` 排序后拼接为字符串，用于检测渠道列表是否变化。当数据库中渠道增删或权重修改后，fingerprint 不匹配，自动重置轮询状态。

---

## 6. 错误分类与重试逻辑（errors.go + executor.go）

### 6.1 错误分类（errors.go）

```go
package relay

import "fmt"

// RelayError 是返回给客户端的 OpenAI 兼容错误
type RelayError struct {
    StatusCode int    // HTTP status code 返回给客户端
    Type       string // invalid_request_error | authentication_error | server_error
    Code       string // model_not_found | all_channels_failed | upstream_error | ...
    Message    string
}

func (e *RelayError) Error() string {
    return fmt.Sprintf("[%d] %s: %s", e.StatusCode, e.Code, e.Message)
}

// UpstreamError 是从上游提供商收到的错误
type UpstreamError struct {
    StatusCode int
    Body       []byte
    Message    string
}

func (e *UpstreamError) Error() string {
    return fmt.Sprintf("upstream returned %d: %s", e.StatusCode, e.Message)
}

// ★ 修复 Critical: 明确三类错误策略
type ErrorAction int

const (
    ActionRetryThenSwitch ErrorAction = iota // 5xx, 超时, 网络错误 → 同渠道重试1次 → 换渠道
    ActionSwitchOnly                          // 429 Rate Limited → 不重试同渠道，直接换渠道
    ActionReturnImmediately                   // 400, 401, 403, 404 → 直接返回客户端
)

func ClassifyError(err error) ErrorAction {
    if ue, ok := err.(*UpstreamError); ok {
        switch {
        case ue.StatusCode == 429:
            return ActionSwitchOnly
        case ue.StatusCode >= 400 && ue.StatusCode < 500:
            return ActionReturnImmediately
        default: // 5xx
            return ActionRetryThenSwitch
        }
    }
    // 网络错误、超时等
    return ActionRetryThenSwitch
}
```

### 6.2 执行器（executor.go）

```go
package relay

import (
    "context"
    "github.com/example/aall-api/server/internal/model"
)

type RelayExecutor struct {
    router   *ModelRouter
    selector *ChannelSelector
    sender   Sender            // ★ 修复 Warning: 依赖接口而非具体类型
    registry *ProviderRegistry
}

func NewRelayExecutor(router *ModelRouter, selector *ChannelSelector, sender Sender, registry *ProviderRegistry) *RelayExecutor {
    return &RelayExecutor{
        router:   router,
        selector: selector,
        sender:   sender,
        registry: registry,
    }
}

func (e *RelayExecutor) Execute(ctx context.Context, req *ChatRequest) (*ChatResponse, error) {
    // 1. 查找支持该模型的所有健康渠道
    channels, err := e.router.Resolve(req.Model)
    if err != nil {
        return nil, err // RelayError: model_not_found
    }

    // 2. 加权轮询选出主渠道 + 备选
    selected, fallbacks := e.selector.Select(channels)

    // 3. 尝试主渠道
    resp, err := e.tryChannel(ctx, selected, req)
    if err == nil {
        return resp, nil
    }

    action := ClassifyError(err)

    // 4. 不可恢复错误 → 直接返回
    if action == ActionReturnImmediately {
        return nil, e.toRelayError(err)
    }

    // 5. 可重试错误 → 同渠道重试 1 次（429 跳过此步）
    if action == ActionRetryThenSwitch {
        resp, err = e.tryChannel(ctx, selected, req)
        if err == nil {
            return resp, nil
        }
    }

    // 6. 遍历备选渠道
    for _, fb := range fallbacks {
        resp, err = e.tryChannel(ctx, fb, req)
        if err == nil {
            return resp, nil
        }
        // 备选渠道的 4xx 也直接返回
        if ClassifyError(err) == ActionReturnImmediately {
            return nil, e.toRelayError(err)
        }
    }

    // 7. 全部失败
    return nil, &RelayError{
        StatusCode: 502,
        Type:       "server_error",
        Code:       "all_channels_failed",
        Message:    "all available channels failed to process the request",
    }
}

// tryChannel 对单个渠道执行：获取 Adapter → BuildRequest → Send → ParseResponse
// ★ 修复 Warning: 每次换渠道都重新 BuildRequest（因为不同渠道可能是不同 Provider）
func (e *RelayExecutor) tryChannel(ctx context.Context, ch model.Channel, req *ChatRequest) (*ChatResponse, error) {
    adapter, err := e.registry.Get(ch.Provider)
    if err != nil {
        return nil, err
    }

    path, body, err := adapter.BuildRequest(ctx, req)
    if err != nil {
        return nil, err
    }

    headers := adapter.BuildHeaders(ch.APIKey)
    upstreamReq := &UpstreamRequest{
        URL:     ch.BaseURL + path,
        Body:    body,
        Headers: headers,
    }

    upstreamResp, err := e.sender.Send(ctx, upstreamReq)
    if err != nil {
        return nil, err // 网络错误/超时
    }

    // 上游非 2xx → 包装为 UpstreamError
    if upstreamResp.StatusCode < 200 || upstreamResp.StatusCode >= 300 {
        return nil, &UpstreamError{
            StatusCode: upstreamResp.StatusCode,
            Body:       upstreamResp.Body,
            Message:    extractErrorMessage(upstreamResp.Body),
        }
    }

    return adapter.ParseResponse(ctx, upstreamResp.StatusCode, upstreamResp.Body)
}

func (e *RelayExecutor) toRelayError(err error) *RelayError {
    if ue, ok := err.(*UpstreamError); ok {
        return &RelayError{
            StatusCode: ue.StatusCode,
            Type:       "upstream_error",
            Code:       "upstream_error",
            Message:    ue.Message,
        }
    }
    return &RelayError{
        StatusCode: 500,
        Type:       "server_error",
        Code:       "internal_error",
        Message:    err.Error(),
    }
}
```

---

## 7. Sender 接口 + HTTP 客户端（sender.go）

```go
package relay

import (
    "context"
    "fmt"
    "io"
    "net"
    "net/http"
    "strings"
    "time"
)

// ★ 修复 Warning: 抽取接口，便于单测 mock
type Sender interface {
    Send(ctx context.Context, req *UpstreamRequest) (*UpstreamResponse, error)
}

type UpstreamRequest struct {
    URL     string
    Body    []byte
    Headers map[string]string
}

type UpstreamResponse struct {
    StatusCode  int
    Body        []byte
    ContentType string
}

// --- 实现 ---

type HTTPSender struct {
    client *http.Client
}

func NewHTTPSender() *HTTPSender {
    return &HTTPSender{
        client: &http.Client{
            Timeout: 30 * time.Second,
            Transport: &http.Transport{
                MaxIdleConns:        100,
                MaxIdleConnsPerHost: 10,
                IdleConnTimeout:     90 * time.Second,
                DialContext: (&net.Dialer{
                    Timeout:   10 * time.Second,
                    KeepAlive: 30 * time.Second,
                }).DialContext,
            },
        },
    }
}

func (s *HTTPSender) Send(ctx context.Context, req *UpstreamRequest) (*UpstreamResponse, error) {
    // ★ 修复 Warning: 使用 NewRequestWithContext，让 context deadline 与 Client Timeout 联动
    httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, req.URL, strings.NewReader(string(req.Body)))
    if err != nil {
        return nil, fmt.Errorf("build upstream request: %w", err)
    }

    httpReq.Header.Set("Content-Type", "application/json")
    for k, v := range req.Headers {
        httpReq.Header.Set(k, v)
    }

    resp, err := s.client.Do(httpReq)
    if err != nil {
        return nil, fmt.Errorf("upstream request failed: %w", err)
    }
    defer resp.Body.Close()

    // 限制读取大小，防止上游返回异常大响应
    body, err := io.ReadAll(io.LimitReader(resp.Body, 10*1024*1024)) // 10MB
    if err != nil {
        return nil, fmt.Errorf("read upstream response: %w", err)
    }

    return &UpstreamResponse{
        StatusCode:  resp.StatusCode,
        Body:        body,
        ContentType: resp.Header.Get("Content-Type"),
    }, nil
}

// extractErrorMessage 尝试从上游响应体提取错误信息
// ★ 修复 Warning: 处理非 JSON 响应
func extractErrorMessage(body []byte) string {
    // 尝试 OpenAI 格式
    // 尝试 Anthropic 格式
    // 都失败则截取前 200 字符作为 message
    ...
}
```

---

## 8. Provider 实现

### 8.1 注册表（providers/registry.go）

```go
package providers

import (
    "fmt"
    relay "github.com/example/aall-api/server/internal/modules/relay"
)

type ProviderRegistry struct {
    adapters map[string]relay.ProviderAdapter
}

func NewRegistry() *ProviderRegistry {
    r := &ProviderRegistry{adapters: make(map[string]relay.ProviderAdapter)}
    r.Register(&OpenAIAdapter{})
    r.Register(&AnthropicAdapter{})
    return r
}

func (r *ProviderRegistry) Register(a relay.ProviderAdapter) {
    r.adapters[a.Name()] = a
}

func (r *ProviderRegistry) Get(name string) (relay.ProviderAdapter, error) {
    a, ok := r.adapters[name]
    if !ok {
        return nil, fmt.Errorf("unknown provider: %s", name)
    }
    return a, nil
}
```

### 8.2 OpenAI Adapter（providers/openai.go）

```go
type OpenAIAdapter struct{}

func (a *OpenAIAdapter) Name() string { return "openai" }

func (a *OpenAIAdapter) BuildHeaders(apiKey string) map[string]string {
    return map[string]string{
        "Authorization": "Bearer " + apiKey,
    }
}

func (a *OpenAIAdapter) BuildRequest(ctx context.Context, req *relay.ChatRequest) (string, []byte, error) {
    // 几乎直通：ChatRequest → OpenAI 原生格式
    // 注意：将 Message.Content (json.RawMessage) 直接透传
    ...
    return "/v1/chat/completions", body, nil
}

func (a *OpenAIAdapter) ParseResponse(ctx context.Context, statusCode int, body []byte) (*relay.ChatResponse, error) {
    // 直接解析 OpenAI 格式响应
    ...
}
```

### 8.3 Anthropic Adapter（providers/anthropic.go）

```go
type AnthropicAdapter struct{}

func (a *AnthropicAdapter) Name() string { return "anthropic" }

func (a *AnthropicAdapter) BuildHeaders(apiKey string) map[string]string {
    return map[string]string{
        "x-api-key":         apiKey,
        "anthropic-version": "2023-06-01",
        "content-type":      "application/json",
    }
}

func (a *AnthropicAdapter) BuildRequest(ctx context.Context, req *relay.ChatRequest) (string, []byte, error) {
    // 完整格式转换：
    // 1. 提取 system message（OpenAI 的 role=system → Anthropic 的 system 字段）
    // 2. 其余 messages 转为 Anthropic 格式（role=user/assistant）
    // 3. Message.Content 使用 ContentAsText() 提取纯文本
    // 4. temperature, top_p, stop → temperature, top_p, stop_sequences
    // 5. max_tokens 必填（Anthropic 要求），如果用户未传则默认 4096
    ...
    return "/v1/messages", body, nil
}

func (a *AnthropicAdapter) ParseResponse(ctx context.Context, statusCode int, body []byte) (*relay.ChatResponse, error) {
    // 格式转换：
    // 1. content[].text 拼接为单一 string
    // 2. stop_reason → finish_reason 映射（end_turn→stop, max_tokens→length）
    // 3. input_tokens → prompt_tokens, output_tokens → completion_tokens
    ...
}
```

---

## 9. Handler（handler.go）

```go
package relay

import (
    "net/http"
    "time"

    "github.com/example/aall-api/server/internal/middleware"
    "github.com/example/aall-api/server/internal/model"
    "github.com/example/aall-api/server/internal/modules/relay/dto"
    "github.com/gin-gonic/gin"
    "github.com/google/uuid"
    "gorm.io/gorm"
)

const maxRequestBodySize = 10 * 1024 * 1024 // 10MB

type Handler struct {
    db       *gorm.DB
    executor *RelayExecutor
}

func NewHandler(db *gorm.DB, executor *RelayExecutor) *Handler {
    return &Handler{db: db, executor: executor}
}

func (h *Handler) ChatCompletions(c *gin.Context) {
    // ★ 修复 Warning: 请求体大小限制
    c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxRequestBodySize)

    var openaiReq dto.OpenAIChatRequest
    if err := c.ShouldBindJSON(&openaiReq); err != nil {
        writeRelayError(c, &RelayError{
            StatusCode: 400,
            Type:       "invalid_request_error",
            Code:       "invalid_body",
            Message:    "request body is invalid: " + err.Error(),
        })
        return
    }

    // ★ 修复 Warning: 显式拦截 stream=true
    if openaiReq.Stream {
        writeRelayError(c, &RelayError{
            StatusCode: 400,
            Type:       "invalid_request_error",
            Code:       "streaming_not_supported",
            Message:    "streaming is not supported yet",
        })
        return
    }

    if openaiReq.Model == "" {
        writeRelayError(c, &RelayError{
            StatusCode: 400,
            Type:       "invalid_request_error",
            Code:       "model_required",
            Message:    "model field is required",
        })
        return
    }

    // 转换为内部 ChatRequest
    chatReq := toChatRequest(&openaiReq)

    // 执行中继
    chatResp, err := h.executor.Execute(c.Request.Context(), chatReq)
    if err != nil {
        if re, ok := err.(*RelayError); ok {
            writeRelayError(c, re)
        } else {
            writeRelayError(c, &RelayError{
                StatusCode: 500,
                Type:       "server_error",
                Code:       "internal_error",
                Message:    "internal server error",
            })
        }
        return
    }

    // ★ 保留: 更新 last_used_at
    if tokenID, ok := middleware.CurrentAccessTokenID(c); ok {
        now := time.Now()
        _ = h.db.Model(&model.AccessToken{}).Where("id = ?", tokenID).Update("last_used_at", &now).Error
    }

    // 组装 OpenAI Chat Completions 响应
    c.JSON(http.StatusOK, dto.OpenAIChatResponse{
        ID:      "chatcmpl-" + uuid.NewString(),
        Object:  "chat.completion",
        Created: time.Now().Unix(),
        Model:   chatResp.Model,
        Choices: []dto.OpenAIChoice{
            {
                Index: 0,
                Message: dto.OpenAIRespMessage{
                    Role:    "assistant",
                    Content: chatResp.Content,
                },
                FinishReason: chatResp.FinishReason,
            },
        },
        Usage: dto.OpenAIUsage{
            PromptTokens:     chatResp.PromptTokens,
            CompletionTokens: chatResp.CompletionTokens,
            TotalTokens:      chatResp.TotalTokens,
        },
    })
}

// writeRelayError 以 OpenAI 兼容格式写错误
func writeRelayError(c *gin.Context, err *RelayError) {
    c.AbortWithStatusJSON(err.StatusCode, dto.OpenAIErrorResponse{
        Error: dto.OpenAIErrorDetail{
            Message: err.Message,
            Type:    err.Type,
            Code:    err.Code,
        },
    })
}
```

---

## 10. /v1 专用认证中间件（middleware.go）

```go
package relay

import (
    "crypto/sha256"
    "encoding/hex"
    "net/http"
    "strings"
    "time"

    "github.com/example/aall-api/server/internal/middleware"
    "github.com/example/aall-api/server/internal/model"
    "github.com/example/aall-api/server/internal/modules/relay/dto"
    "github.com/gin-gonic/gin"
    "gorm.io/gorm"
)

// ★ 修复 Warning: /v1 端点使用 OpenAI 格式错误响应
// 替代通用的 middleware.APIKeyRequired，确保认证错误也是 OpenAI 兼容格式
func RelayAPIKeyRequired(db *gorm.DB) gin.HandlerFunc {
    return func(c *gin.Context) {
        rawToken := extractAPIKey(c)
        if rawToken == "" {
            c.AbortWithStatusJSON(http.StatusUnauthorized, dto.OpenAIErrorResponse{
                Error: dto.OpenAIErrorDetail{
                    Message: "API key is required. Pass it via Authorization: Bearer <key> or X-API-Key header.",
                    Type:    "authentication_error",
                    Code:    "missing_api_key",
                },
            })
            return
        }

        digest := sha256.Sum256([]byte(rawToken))
        secretHash := hex.EncodeToString(digest[:])

        var token model.AccessToken
        if err := db.Where("secret_hash = ?", secretHash).First(&token).Error; err != nil {
            c.AbortWithStatusJSON(http.StatusUnauthorized, dto.OpenAIErrorResponse{
                Error: dto.OpenAIErrorDetail{
                    Message: "Invalid API key provided.",
                    Type:    "authentication_error",
                    Code:    "invalid_api_key",
                },
            })
            return
        }

        if token.IsDisabled {
            c.AbortWithStatusJSON(http.StatusForbidden, dto.OpenAIErrorResponse{
                Error: dto.OpenAIErrorDetail{
                    Message: "This API key has been disabled.",
                    Type:    "authentication_error",
                    Code:    "api_key_disabled",
                },
            })
            return
        }

        if token.ExpiresAt != nil && token.ExpiresAt.Before(time.Now()) {
            c.AbortWithStatusJSON(http.StatusForbidden, dto.OpenAIErrorResponse{
                Error: dto.OpenAIErrorDetail{
                    Message: "This API key has expired.",
                    Type:    "authentication_error",
                    Code:    "api_key_expired",
                },
            })
            return
        }

        c.Set(middleware.ContextAccessTokenID, token.ID)
        c.Set(middleware.ContextAccessTokenUserID, token.UserID)
        c.Next()
    }
}

func extractAPIKey(c *gin.Context) string {
    if key := strings.TrimSpace(c.GetHeader("X-API-Key")); key != "" {
        return key
    }
    auth := c.GetHeader("Authorization")
    if auth == "" {
        return ""
    }
    parts := strings.SplitN(strings.TrimSpace(auth), " ", 2)
    if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
        return strings.TrimSpace(parts[1])
    }
    return ""
}
```

---

## 11. 现有文件修改

### routes.go 修改

```go
// 变更前:
relayHandler := relay.NewHandler(db)
relayGroup := engine.Group("/v1")
relayGroup.Use(middleware.RateLimit(...))
relayGroup.Use(middleware.APIKeyRequired(db))
relayGroup.POST("/chat/completions", relayHandler.ChatCompletions)

// 变更后:
relayService := relay.NewService(db) // 工厂方法，内部创建所有子组件
relayHandler := relay.NewHandler(db, relayService)
relayGroup := engine.Group("/v1")
relayGroup.Use(middleware.RateLimit(cfg.Security.RateLimitRPS, cfg.Security.RateLimitBurst))
relayGroup.Use(relay.RelayAPIKeyRequired(db))  // ★ 使用 OpenAI 格式认证中间件
relayGroup.POST("/chat/completions", relayHandler.ChatCompletions)
```

### 新增 relay.NewService 工厂方法

```go
// server/internal/modules/relay/service.go
func NewService(db *gorm.DB) *RelayExecutor {
    router := NewModelRouter(db)
    selector := NewChannelSelector()
    sender := NewHTTPSender()
    registry := providers.NewRegistry()
    return NewRelayExecutor(router, selector, sender, registry)
}
```

### app.go 无需修改

`NewEngine` 的签名不变（仍接收 `cfg, db`），所有 relay 组件的初始化封装在 `relay.NewService(db)` 中。

---

## 12. 实施顺序

| 步骤 | 文件 | 内容 |
|------|------|------|
| 1 | `dto/openai.go` | OpenAI DTO（含 json.RawMessage Content） |
| 2 | `dto/anthropic.go` | Anthropic DTO（含 temperature/top_p/stop_sequences） |
| 3 | `adapter.go` | ProviderAdapter 接口 + ChatRequest/ChatResponse + Message.ContentAsText |
| 4 | `errors.go` | RelayError + UpstreamError + ClassifyError 三类策略 |
| 5 | `providers/openai.go` | OpenAI adapter（含 BuildHeaders） |
| 6 | `providers/anthropic.go` | Anthropic adapter（含格式转换 + BuildHeaders） |
| 7 | `providers/registry.go` | Provider 注册表 |
| 8 | `sender.go` | Sender 接口 + HTTPSender 实现 |
| 9 | `router.go` | ModelRouter（精确匹配） |
| 10 | `selector.go` | ChannelSelector（加权轮询 + fingerprint 校验） |
| 11 | `executor.go` | RelayExecutor（三类错误 + 重试 + 换渠道） |
| 12 | `middleware.go` | RelayAPIKeyRequired（OpenAI 格式认证） |
| 13 | `handler.go` | Handler（stream 拦截 + body 限制 + last_used_at） |
| 14 | `service.go` | NewService 工厂方法 |
| 15 | 修改 `routes.go` | 替换 relay 初始化和中间件 |

---

## 13. 安全备忘

- 上游 API Key 当前明文存储，Future TODO 加密存储
- 日志中不得打印上游请求的 Authorization / x-api-key Header
- 渠道列表 API 不返回完整 API Key（已有代码已实现）
- 请求体限制 10MB
- 上游响应读取限制 10MB
