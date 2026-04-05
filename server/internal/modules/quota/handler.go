package quota

import (
	"errors"
	"net/http"

	"github.com/example/aall-api/server/internal/http/response"
	"github.com/example/aall-api/server/internal/model"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Handler struct {
	db *gorm.DB
}

type adjustRequest struct {
	UserID uint   `json:"user_id"`
	Delta  int64  `json:"delta"`
	Reason string `json:"reason"`
}

func NewHandler(db *gorm.DB) *Handler {
	return &Handler{db: db}
}

func (h *Handler) Adjust(c *gin.Context) {
	var req adjustRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "invalid_payload", "Request body is invalid")
		return
	}

	if req.UserID == 0 || req.Delta == 0 {
		response.Error(c, http.StatusBadRequest, "invalid_adjustment", "User ID and delta are required")
		return
	}

	var updatedQuota int64
	err := h.db.Transaction(func(tx *gorm.DB) error {
		var user model.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&user, req.UserID).Error; err != nil {
			return err
		}

		if user.Quota+req.Delta < 0 {
			return errors.New("insufficient_quota")
		}

		user.Quota += req.Delta
		updatedQuota = user.Quota

		if err := tx.Save(&user).Error; err != nil {
			return err
		}

		ledger := model.QuotaLedger{
			UserID:      user.ID,
			Delta:       req.Delta,
			Type:        "admin_adjustment",
			Description: req.Reason,
		}
		return tx.Create(&ledger).Error
	})
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.Error(c, http.StatusNotFound, "user_not_found", "User was not found")
			return
		}
		if err.Error() == "insufficient_quota" {
			response.Error(c, http.StatusConflict, "insufficient_quota", "Adjustment would make quota negative")
			return
		}
		response.Error(c, http.StatusInternalServerError, "adjust_quota_failed", "Failed to adjust quota")
		return
	}

	response.JSON(c, http.StatusOK, gin.H{
		"user_id": req.UserID,
		"quota":   updatedQuota,
	})
}
