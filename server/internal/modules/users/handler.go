package users

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/example/aall-api/server/internal/http/response"
	"github.com/example/aall-api/server/internal/middleware"
	"github.com/example/aall-api/server/internal/model"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
)

// UserAdminStore abstracts database operations for admin user management.
type UserAdminStore interface {
	ListUsers(page, perPage int) ([]model.User, int64, error)
	FindUserByID(id uint) (*model.User, error)
	UpdateUser(user *model.User) error
	DeleteUser(id uint) error
	TopUpBalance(userID uint, amount decimal.Decimal, description string, operatorID uint) error
}

type Handler struct {
	store UserAdminStore
}

type updateRequest struct {
	Name   *string `json:"name"`
	Role   *string `json:"role"`
	Status *string `json:"status"`
	Quota  *int64  `json:"quota"`
}

type topUpRequest struct {
	Amount      float64 `json:"amount"`
	Description string  `json:"description"`
}

func NewHandler(store UserAdminStore) *Handler {
	return &Handler{store: store}
}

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

	users, total, err := h.store.ListUsers(page, perPage)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "list_users_failed", "Failed to load users")
		return
	}

	items := make([]gin.H, 0, len(users))
	for _, user := range users {
		items = append(items, serializeUser(user))
	}

	response.JSON(c, http.StatusOK, gin.H{
		"items":    items,
		"total":    total,
		"page":     page,
		"per_page": perPage,
	})
}

func (h *Handler) Update(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid_user_id", "User ID must be numeric")
		return
	}

	var req updateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "invalid_payload", "Request body is invalid")
		return
	}

	user, err := h.store.FindUserByID(uint(id))
	if err != nil {
		response.Error(c, http.StatusNotFound, "user_not_found", "User was not found")
		return
	}

	if req.Name != nil {
		user.Name = strings.TrimSpace(*req.Name)
	}
	if req.Role != nil && strings.TrimSpace(*req.Role) != "" {
		role := strings.TrimSpace(*req.Role)
		if role != model.RoleUser && role != model.RoleAdmin {
			response.Error(c, http.StatusBadRequest, "invalid_role", "Role must be 'user' or 'admin'")
			return
		}
		user.Role = role
	}
	if req.Status != nil && strings.TrimSpace(*req.Status) != "" {
		status := strings.TrimSpace(*req.Status)
		if status != model.StatusActive && status != model.StatusDisabled {
			response.Error(c, http.StatusBadRequest, "invalid_status", "Status must be 'active' or 'disabled'")
			return
		}
		user.Status = status
	}
	if req.Quota != nil {
		user.Quota = *req.Quota
	}

	if err := h.store.UpdateUser(user); err != nil {
		response.Error(c, http.StatusInternalServerError, "save_user_failed", "Failed to update user")
		return
	}

	response.JSON(c, http.StatusOK, gin.H{"user": serializeUser(*user)})
}

func (h *Handler) Delete(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid_user_id", "User ID must be numeric")
		return
	}

	currentUserID, _ := middleware.CurrentUserID(c)
	if uint(id) == currentUserID {
		response.Error(c, http.StatusBadRequest, "cannot_delete_self", "You cannot delete your own account")
		return
	}

	if _, err := h.store.FindUserByID(uint(id)); err != nil {
		response.Error(c, http.StatusNotFound, "user_not_found", "User was not found")
		return
	}

	if err := h.store.DeleteUser(uint(id)); err != nil {
		response.Error(c, http.StatusInternalServerError, "delete_user_failed", "Failed to delete user")
		return
	}

	response.JSON(c, http.StatusOK, gin.H{"message": "用户已删除"})
}

func (h *Handler) TopUp(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid_user_id", "User ID must be numeric")
		return
	}

	var req topUpRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "invalid_payload", "Request body is invalid")
		return
	}

	amount := decimal.NewFromFloat(req.Amount)
	if amount.LessThanOrEqual(decimal.Zero) {
		response.Error(c, http.StatusBadRequest, "invalid_amount", "Amount must be greater than zero")
		return
	}

	if _, err := h.store.FindUserByID(uint(id)); err != nil {
		response.Error(c, http.StatusNotFound, "user_not_found", "User was not found")
		return
	}

	operatorID, _ := middleware.CurrentUserID(c)
	if err := h.store.TopUpBalance(uint(id), amount, req.Description, operatorID); err != nil {
		response.Error(c, http.StatusInternalServerError, "topup_failed", "Failed to top up balance")
		return
	}

	// Re-fetch updated user
	user, err := h.store.FindUserByID(uint(id))
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "fetch_user_failed", "Top-up succeeded but failed to fetch updated user")
		return
	}
	response.JSON(c, http.StatusOK, gin.H{"user": serializeUser(*user)})
}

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
