package dashboard

import (
	"net/http"

	"github.com/example/aall-api/server/internal/http/response"
	"github.com/example/aall-api/server/internal/middleware"
	"github.com/example/aall-api/server/internal/model"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type Handler struct {
	db *gorm.DB
}

func NewHandler(db *gorm.DB) *Handler {
	return &Handler{db: db}
}

func (h *Handler) Overview(c *gin.Context) {
	userID, _ := middleware.CurrentUserID(c)
	role := middleware.CurrentUserRole(c)

	if role == model.RoleAdmin {
		h.adminOverview(c)
		return
	}

	h.userOverview(c, userID)
}

func (h *Handler) adminOverview(c *gin.Context) {
	var totalUsers int64
	var totalTokens int64
	var totalChannels int64
	var readyCodes int64

	h.db.Model(&model.User{}).Count(&totalUsers)
	h.db.Model(&model.AccessToken{}).Count(&totalTokens)
	h.db.Model(&model.Channel{}).Where("status = ?", model.ChannelStatusHealthy).Count(&totalChannels)
	h.db.Model(&model.RedeemCode{}).Where("status = ?", model.RedeemStatusReady).Count(&readyCodes)

	response.JSON(c, http.StatusOK, gin.H{
		"viewer_role": "admin",
		"metrics": gin.H{
			"total_users":      totalUsers,
			"active_tokens":    totalTokens,
			"healthy_channels": totalChannels,
			"ready_redeem":     readyCodes,
		},
		"request_trend": []gin.H{
			{"label": "Mon", "value": 42},
			{"label": "Tue", "value": 57},
			{"label": "Wed", "value": 64},
			{"label": "Thu", "value": 61},
			{"label": "Fri", "value": 79},
		},
	})
}

func (h *Handler) userOverview(c *gin.Context, userID uint) {
	var user model.User
	var tokenCount int64

	if err := h.db.First(&user, userID).Error; err != nil {
		response.Error(c, http.StatusNotFound, "user_not_found", "User was not found")
		return
	}

	h.db.Model(&model.AccessToken{}).Where("user_id = ?", userID).Count(&tokenCount)

	response.JSON(c, http.StatusOK, gin.H{
		"viewer_role": "user",
		"metrics": gin.H{
			"quota":       user.Quota,
			"token_count": tokenCount,
		},
		"request_trend": []gin.H{
			{"label": "Mon", "value": 12},
			{"label": "Tue", "value": 18},
			{"label": "Wed", "value": 9},
			{"label": "Thu", "value": 22},
			{"label": "Fri", "value": 15},
		},
	})
}

