package middleware

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
	"time"

	"github.com/example/aall-api/server/internal/http/response"
	"github.com/example/aall-api/server/internal/model"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func APIKeyRequired(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		rawToken := strings.TrimSpace(c.GetHeader("X-API-Key"))
		if rawToken == "" {
			rawToken = bearerToken(c.GetHeader("Authorization"))
		}

		if rawToken == "" {
			response.Error(c, http.StatusUnauthorized, "missing_api_key", "X-API-Key or Bearer token is required")
			return
		}

		digest := sha256.Sum256([]byte(rawToken))
		secretHash := hex.EncodeToString(digest[:])

		var token model.AccessToken
		if err := db.Where("secret_hash = ?", secretHash).First(&token).Error; err != nil {
			response.Error(c, http.StatusUnauthorized, "invalid_api_key", "API key was not found")
			return
		}

		if token.IsDisabled {
			response.Error(c, http.StatusForbidden, "token_disabled", "API key has been disabled")
			return
		}

		if token.ExpiresAt != nil && token.ExpiresAt.Before(time.Now()) {
			response.Error(c, http.StatusForbidden, "token_expired", "API key has expired")
			return
		}

		c.Set(ContextAccessTokenID, token.ID)
		c.Set(ContextAccessTokenUserID, token.UserID)
		c.Next()
	}
}

