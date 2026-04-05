package channels

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/example/aall-api/server/internal/http/response"
	"github.com/example/aall-api/server/internal/model"
	"github.com/example/aall-api/server/internal/security"
	"github.com/gin-gonic/gin"
)

type Handler struct {
	store         ChannelStore
	encryptionKey []byte
	tester        *ChannelTester
}

type createRequest struct {
	Name     string   `json:"name"`
	Provider string   `json:"provider"`
	BaseURL  string   `json:"base_url"`
	APIKeys  []string `json:"api_keys"`
	Models   string   `json:"models"`
	Weight   int      `json:"weight"`
	Status   string   `json:"status"`
}

type updateRequest struct {
	Name     *string   `json:"name"`
	Provider *string   `json:"provider"`
	BaseURL  *string   `json:"base_url"`
	APIKeys  *[]string `json:"api_keys"`
	Models   *string   `json:"models"`
	Weight   *int      `json:"weight"`
	Status   *string   `json:"status"`
}

func NewHandler(store ChannelStore, encryptionKey []byte) *Handler {
	return &Handler{
		store:         store,
		encryptionKey: encryptionKey,
		tester:        NewChannelTester(encryptionKey),
	}
}

// Create creates a new channel with encrypted API keys.
func (h *Handler) Create(c *gin.Context) {
	var req createRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "invalid_payload", "Request body is invalid")
		return
	}

	req.Name = strings.TrimSpace(req.Name)
	req.Provider = strings.TrimSpace(strings.ToLower(req.Provider))
	req.BaseURL = strings.TrimSpace(req.BaseURL)

	if req.Name == "" {
		response.Error(c, http.StatusBadRequest, "invalid_channel", "Name is required")
		return
	}
	if !isValidProvider(req.Provider) {
		response.Error(c, http.StatusBadRequest, "invalid_provider", "Provider must be one of: openai, anthropic, gemini, deepseek, glm, qwen, kimi, minimax")
		return
	}
	if err := validateBaseURL(req.BaseURL); err != nil {
		response.Error(c, http.StatusBadRequest, "invalid_base_url", err.Error())
		return
	}
	if len(req.APIKeys) == 0 {
		response.Error(c, http.StatusBadRequest, "invalid_api_keys", "At least one API key is required")
		return
	}

	weight := req.Weight
	if weight <= 0 {
		weight = 1
	}
	if weight > 100 {
		response.Error(c, http.StatusBadRequest, "invalid_weight", "Weight must be between 1 and 100")
		return
	}

	status := req.Status
	if status == "" {
		status = model.StatusActive
	}
	if status != model.StatusActive && status != model.StatusDisabled {
		response.Error(c, http.StatusBadRequest, "invalid_status", "Status must be 'active' or 'disabled'")
		return
	}

	encrypted, err := encryptAPIKeys(req.APIKeys, h.encryptionKey)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "encrypt_failed", "Failed to secure API keys")
		return
	}

	channel := model.Channel{
		Name:            req.Name,
		Provider:        req.Provider,
		BaseURL:         strings.TrimRight(req.BaseURL, "/"),
		APIKeys:         encrypted,
		SupportedModels: strings.TrimSpace(req.Models),
		Weight:          weight,
		Status:          status,
	}

	if err := h.store.Create(&channel); err != nil {
		response.Error(c, http.StatusInternalServerError, "create_channel_failed", "Failed to create channel")
		return
	}

	response.JSON(c, http.StatusCreated, gin.H{"channel": h.serializeChannel(channel)})
}

// List returns a paginated list of channels with masked keys.
func (h *Handler) List(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	perPage, _ := strconv.Atoi(c.DefaultQuery("per_page", "20"))

	if page < 1 {
		page = 1
	}
	if perPage < 1 {
		perPage = 20
	}
	if perPage > 100 {
		perPage = 100
	}

	channels, total, err := h.store.List(page, perPage)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "list_channels_failed", "Failed to load channels")
		return
	}

	items := make([]gin.H, 0, len(channels))
	for _, ch := range channels {
		items = append(items, h.serializeChannel(ch))
	}

	response.JSON(c, http.StatusOK, gin.H{
		"items":    items,
		"total":    total,
		"page":     page,
		"per_page": perPage,
	})
}

