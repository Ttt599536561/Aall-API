package auth

import (
	"net/http"
	"strings"
	"time"

	"github.com/example/aall-api/server/internal/http/response"
	"github.com/example/aall-api/server/internal/middleware"
	"github.com/example/aall-api/server/internal/model"
	"github.com/example/aall-api/server/internal/security"
	"github.com/gin-gonic/gin"
)

// UserStore abstracts database operations for users.
type UserStore interface {
	FindByEmail(email string) (*model.User, error)
	FindByEmailUnscoped(email string) (*model.User, error)
	FindByID(id uint) (*model.User, error)
	CreateUser(user *model.User) error
	UpdateUser(user *model.User) error
}

type Handler struct {
	userStore    UserStore
	jwtManager   *security.JWTManager
	verifService *VerificationService
	adminEmail   string
	defaultTTL   time.Duration
	rememberTTL  time.Duration
}

type registerRequest struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
	Code     string `json:"code"`
}

type loginRequest struct {
	Email      string `json:"email"`
	Password   string `json:"password"`
	RememberMe bool   `json:"remember_me"`
}

type sendCodeRequest struct {
	Email   string `json:"email"`
	Purpose string `json:"purpose"`
}

type changePasswordRequest struct {
	OldPassword string `json:"old_password"`
	NewPassword string `json:"new_password"`
}

type updateProfileRequest struct {
	Name *string `json:"name"`
}

type rebindEmailRequest struct {
	Email string `json:"email"`
	Code  string `json:"code"`
}

func NewHandler(
	userStore UserStore,
	jwtManager *security.JWTManager,
	verifService *VerificationService,
	adminEmail string,
	defaultTTL time.Duration,
	rememberTTL time.Duration,
) *Handler {
	return &Handler{
		userStore:    userStore,
		jwtManager:   jwtManager,
		verifService: verifService,
		adminEmail:   strings.ToLower(strings.TrimSpace(adminEmail)),
		defaultTTL:   defaultTTL,
		rememberTTL:  rememberTTL,
	}
}

// SendCode sends a verification code to the given email (public, register only).
func (h *Handler) SendCode(c *gin.Context) {
	var req sendCodeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "invalid_payload", "Request body is invalid")
		return
	}

	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	if req.Email == "" || !strings.Contains(req.Email, "@") || !strings.Contains(req.Email, ".") {
		response.Error(c, http.StatusBadRequest, "invalid_email", "Email format is invalid")
		return
	}

	if req.Purpose != "register" {
		response.Error(c, http.StatusBadRequest, "invalid_purpose", "Purpose must be 'register' for this endpoint")
		return
	}

	// Check email not already registered (including soft-deleted)
	if _, err := h.userStore.FindByEmailUnscoped(req.Email); err == nil {
		response.Error(c, http.StatusConflict, "email_exists", "Email is already registered")
		return
	}

	if err := h.verifService.Create(req.Email, req.Purpose); err != nil {
		if strings.Contains(err.Error(), "cooldown") {
			response.Error(c, http.StatusTooManyRequests, "cooldown_active", "Please wait before requesting another code")
			return
		}
		response.Error(c, http.StatusInternalServerError, "send_email_failed", "Failed to send verification email")
		return
	}

	response.JSON(c, http.StatusOK, gin.H{"message": "验证码已发送"})
}

