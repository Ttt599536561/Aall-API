package middleware

import (
	"net/http"
	"strings"

	"github.com/example/aall-api/server/internal/http/response"
	"github.com/example/aall-api/server/internal/model"
	"github.com/example/aall-api/server/internal/security"
	"github.com/gin-gonic/gin"
)

const (
	ContextUserID            = "auth.user_id"
	ContextUserRole          = "auth.user_role"
	ContextAccessTokenID     = "auth.access_token_id"
	ContextAccessTokenUserID = "auth.access_token_user_id"
)

func AuthRequired(jwtManager *security.JWTManager) gin.HandlerFunc {
	return func(c *gin.Context) {
		tokenString := bearerToken(c.GetHeader("Authorization"))
		if tokenString == "" {
			response.Error(c, http.StatusUnauthorized, "missing_authorization", "Authorization header is required")
			return
		}

		claims, err := jwtManager.Parse(tokenString)
		if err != nil {
			response.Error(c, http.StatusUnauthorized, "invalid_token", "JWT token is invalid or expired")
			return
		}

		c.Set(ContextUserID, claims.UserID)
		c.Set(ContextUserRole, claims.Role)
		c.Next()
	}
}

func AdminRequired() gin.HandlerFunc {
	return func(c *gin.Context) {
		role, _ := c.Get(ContextUserRole)
		if role != model.RoleAdmin {
			response.Error(c, http.StatusForbidden, "forbidden", "Admin access is required")
			return
		}
		c.Next()
	}
}

func CurrentUserID(c *gin.Context) (uint, bool) {
	value, exists := c.Get(ContextUserID)
	if !exists {
		return 0, false
	}

	id, ok := value.(uint)
	return id, ok
}

func CurrentUserRole(c *gin.Context) string {
	value, exists := c.Get(ContextUserRole)
	if !exists {
		return ""
	}

	role, _ := value.(string)
	return role
}

func CurrentAccessTokenID(c *gin.Context) (uint, bool) {
	value, exists := c.Get(ContextAccessTokenID)
	if !exists {
		return 0, false
	}

	id, ok := value.(uint)
	return id, ok
}

func bearerToken(header string) string {
	if header == "" {
		return ""
	}

	parts := strings.SplitN(strings.TrimSpace(header), " ", 2)
	if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
		return strings.TrimSpace(parts[1])
	}
	return ""
}

