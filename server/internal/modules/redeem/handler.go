package redeem

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/example/aall-api/server/internal/http/response"
	"github.com/example/aall-api/server/internal/middleware"
	"github.com/example/aall-api/server/internal/model"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Handler struct {
	db *gorm.DB
}

type createBatchRequest struct {
	Count     int        `json:"count"`
	Quota     int64      `json:"quota"`
	ExpiresAt *time.Time `json:"expires_at"`
}

type claimRequest struct {
	Code string `json:"code"`
}

func NewHandler(db *gorm.DB) *Handler {
	return &Handler{db: db}
}

func (h *Handler) CreateBatch(c *gin.Context) {
	adminID, ok := middleware.CurrentUserID(c)
	if !ok {
		response.Error(c, http.StatusUnauthorized, "missing_user", "Authenticated user is missing")
		return
	}

	var req createBatchRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "invalid_payload", "Request body is invalid")
		return
	}

	if req.Count <= 0 || req.Count > 200 || req.Quota <= 0 {
		response.Error(c, http.StatusBadRequest, "invalid_batch", "Count must be 1-200 and quota must be positive")
		return
	}

	batchID := uuid.NewString()
	records := make([]model.RedeemCode, 0, req.Count)
	codes := make([]string, 0, req.Count)

	for i := 0; i < req.Count; i++ {
		code, err := generateRedeemCode()
		if err != nil {
			response.Error(c, http.StatusInternalServerError, "generate_redeem_code_failed", "Failed to generate redeem code")
			return
		}

		records = append(records, model.RedeemCode{
			Code:      code,
			BatchID:   batchID,
			Quota:     req.Quota,
			Status:    model.RedeemStatusReady,
			ExpiresAt: req.ExpiresAt,
			CreatedBy: &adminID,
		})
		codes = append(codes, code)
	}

	if err := h.db.Create(&records).Error; err != nil {
		response.Error(c, http.StatusInternalServerError, "create_redeem_codes_failed", "Failed to create redeem code batch")
		return
	}

	response.JSON(c, http.StatusCreated, gin.H{
		"batch_id": batchID,
		"codes":    codes,
	})
}

func (h *Handler) Claim(c *gin.Context) {
	userID, ok := middleware.CurrentUserID(c)
	if !ok {
		response.Error(c, http.StatusUnauthorized, "missing_user", "Authenticated user is missing")
		return
	}

	var req claimRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "invalid_payload", "Request body is invalid")
		return
	}

	code := strings.TrimSpace(req.Code)
	if code == "" {
		response.Error(c, http.StatusBadRequest, "invalid_code", "Redeem code is required")
		return
	}

	err := h.db.Transaction(func(tx *gorm.DB) error {
		var redeemCode model.RedeemCode
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("code = ?", code).First(&redeemCode).Error; err != nil {
			return err
		}

		if redeemCode.Status != model.RedeemStatusReady {
			return errors.New("redeem_code_not_ready")
		}
		if redeemCode.ExpiresAt != nil && redeemCode.ExpiresAt.Before(time.Now()) {
			return errors.New("redeem_code_expired")
		}

		var user model.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&user, userID).Error; err != nil {
			return err
		}

		now := time.Now()
		user.Quota += redeemCode.Quota
		redeemCode.Status = model.RedeemStatusClaimed
		redeemCode.RedeemedAt = &now
		redeemCode.RedeemedBy = &userID

		if err := tx.Save(&user).Error; err != nil {
			return err
		}
		if err := tx.Save(&redeemCode).Error; err != nil {
			return err
		}

		ledger := model.QuotaLedger{
			UserID:      userID,
			Delta:       redeemCode.Quota,
			Type:        "redeem",
			Description: "Redeemed code " + redeemCode.Code,
		}

		return tx.Create(&ledger).Error
	})
	if err != nil {
		switch err.Error() {
		case "redeem_code_not_ready":
			response.Error(c, http.StatusConflict, "redeem_code_used", "Redeem code has already been claimed")
		case "redeem_code_expired":
			response.Error(c, http.StatusGone, "redeem_code_expired", "Redeem code has expired")
		default:
			if errors.Is(err, gorm.ErrRecordNotFound) {
				response.Error(c, http.StatusNotFound, "redeem_code_not_found", "Redeem code was not found")
				return
			}
			response.Error(c, http.StatusInternalServerError, "claim_redeem_code_failed", "Failed to claim redeem code")
		}
		return
	}

	response.JSON(c, http.StatusOK, gin.H{
		"claimed": true,
		"code":    code,
	})
}

func generateRedeemCode() (string, error) {
	buffer := make([]byte, 8)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}

	return "RC-" + strings.ToUpper(hex.EncodeToString(buffer)), nil
}

