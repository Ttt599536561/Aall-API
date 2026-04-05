package auth

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/example/aall-api/server/internal/middleware"
	"github.com/example/aall-api/server/internal/model"
	"github.com/example/aall-api/server/internal/security"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ---------------------------------------------------------------------------
// Test helpers
// ---------------------------------------------------------------------------

func init() {
	gin.SetMode(gin.TestMode)
}

type handlerTestEnv struct {
	handler     *Handler
	engine      *gin.Engine
	userStore   *mockUserStore
	codeStore   *mockCodeStore
	jwtManager  *security.JWTManager
}

func setupHandlerTest(t *testing.T) *handlerTestEnv {
	t.Helper()

	jwtMgr := security.NewJWTManager("test-secret", "test", 24*time.Hour)
	codeStore := newMockCodeStore()
	userStore := newMockUserStore()
	emailSvc := NewEmailService("test-key", "noreply@test.com")
	// EmailService will fail to actually send (no mock server) but we can test everything else
	verifSvc := NewVerificationService(codeStore, emailSvc)

	handler := NewHandler(userStore, jwtMgr, verifSvc, "admin@example.com", 24*time.Hour, 30*24*time.Hour)

	engine := gin.New()

	// Public routes
	engine.POST("/api/v1/auth/send-code", handler.SendCode)
	engine.POST("/api/v1/auth/register", handler.Register)
	engine.POST("/api/v1/auth/login", handler.Login)

	// Secured routes (inject user context for testing)
	secured := engine.Group("/api/v1")
	secured.Use(func(c *gin.Context) {
		// Simulate AuthRequired middleware by checking a test header
		if userID := c.GetHeader("X-Test-UserID"); userID != "" {
			var id uint
			for _, u := range userStore.users {
				if u.Email == c.GetHeader("X-Test-UserEmail") {
					id = u.ID
					break
				}
			}
			if id > 0 {
				c.Set(middleware.ContextUserID, id)
				c.Set(middleware.ContextUserRole, c.GetHeader("X-Test-UserRole"))
			}
		}
		c.Next()
	})
	secured.GET("/auth/me", handler.Me)
	secured.PATCH("/auth/profile", handler.UpdateProfile)
	secured.POST("/auth/change-password", handler.ChangePassword)
	secured.POST("/auth/rebind-email/send-code", handler.RebindEmailSendCode)
	secured.POST("/auth/rebind-email", handler.RebindEmail)

	return &handlerTestEnv{
		handler:    handler,
		engine:     engine,
		userStore:  userStore,
		codeStore:  codeStore,
		jwtManager: jwtMgr,
	}
}

func doPost(engine *gin.Engine, path string, body interface{}, headers ...map[string]string) *httptest.ResponseRecorder {
	data, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	for _, h := range headers {
		for k, v := range h {
			req.Header.Set(k, v)
		}
	}
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)
	return w
}

func doPatch(engine *gin.Engine, path string, body interface{}, headers map[string]string) *httptest.ResponseRecorder {
	data, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPatch, path, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)
	return w
}

func doGet(engine *gin.Engine, path string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)
	return w
}

func parseResponse(t *testing.T, w *httptest.ResponseRecorder) map[string]interface{} {
	t.Helper()
	var result map[string]interface{}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &result))
	return result
}

// ---------------------------------------------------------------------------
// Register — success with verification code
// ---------------------------------------------------------------------------

func TestHandler_Register_Success(t *testing.T) {
	env := setupHandlerTest(t)

	// Pre-create a valid verification code
	env.codeStore.codes = append(env.codeStore.codes, model.VerificationCode{
		Email:     "new@example.com",
		Code:      "123456",
		Purpose:   "register",
		Attempts:  0,
		ExpiresAt: time.Now().Add(10 * time.Minute),
	})

	body := map[string]string{
		"name":     "Test User",
		"email":    "new@example.com",
		"password": "MyP@ss!23",
		"code":     "123456",
	}
	w := doPost(env.engine, "/api/v1/auth/register", body)

	assert.Equal(t, http.StatusCreated, w.Code)
	resp := parseResponse(t, w)
	assert.True(t, resp["success"].(bool))

	data := resp["data"].(map[string]interface{})
	user := data["user"].(map[string]interface{})
	assert.Equal(t, "Test User", user["name"])
	assert.Equal(t, "new@example.com", user["email"])
	assert.Equal(t, "user", user["role"])
}

