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

// RelayAPIKeyRequired is the /v1 endpoint auth middleware.
// Unlike the generic APIKeyRequired, it returns errors in OpenAI-compatible format.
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