// GetByID returns a single channel by ID.
func (h *Handler) GetByID(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid_channel_id", "Channel ID must be numeric")
		return
	}

	channel, err := h.store.FindByID(uint(id))
	if err != nil {
		response.Error(c, http.StatusNotFound, "channel_not_found", "Channel was not found")
		return
	}

	response.JSON(c, http.StatusOK, gin.H{"channel": h.serializeChannel(*channel)})
}

// Update updates an existing channel.
func (h *Handler) Update(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid_channel_id", "Channel ID must be numeric")
		return
	}

	var req updateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "invalid_payload", "Request body is invalid")
		return
	}

	channel, err := h.store.FindByID(uint(id))
	if err != nil {
		response.Error(c, http.StatusNotFound, "channel_not_found", "Channel was not found")
		return
	}

	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if name == "" {
			response.Error(c, http.StatusBadRequest, "invalid_name", "Name cannot be empty")
			return
		}
		channel.Name = name
	}

	if req.Provider != nil {
		provider := strings.TrimSpace(strings.ToLower(*req.Provider))
		if !isValidProvider(provider) {
			response.Error(c, http.StatusBadRequest, "invalid_provider", "Provider must be one of: openai, anthropic, gemini, deepseek, glm, qwen, kimi, minimax")
			return
		}
		channel.Provider = provider
	}

	if req.BaseURL != nil {
		baseURL := strings.TrimSpace(*req.BaseURL)
		if err := validateBaseURL(baseURL); err != nil {
			response.Error(c, http.StatusBadRequest, "invalid_base_url", err.Error())
			return
		}
		channel.BaseURL = strings.TrimRight(baseURL, "/")
	}

	if req.APIKeys != nil {
		if len(*req.APIKeys) == 0 {
			response.Error(c, http.StatusBadRequest, "invalid_api_keys", "At least one API key is required")
			return
		}
		encrypted, err := encryptAPIKeys(*req.APIKeys, h.encryptionKey)
		if err != nil {
			response.Error(c, http.StatusInternalServerError, "encrypt_failed", "Failed to secure API keys")
			return
		}
		channel.APIKeys = encrypted
	}

	if req.Models != nil {
		channel.SupportedModels = strings.TrimSpace(*req.Models)
	}

	if req.Weight != nil {
		w := *req.Weight
		if w < 1 || w > 100 {
			response.Error(c, http.StatusBadRequest, "invalid_weight", "Weight must be between 1 and 100")
			return
		}
		channel.Weight = w
	}

	if req.Status != nil {
		s := strings.TrimSpace(*req.Status)
		if s != model.StatusActive && s != model.StatusDisabled {
			response.Error(c, http.StatusBadRequest, "invalid_status", "Status must be 'active' or 'disabled'")
			return
		}
		channel.Status = s
	}

	if err := h.store.Update(channel); err != nil {
		response.Error(c, http.StatusInternalServerError, "update_channel_failed", "Failed to update channel")
		return
	}

	response.JSON(c, http.StatusOK, gin.H{"channel": h.serializeChannel(*channel)})
}

// Delete removes a channel.
func (h *Handler) Delete(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid_channel_id", "Channel ID must be numeric")
		return
	}

	if _, err := h.store.FindByID(uint(id)); err != nil {
		response.Error(c, http.StatusNotFound, "channel_not_found", "Channel was not found")
		return
	}

	if err := h.store.Delete(uint(id)); err != nil {
		response.Error(c, http.StatusInternalServerError, "delete_channel_failed", "Failed to delete channel")
		return
	}

	response.JSON(c, http.StatusOK, gin.H{"message": "渠道已删除"})
}