// ---------------------------------------------------------------------------
// Register — admin email auto-assignment
// ---------------------------------------------------------------------------

func TestHandler_Register_AdminEmailAutoAssign(t *testing.T) {
	env := setupHandlerTest(t)

	env.codeStore.codes = append(env.codeStore.codes, model.VerificationCode{
		Email:     "admin@example.com",
		Code:      "111111",
		Purpose:   "register",
		Attempts:  0,
		ExpiresAt: time.Now().Add(10 * time.Minute),
	})

	body := map[string]string{
		"name":     "Admin User",
		"email":    "admin@example.com",
		"password": "Admin@Pass1",
		"code":     "111111",
	}
	w := doPost(env.engine, "/api/v1/auth/register", body)

	assert.Equal(t, http.StatusCreated, w.Code)
	resp := parseResponse(t, w)
	data := resp["data"].(map[string]interface{})
	user := data["user"].(map[string]interface{})
	assert.Equal(t, "admin", user["role"])
}

// ---------------------------------------------------------------------------
// Register — invalid verification code
// ---------------------------------------------------------------------------

func TestHandler_Register_InvalidCode(t *testing.T) {
	env := setupHandlerTest(t)

	env.codeStore.codes = append(env.codeStore.codes, model.VerificationCode{
		Email:     "new@example.com",
		Code:      "123456",
		Purpose:   "register",
		Attempts:  0,
		ExpiresAt: time.Now().Add(10 * time.Minute),
	})

	body := map[string]string{
		"name":     "Test User",
		"email":    "new@example.com",
		"password": "MyP@ss!23",
		"code":     "999999", // wrong code
	}
	w := doPost(env.engine, "/api/v1/auth/register", body)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	resp := parseResponse(t, w)
	errObj := resp["error"].(map[string]interface{})
	assert.Equal(t, "invalid_code", errObj["code"])
}

// ---------------------------------------------------------------------------
// Register — weak password
// ---------------------------------------------------------------------------

func TestHandler_Register_WeakPassword(t *testing.T) {
	env := setupHandlerTest(t)

	env.codeStore.codes = append(env.codeStore.codes, model.VerificationCode{
		Email:     "new@example.com",
		Code:      "123456",
		Purpose:   "register",
		Attempts:  0,
		ExpiresAt: time.Now().Add(10 * time.Minute),
	})

	body := map[string]string{
		"name":     "Test User",
		"email":    "new@example.com",
		"password": "weakpass", // no symbol
		"code":     "123456",
	}
	w := doPost(env.engine, "/api/v1/auth/register", body)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	resp := parseResponse(t, w)
	errObj := resp["error"].(map[string]interface{})
	assert.Equal(t, "weak_password", errObj["code"])
}

// ---------------------------------------------------------------------------
// Register — duplicate email
// ---------------------------------------------------------------------------

func TestHandler_Register_DuplicateEmail(t *testing.T) {
	env := setupHandlerTest(t)

	// Pre-existing user
	hash, _ := security.HashPassword("Existing@1")
	env.userStore.users = append(env.userStore.users, model.User{
		Name: "Existing", Email: "taken@example.com", PasswordHash: hash,
		Role: "user", Status: "active", EmailVerified: true,
	})
	env.userStore.users[0].ID = 1

	env.codeStore.codes = append(env.codeStore.codes, model.VerificationCode{
		Email:     "taken@example.com",
		Code:      "123456",
		Purpose:   "register",
		Attempts:  0,
		ExpiresAt: time.Now().Add(10 * time.Minute),
	})

	body := map[string]string{
		"name":     "Another",
		"email":    "taken@example.com",
		"password": "MyP@ss!23",
		"code":     "123456",
	}
	w := doPost(env.engine, "/api/v1/auth/register", body)

	assert.Equal(t, http.StatusConflict, w.Code)
}