// Register creates a new user after verifying the email code.
func (h *Handler) Register(c *gin.Context) {
	var req registerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "invalid_payload", "Request body is invalid")
		return
	}

	req.Name = strings.TrimSpace(req.Name)
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	if req.Name == "" || req.Email == "" || req.Code == "" {
		response.Error(c, http.StatusBadRequest, "invalid_payload", "Name, email, and code are required")
		return
	}

	// Verify code
	if err := h.verifService.Verify(req.Email, req.Code, "register"); err != nil {
		response.Error(c, http.StatusBadRequest, "invalid_code", "Verification code is invalid or expired")
		return
	}

	// Validate password
	if err := ValidatePassword(req.Password); err != nil {
		response.Error(c, http.StatusBadRequest, "weak_password", err.Error())
		return
	}

	passwordHash, err := security.HashPassword(req.Password)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "password_hash_failed", "Failed to secure password")
		return
	}

	role := model.RoleUser
	if h.adminEmail != "" && req.Email == h.adminEmail {
		role = model.RoleAdmin
	}

	user := model.User{
		Name:          req.Name,
		Email:         req.Email,
		PasswordHash:  passwordHash,
		Role:          role,
		Status:        model.StatusActive,
		EmailVerified: true,
	}

	if err := h.userStore.CreateUser(&user); err != nil {
		if err == ErrEmailExists {
			response.Error(c, http.StatusConflict, "email_exists", "Email is already registered")
			return
		}
		response.Error(c, http.StatusInternalServerError, "create_user_failed", "Failed to create user")
		return
	}

	response.JSON(c, http.StatusCreated, gin.H{"user": serializeUser(user)})
}

// Login authenticates a user and returns a JWT token.
func (h *Handler) Login(c *gin.Context) {
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "invalid_payload", "Request body is invalid")
		return
	}

	email := strings.ToLower(strings.TrimSpace(req.Email))
	if email == "" || req.Password == "" {
		response.Error(c, http.StatusBadRequest, "invalid_credentials", "Email and password are required")
		return
	}

	user, err := h.userStore.FindByEmail(email)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, "invalid_credentials", "Email or password is incorrect")
		return
	}

	if !user.EmailVerified {
		response.Error(c, http.StatusForbidden, "email_not_verified", "Please verify your email before logging in")
		return
	}

	if user.Status != model.StatusActive {
		response.Error(c, http.StatusForbidden, "user_disabled", "Account is not active")
		return
	}

	if err := security.ComparePassword(user.PasswordHash, req.Password); err != nil {
		response.Error(c, http.StatusUnauthorized, "invalid_credentials", "Email or password is incorrect")
		return
	}

	ttl := h.defaultTTL
	if req.RememberMe {
		ttl = h.rememberTTL
	}

	token, err := h.jwtManager.IssueWithTTL(user.ID, user.Role, ttl)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "issue_token_failed", "Failed to issue JWT token")
		return
	}

	response.JSON(c, http.StatusOK, gin.H{
		"token": token,
		"user":  serializeUser(*user),
	})
}

// Me returns the current authenticated user.
func (h *Handler) Me(c *gin.Context) {
	userID, ok := middleware.CurrentUserID(c)
	if !ok {
		response.Error(c, http.StatusUnauthorized, "missing_user", "Authenticated user is missing")
		return
	}

	user, err := h.userStore.FindByID(userID)
	if err != nil {
		response.Error(c, http.StatusNotFound, "user_not_found", "User was not found")
		return
	}

	response.JSON(c, http.StatusOK, gin.H{"user": serializeUser(*user)})
}

// UpdateProfile updates the current user's name.
func (h *Handler) UpdateProfile(c *gin.Context) {
	userID, ok := middleware.CurrentUserID(c)
	if !ok {
		response.Error(c, http.StatusUnauthorized, "missing_user", "Authenticated user is missing")
		return
	}

	var req updateProfileRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "invalid_payload", "Request body is invalid")
		return
	}

	user, err := h.userStore.FindByID(userID)
	if err != nil {
		response.Error(c, http.StatusNotFound, "user_not_found", "User was not found")
		return
	}

	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if name == "" {
			response.Error(c, http.StatusBadRequest, "invalid_name", "Name cannot be empty")
			return
		}
		user.Name = name
	}

	if err := h.userStore.UpdateUser(user); err != nil {
		response.Error(c, http.StatusInternalServerError, "update_failed", "Failed to update profile")
		return
	}

	response.JSON(c, http.StatusOK, gin.H{"user": serializeUser(*user)})
}