// TestChannel tests connectivity of a channel by sending a minimal request.
func (h *Handler) TestChannel(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid_channel_id", "Channel ID must be numeric")
		return
	}

	channel, err := h.store.FindByID(uint(id))
	if err != nil {
		response.Error(c, http.StatusNotFound, "channel_not_found", "Channel was not found")
		return
	}

	result := h.tester.Test(channel)

	response.JSON(c, http.StatusOK, gin.H{
		"success":    result.Success,
		"latency_ms": result.LatencyMs,
		"error":      result.Error,
	})
}

// Models returns a deduplicated list of models from all active channels.
func (h *Handler) Models(c *gin.Context) {
	channels, err := h.store.ListAllActive()
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "list_models_failed", "Failed to load models")
		return
	}

	seen := make(map[string]bool)
	var models []gin.H

	for _, ch := range channels {
		if strings.TrimSpace(ch.SupportedModels) == "" {
			continue
		}
		for _, m := range strings.Split(ch.SupportedModels, ",") {
			m = strings.TrimSpace(m)
			if m != "" && !seen[m] {
				seen[m] = true
				models = append(models, gin.H{"id": m})
			}
		}
	}

	if models == nil {
		models = []gin.H{}
	}

	response.JSON(c, http.StatusOK, gin.H{"models": models})
}

// Templates returns preset model templates for all providers.
func (h *Handler) Templates(c *gin.Context) {
	templates := make(gin.H, len(ProviderModelTemplates))
	for provider, models := range ProviderModelTemplates {
		templates[provider] = gin.H{
			"models":   models,
			"base_url": ProviderDefaultBaseURLs[provider],
		}
	}

	response.JSON(c, http.StatusOK, gin.H{"templates": templates})
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func (h *Handler) serializeChannel(ch model.Channel) gin.H {
	maskedKeys := h.decryptAndMaskKeys(ch.APIKeys)
	models := []string{}
	if strings.TrimSpace(ch.SupportedModels) != "" {
		for _, m := range strings.Split(ch.SupportedModels, ",") {
			m = strings.TrimSpace(m)
			if m != "" {
				models = append(models, m)
			}
		}
	}

	return gin.H{
		"id":            ch.ID,
		"name":          ch.Name,
		"provider":      ch.Provider,
		"base_url":      ch.BaseURL,
		"api_keys":      maskedKeys,
		"api_key_count": len(maskedKeys),
		"models":        models,
		"weight":        ch.Weight,
		"status":        ch.Status,
		"created_at":    ch.CreatedAt.Format(time.RFC3339),
	}
}

func (h *Handler) decryptAndMaskKeys(encrypted string) []string {
	if encrypted == "" {
		return []string{}
	}

	decrypted, err := security.DecryptString(encrypted, h.encryptionKey)
	if err != nil {
		return []string{"***"}
	}

	var keys []string
	if err := json.Unmarshal([]byte(decrypted), &keys); err != nil {
		return []string{"***"}
	}

	masked := make([]string, len(keys))
	for i, k := range keys {
		masked[i] = maskKey(k)
	}
	return masked
}

func maskKey(key string) string {
	if len(key) <= 10 {
		return "***"
	}
	return key[:3] + "***" + key[len(key)-4:]
}

func encryptAPIKeys(keys []string, encKey []byte) (string, error) {
	data, err := json.Marshal(keys)
	if err != nil {
		return "", err
	}
	return security.EncryptString(string(data), encKey)
}

func validateBaseURL(rawURL string) error {
	if rawURL == "" {
		return &validationError{"Base URL is required"}
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return &validationError{"Base URL format is invalid"}
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return &validationError{"Base URL must use http or https scheme"}
	}
	if u.Host == "" {
		return &validationError{"Base URL must have a host"}
	}
	return nil
}

type validationError struct {
	msg string
}

func (e *validationError) Error() string {
	return e.msg
}