// ---------------------------------------------------------------------------
// Login — success without remember_me
// ---------------------------------------------------------------------------

func TestHandler_Login_Success(t *testing.T) {
	env := setupHandlerTest(t)

	hash, _ := security.HashPassword("MyP@ss!23")
	env.userStore.users = append(env.userStore.users, model.User{
		Name: "Test User", Email: "user@example.com", PasswordHash: hash,
		Role: "user", Status: "active", EmailVerified: true,
	})
	env.userStore.users[0].ID = 1

	body := map[string]interface{}{
		"email":    "user@example.com",
		"password": "MyP@ss!23",
	}
	w := doPost(env.engine, "/api/v1/auth/login", body)

	assert.Equal(t, http.StatusOK, w.Code)
	resp := parseResponse(t, w)
	data := resp["data"].(map[string]interface{})
	assert.NotEmpty(t, data["token"])

	user := data["user"].(map[string]interface{})
	assert.Equal(t, "user@example.com", user["email"])
}

// ---------------------------------------------------------------------------
// Login — remember_me extends TTL
// ---------------------------------------------------------------------------

func TestHandler_Login_RememberMe(t *testing.T) {
	env := setupHandlerTest(t)

	hash, _ := security.HashPassword("MyP@ss!23")
	env.userStore.users = append(env.userStore.users, model.User{
		Name: "Test", Email: "user@example.com", PasswordHash: hash,
		Role: "user", Status: "active", EmailVerified: true,
	})
	env.userStore.users[0].ID = 1

	body := map[string]interface{}{
		"email":       "user@example.com",
		"password":    "MyP@ss!23",
		"remember_me": true,
	}
	w := doPost(env.engine, "/api/v1/auth/login", body)

	assert.Equal(t, http.StatusOK, w.Code)
	resp := parseResponse(t, w)
	data := resp["data"].(map[string]interface{})
	tokenStr := data["token"].(string)

	// Parse the token and verify expiry is ~30 days
	claims, err := env.jwtManager.Parse(tokenStr)
	require.NoError(t, err)
	expectedExpiry := time.Now().Add(30 * 24 * time.Hour)
	assert.WithinDuration(t, expectedExpiry, claims.ExpiresAt.Time, 10*time.Second)
}

// ---------------------------------------------------------------------------
// Login — email not verified
// ---------------------------------------------------------------------------

func TestHandler_Login_EmailNotVerified(t *testing.T) {
	env := setupHandlerTest(t)

	hash, _ := security.HashPassword("MyP@ss!23")
	env.userStore.users = append(env.userStore.users, model.User{
		Name: "Unverified", Email: "unverified@example.com", PasswordHash: hash,
		Role: "user", Status: "active", EmailVerified: false,
	})
	env.userStore.users[0].ID = 1

	body := map[string]interface{}{
		"email":    "unverified@example.com",
		"password": "MyP@ss!23",
	}
	w := doPost(env.engine, "/api/v1/auth/login", body)

	assert.Equal(t, http.StatusForbidden, w.Code)
	resp := parseResponse(t, w)
	errObj := resp["error"].(map[string]interface{})
	assert.Equal(t, "email_not_verified", errObj["code"])
}

// ---------------------------------------------------------------------------
// Login — user disabled
// ---------------------------------------------------------------------------

func TestHandler_Login_UserDisabled(t *testing.T) {
	env := setupHandlerTest(t)

	hash, _ := security.HashPassword("MyP@ss!23")
	env.userStore.users = append(env.userStore.users, model.User{
		Name: "Disabled", Email: "disabled@example.com", PasswordHash: hash,
		Role: "user", Status: "disabled", EmailVerified: true,
	})
	env.userStore.users[0].ID = 1

	body := map[string]interface{}{
		"email":    "disabled@example.com",
		"password": "MyP@ss!23",
	}
	w := doPost(env.engine, "/api/v1/auth/login", body)

	assert.Equal(t, http.StatusForbidden, w.Code)
	resp := parseResponse(t, w)
	errObj := resp["error"].(map[string]interface{})
	assert.Equal(t, "user_disabled", errObj["code"])
}