// ChangePassword changes the user's password after verifying the old one.
func (h *Handler) ChangePassword(c *gin.Context) {
	userID, ok := middleware.CurrentUserID(c)
	if !ok {
		response.Error(c, http.StatusUnauthorized, "missing_user", "Authenticated user is missing")
		return
	}

	var req changePasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "invalid_payload", "Request body is invalid")
		return
	}

	user, err := h.userStore.FindByID(userID)
	if err != nil {
		response.Error(c, http.StatusNotFound, "user_not_found", "User was not found")
		return
	}

	if err := security.ComparePassword(user.PasswordHash, req.OldPassword); err != nil {
		response.Error(c, http.StatusUnauthorized, "wrong_password", "Old password is incorrect")
		return
	}

	if err := ValidatePassword(req.NewPassword); err != nil {
		response.Error(c, http.StatusBadRequest, "weak_password", err.Error())
		return
	}

	newHash, err := security.HashPassword(req.NewPassword)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "password_hash_failed", "Failed to secure password")
		return
	}

	user.PasswordHash = newHash
	if err := h.userStore.UpdateUser(user); err != nil {
		response.Error(c, http.StatusInternalServerError, "update_failed", "Failed to update password")
		return
	}

	response.JSON(c, http.StatusOK, gin.H{"message": "密码已修改"})
}

// RebindEmailSendCode sends a verification code for email rebinding (requires auth).
func (h *Handler) RebindEmailSendCode(c *gin.Context) {
	_, ok := middleware.CurrentUserID(c)
	if !ok {
		response.Error(c, http.StatusUnauthorized, "missing_user", "Authenticated user is missing")
		return
	}

	var req struct {
		Email string `json:"email"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "invalid_payload", "Request body is invalid")
		return
	}

	email := strings.ToLower(strings.TrimSpace(req.Email))
	if email == "" || !strings.Contains(email, "@") || !strings.Contains(email, ".") {
		response.Error(c, http.StatusBadRequest, "invalid_email", "Email format is invalid")
		return
	}

	// Check email not taken
	if _, err := h.userStore.FindByEmailUnscoped(email); err == nil {
		response.Error(c, http.StatusConflict, "email_exists", "Email is already in use")
		return
	}

	if err := h.verifService.Create(email, "rebind_email"); err != nil {
		if strings.Contains(err.Error(), "cooldown") {
			response.Error(c, http.StatusTooManyRequests, "cooldown_active", "Please wait before requesting another code")
			return
		}
		response.Error(c, http.StatusInternalServerError, "send_email_failed", "Failed to send verification email")
		return
	}

	response.JSON(c, http.StatusOK, gin.H{"message": "验证码已发送"})
}

// RebindEmail changes the user's email after verifying the code.
func (h *Handler) RebindEmail(c *gin.Context) {
	userID, ok := middleware.CurrentUserID(c)
	if !ok {
		response.Error(c, http.StatusUnauthorized, "missing_user", "Authenticated user is missing")
		return
	}

	var req rebindEmailRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "invalid_payload", "Request body is invalid")
		return
	}

	email := strings.ToLower(strings.TrimSpace(req.Email))

	if err := h.verifService.Verify(email, req.Code, "rebind_email"); err != nil {
		response.Error(c, http.StatusBadRequest, "invalid_code", "Verification code is invalid or expired")
		return
	}

	// Re-check email not taken (TOCTOU protection)
	if _, err := h.userStore.FindByEmailUnscoped(email); err == nil {
		response.Error(c, http.StatusConflict, "email_exists", "Email is already in use")
		return
	}

	user, err := h.userStore.FindByID(userID)
	if err != nil {
		response.Error(c, http.StatusNotFound, "user_not_found", "User was not found")
		return
	}

	user.Email = email
	user.EmailVerified = true
	if err := h.userStore.UpdateUser(user); err != nil {
		response.Error(c, http.StatusInternalServerError, "update_failed", "Failed to update email")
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
