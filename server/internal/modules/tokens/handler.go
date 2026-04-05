package tokens

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strconv"
	"time"

	"github.com/example/aall-api/server/internal/http/response"
	"github.com/example/aall-api/server/internal/middleware"
	"github.com/example/aall-api/server/internal/model"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type Handler struct {
	db *gorm.DB
}

type createRequest struct {
	Name       string     `json:"name"`
	QuotaLimit int64      `json:"quota_limit"`
	ExpiresAt  *time.Time `json:"expires_at"`
}

func NewHandler(db *gorm.DB) *Handler {
	return &Handler{db: db}
}

func (h *Handler) List(c *gin.Context) {
	userID, ok := middleware.CurrentUserID(c)
	if !ok {
		response.Error(c, http.StatusUnauthorized, "missing_user", "Authenticated user is missing")
		return
	}

	var tokens []model.AccessToken
	if err := h.db.Where("user_id = ?", userID).Order("created_at desc").Find(&tokens).Error; err != nil {
		response.Error(c, http.StatusInternalServerError, "list_tokens_failed", "Failed to load API keys")
		return
	}

	items := make([]gin.H, 0, len(tokens))
	for _, token := range tokens {
		items = append(items, serializeToken(token))
	}

	response.JSON(c, http.StatusOK, gin.H{"items": items})
}

func (h *Handler) Create(c *gin.Context) {
	userID, ok := middleware.CurrentUserID(c)
	if !ok {
		response.Error(c, http.StatusUnauthorized, "missing_user", "Authenticated user is missing")
		return
	}

	var req createRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "invalid_payload", "Request body is invalid")
		return
	}

	fullToken, prefix, secretHash, err := generateTokenSecret()
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "generate_token_failed", "Failed to generate API key")
		return
	}

	name := req.Name
	if name == "" {
		name = "Default Token"
	}

	accessToken := model.AccessToken{
		UserID:     userID,
		Name:       name,
		Prefix:     prefix,
		SecretHash: secretHash,
		QuotaLimit: req.QuotaLimit,
		ExpiresAt:  req.ExpiresAt,
	}

	if err := h.db.Create(&accessToken).Error; err != nil {
		response.Error(c, http.StatusInternalServerError, "create_token_failed", "Failed to create API key")
		return
	}

	payload := serializeToken(accessToken)
	payload["token"] = fullToken

	response.JSON(c, http.StatusCreated, gin.H{"token": payload})
}

func (h *Handler) Delete(c *gin.Context) {
	userID, ok := middleware.CurrentUserID(c)
	if !ok {
		response.Error(c, http.StatusUnauthorized, "missing_user", "Authenticated user is missing")
		return
	}

	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid_token_id", "Token ID must be numeric")
		return
	}

	if err := h.db.Where("id = ? AND user_id = ?", id, userID).Delete(&model.AccessToken{}).Error; err != nil {
		response.Error(c, http.StatusInternalServerError, "delete_token_failed", "Failed to delete API key")
		return
	}

	response.JSON(c, http.StatusOK, gin.H{"deleted": id})
}

func generateTokenSecret() (string, string, string, error) {
	secret := make([]byte, 24)
	if _, err := rand.Read(secret); err != nil {
		return "", "", "", err
	}

	raw := "sk_aall_" + hex.EncodeToString(secret)
	prefix := raw[:16]
	hash := sha256.Sum256([]byte(raw))

	return raw, prefix, hex.EncodeToString(hash[:]), nil
}

func serializeToken(token model.AccessToken) gin.H {
	return gin.H{
		"id":           token.ID,
		"name":         token.Name,
		"prefix":       token.Prefix,
		"quota_limit":  token.QuotaLimit,
		"used_quota":   token.UsedQuota,
		"expires_at":   token.ExpiresAt,
		"last_used_at": token.LastUsedAt,
		"is_disabled":  token.IsDisabled,
		"created_at":   token.CreatedAt.Format(time.RFC3339),
	}
}