// ---------------------------------------------------------------------------
// Login — wrong password
// ---------------------------------------------------------------------------

func TestHandler_Login_WrongPassword(t *testing.T) {
	env := setupHandlerTest(t)

	hash, _ := security.HashPassword("MyP@ss!23")
	env.userStore.users = append(env.userStore.users, model.User{
		Name: "Test", Email: "user@example.com", PasswordHash: hash,
		Role: "user", Status: "active", EmailVerified: true,
	})
	env.userStore.users[0].ID = 1

	body := map[string]interface{}{
		"email":    "user@example.com",
		"password": "WrongP@ss",
	}
	w := doPost(env.engine, "/api/v1/auth/login", body)

	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

// ---------------------------------------------------------------------------
// Login — email case insensitive
// ---------------------------------------------------------------------------

func TestHandler_Login_EmailCaseInsensitive(t *testing.T) {
	env := setupHandlerTest(t)

	hash, _ := security.HashPassword("MyP@ss!23")
	env.userStore.users = append(env.userStore.users, model.User{
		Name: "Test", Email: "user@example.com", PasswordHash: hash,
		Role: "user", Status: "active", EmailVerified: true,
	})
	env.userStore.users[0].ID = 1

	body := map[string]interface{}{
		"email":    "User@Example.COM",
		"password": "MyP@ss!23",
	}
	w := doPost(env.engine, "/api/v1/auth/login", body)

	assert.Equal(t, http.StatusOK, w.Code)
}

// ---------------------------------------------------------------------------
// ChangePassword — success
// ---------------------------------------------------------------------------

func TestHandler_ChangePassword_Success(t *testing.T) {
	env := setupHandlerTest(t)

	hash, _ := security.HashPassword("OldP@ss!1")
	env.userStore.users = append(env.userStore.users, model.User{
		Name: "Test", Email: "user@example.com", PasswordHash: hash,
		Role: "user", Status: "active", EmailVerified: true,
	})
	env.userStore.users[0].ID = 1

	body := map[string]string{
		"old_password": "OldP@ss!1",
		"new_password": "NewP@ss!2",
	}
	headers := map[string]string{
		"X-Test-UserID":    "1",
		"X-Test-UserEmail": "user@example.com",
		"X-Test-UserRole":  "user",
	}
	w := doPost(env.engine, "/api/v1/auth/change-password", body, headers)

	assert.Equal(t, http.StatusOK, w.Code)

	// Verify password was changed
	err := security.ComparePassword(env.userStore.users[0].PasswordHash, "NewP@ss!2")
	assert.NoError(t, err)
}

// ---------------------------------------------------------------------------
// ChangePassword — wrong old password
// ---------------------------------------------------------------------------

func TestHandler_ChangePassword_WrongOldPassword(t *testing.T) {
	env := setupHandlerTest(t)

	hash, _ := security.HashPassword("OldP@ss!1")
	env.userStore.users = append(env.userStore.users, model.User{
		Name: "Test", Email: "user@example.com", PasswordHash: hash,
		Role: "user", Status: "active", EmailVerified: true,
	})
	env.userStore.users[0].ID = 1

	body := map[string]string{
		"old_password": "WrongP@ss",
		"new_password": "NewP@ss!2",
	}
	headers := map[string]string{
		"X-Test-UserID":    "1",
		"X-Test-UserEmail": "user@example.com",
		"X-Test-UserRole":  "user",
	}
	w := doPost(env.engine, "/api/v1/auth/change-password", body, headers)

	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

// ---------------------------------------------------------------------------
// ChangePassword — weak new password
// ---------------------------------------------------------------------------

func TestHandler_ChangePassword_WeakNewPassword(t *testing.T) {
	env := setupHandlerTest(t)

	hash, _ := security.HashPassword("OldP@ss!1")
	env.userStore.users = append(env.userStore.users, model.User{
		Name: "Test", Email: "user@example.com", PasswordHash: hash,
		Role: "user", Status: "active", EmailVerified: true,
	})
	env.userStore.users[0].ID = 1

	body := map[string]string{
		"old_password": "OldP@ss!1",
		"new_password": "weakpass", // no symbol
	}
	headers := map[string]string{
		"X-Test-UserID":    "1",
		"X-Test-UserEmail": "user@example.com",
		"X-Test-UserRole":  "user",
	}
	w := doPost(env.engine, "/api/v1/auth/change-password", body, headers)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

// ---------------------------------------------------------------------------
// UpdateProfile — change name
// ---------------------------------------------------------------------------

func TestHandler_UpdateProfile_ChangeName(t *testing.T) {
	env := setupHandlerTest(t)

	hash, _ := security.HashPassword("MyP@ss!23")
	env.userStore.users = append(env.userStore.users, model.User{
		Name: "Old Name", Email: "user@example.com", PasswordHash: hash,
		Role: "user", Status: "active", EmailVerified: true,
	})
	env.userStore.users[0].ID = 1

	body := map[string]string{"name": "New Name"}
	headers := map[string]string{
		"X-Test-UserID":    "1",
		"X-Test-UserEmail": "user@example.com",
		"X-Test-UserRole":  "user",
	}
	w := doPatch(env.engine, "/api/v1/auth/profile", body, headers)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "New Name", env.userStore.users[0].Name)
}

// ---------------------------------------------------------------------------
// Me — returns current user
// ---------------------------------------------------------------------------

func TestHandler_Me_ReturnsUser(t *testing.T) {
	env := setupHandlerTest(t)

	env.userStore.users = append(env.userStore.users, model.User{
		Name: "Test User", Email: "me@example.com",
		Role: "user", Status: "active", EmailVerified: true,
	})
	env.userStore.users[0].ID = 1

	headers := map[string]string{
		"X-Test-UserID":    "1",
		"X-Test-UserEmail": "me@example.com",
		"X-Test-UserRole":  "user",
	}
	w := doGet(env.engine, "/api/v1/auth/me", headers)

	assert.Equal(t, http.StatusOK, w.Code)
	resp := parseResponse(t, w)
	data := resp["data"].(map[string]interface{})
	user := data["user"].(map[string]interface{})
	assert.Equal(t, "me@example.com", user["email"])
	// Should include email_verified field
	assert.Contains(t, user, "email_verified")
}

// ---------------------------------------------------------------------------
// Mock user store (replaces gorm.DB for handler tests)
// ---------------------------------------------------------------------------

type mockUserStore struct {
	users []model.User
	nextID uint
}

func newMockUserStore() *mockUserStore {
	return &mockUserStore{nextID: 1}
}

func (s *mockUserStore) FindByEmail(email string) (*model.User, error) {
	for i := range s.users {
		if s.users[i].Email == email {
			return &s.users[i], nil
		}
	}
	return nil, ErrUserNotFound
}

func (s *mockUserStore) FindByEmailUnscoped(email string) (*model.User, error) {
	// Same as FindByEmail for mock (no soft deletes in mock)
	return s.FindByEmail(email)
}

func (s *mockUserStore) FindByID(id uint) (*model.User, error) {
	for i := range s.users {
		if s.users[i].ID == id {
			return &s.users[i], nil
		}
	}
	return nil, ErrUserNotFound
}

func (s *mockUserStore) CreateUser(user *model.User) error {
	// Check email uniqueness
	for _, u := range s.users {
		if u.Email == user.Email {
			return ErrEmailExists
		}
	}
	user.ID = s.nextID
	s.nextID++
	s.users = append(s.users, *user)
	return nil
}

func (s *mockUserStore) UpdateUser(user *model.User) error {
	for i := range s.users {
		if s.users[i].ID == user.ID {
			s.users[i] = *user
			return nil
		}
	}
	return ErrUserNotFound
}
