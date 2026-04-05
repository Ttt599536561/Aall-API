package users

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/example/aall-api/server/internal/middleware"
	"github.com/example/aall-api/server/internal/model"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func init() {
	gin.SetMode(gin.TestMode)
}

// ---------------------------------------------------------------------------
// Test helpers
// ---------------------------------------------------------------------------

type usersTestEnv struct {
	handler *Handler
	engine  *gin.Engine
	store   *mockUserAdminStore
}

func setupUsersTest(t *testing.T, adminID uint) *usersTestEnv {
	t.Helper()

	store := newMockUserAdminStore()
	handler := NewHandler(store)

	engine := gin.New()

	// Simulate admin auth middleware
	admin := engine.Group("/api/v1/admin")
	admin.Use(func(c *gin.Context) {
		c.Set(middleware.ContextUserID, adminID)
		c.Set(middleware.ContextUserRole, "admin")
		c.Next()
	})
	admin.GET("/users", handler.List)
	admin.PATCH("/users/:id", handler.Update)
	admin.DELETE("/users/:id", handler.Delete)
	admin.POST("/users/:id/topup", handler.TopUp)

	return &usersTestEnv{handler: handler, engine: engine, store: store}
}

func doPostUsers(engine *gin.Engine, path string, body interface{}) *httptest.ResponseRecorder {
	data, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)
	return w
}

func doGetUsers(engine *gin.Engine, path string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)
	return w
}

func doDeleteUsers(engine *gin.Engine, path string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodDelete, path, nil)
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)
	return w
}

func parseUsersResponse(t *testing.T, w *httptest.ResponseRecorder) map[string]interface{} {
	t.Helper()
	var result map[string]interface{}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &result))
	return result
}

// ---------------------------------------------------------------------------
// List — paginated
// ---------------------------------------------------------------------------

func TestUsers_List_Paginated(t *testing.T) {
	env := setupUsersTest(t, 1)

	// Create 25 users
	for i := 1; i <= 25; i++ {
		env.store.users = append(env.store.users, model.User{
			Name:    fmt.Sprintf("User %d", i),
			Email:   fmt.Sprintf("user%d@example.com", i),
			Role:    "user",
			Status:  "active",
			Balance: decimal.NewFromFloat(100.5),
		})
		env.store.users[len(env.store.users)-1].ID = uint(i)
	}

	w := doGetUsers(env.engine, "/api/v1/admin/users?page=1&per_page=10")
	assert.Equal(t, http.StatusOK, w.Code)

	resp := parseUsersResponse(t, w)
	data := resp["data"].(map[string]interface{})
	items := data["items"].([]interface{})
	assert.Len(t, items, 10)
	assert.Equal(t, float64(25), data["total"])
	assert.Equal(t, float64(1), data["page"])
	assert.Equal(t, float64(10), data["per_page"])
}

func TestUsers_List_DefaultPagination(t *testing.T) {
	env := setupUsersTest(t, 1)

	for i := 1; i <= 5; i++ {
		env.store.users = append(env.store.users, model.User{
			Name: fmt.Sprintf("User %d", i), Email: fmt.Sprintf("u%d@test.com", i),
			Role: "user", Status: "active",
		})
		env.store.users[len(env.store.users)-1].ID = uint(i)
	}

	w := doGetUsers(env.engine, "/api/v1/admin/users")
	assert.Equal(t, http.StatusOK, w.Code)

	resp := parseUsersResponse(t, w)
	data := resp["data"].(map[string]interface{})
	items := data["items"].([]interface{})
	assert.Len(t, items, 5)
}

func TestUsers_List_IncludesBalanceAndEmailVerified(t *testing.T) {
	env := setupUsersTest(t, 1)

	env.store.users = append(env.store.users, model.User{
		Name: "Test", Email: "test@test.com", Role: "user", Status: "active",
		Balance: decimal.NewFromFloat(50.25), EmailVerified: true,
	})
	env.store.users[0].ID = 1

	w := doGetUsers(env.engine, "/api/v1/admin/users")
	assert.Equal(t, http.StatusOK, w.Code)

	resp := parseUsersResponse(t, w)
	data := resp["data"].(map[string]interface{})
	items := data["items"].([]interface{})
	user := items[0].(map[string]interface{})

	assert.Contains(t, user, "balance")
	assert.Contains(t, user, "email_verified")
	assert.Equal(t, true, user["email_verified"])
}

// ---------------------------------------------------------------------------
// Delete — success
// ---------------------------------------------------------------------------

func TestUsers_Delete_Success(t *testing.T) {
	env := setupUsersTest(t, 1) // admin is user 1

	env.store.users = append(env.store.users, model.User{
		Name: "Target", Email: "target@test.com", Role: "user", Status: "active",
	})
	env.store.users[0].ID = 2 // different from admin ID

	w := doDeleteUsers(env.engine, "/api/v1/admin/users/2")
	assert.Equal(t, http.StatusOK, w.Code)

	// Verify user is marked deleted
	assert.True(t, env.store.deleted[2])
}

// ---------------------------------------------------------------------------
// Delete — cannot delete self
// ---------------------------------------------------------------------------

func TestUsers_Delete_CannotDeleteSelf(t *testing.T) {
	env := setupUsersTest(t, 1)

	env.store.users = append(env.store.users, model.User{
		Name: "Admin", Email: "admin@test.com", Role: "admin", Status: "active",
	})
	env.store.users[0].ID = 1

	w := doDeleteUsers(env.engine, "/api/v1/admin/users/1")
	assert.Equal(t, http.StatusBadRequest, w.Code)

	resp := parseUsersResponse(t, w)
	errObj := resp["error"].(map[string]interface{})
	assert.Equal(t, "cannot_delete_self", errObj["code"])
}

// ---------------------------------------------------------------------------
// Delete — user not found
// ---------------------------------------------------------------------------

func TestUsers_Delete_NotFound(t *testing.T) {
	env := setupUsersTest(t, 1)

	w := doDeleteUsers(env.engine, "/api/v1/admin/users/999")
	assert.Equal(t, http.StatusNotFound, w.Code)
}

// ---------------------------------------------------------------------------
// TopUp — success
// ---------------------------------------------------------------------------

func TestUsers_TopUp_Success(t *testing.T) {
	env := setupUsersTest(t, 1)

	env.store.users = append(env.store.users, model.User{
		Name: "User", Email: "user@test.com", Role: "user", Status: "active",
		Balance: decimal.NewFromFloat(50.0),
	})
	env.store.users[0].ID = 2

	body := map[string]interface{}{
		"amount":      100.50,
		"description": "手动充值",
	}
	w := doPostUsers(env.engine, "/api/v1/admin/users/2/topup", body)

	assert.Equal(t, http.StatusOK, w.Code)

	// Verify balance was increased
	assert.True(t, env.store.users[0].Balance.Equal(decimal.NewFromFloat(150.50)),
		"balance should be 150.50, got %s", env.store.users[0].Balance.String())

	// Verify ledger entry created
	assert.Len(t, env.store.ledger, 1)
	assert.Equal(t, "admin_topup", env.store.ledger[0].Type)
	assert.True(t, env.store.ledger[0].Amount.Equal(decimal.NewFromFloat(100.50)))
}

// ---------------------------------------------------------------------------
// TopUp — amount must be positive
// ---------------------------------------------------------------------------

func TestUsers_TopUp_NegativeAmount(t *testing.T) {
	env := setupUsersTest(t, 1)

	env.store.users = append(env.store.users, model.User{
		Name: "User", Email: "user@test.com", Role: "user", Status: "active",
	})
	env.store.users[0].ID = 2

	body := map[string]interface{}{
		"amount": -50.0,
	}
	w := doPostUsers(env.engine, "/api/v1/admin/users/2/topup", body)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	resp := parseUsersResponse(t, w)
	errObj := resp["error"].(map[string]interface{})
	assert.Equal(t, "invalid_amount", errObj["code"])
}

func TestUsers_TopUp_ZeroAmount(t *testing.T) {
	env := setupUsersTest(t, 1)

	env.store.users = append(env.store.users, model.User{
		Name: "User", Email: "user@test.com", Role: "user", Status: "active",
	})
	env.store.users[0].ID = 2

	body := map[string]interface{}{
		"amount": 0,
	}
	w := doPostUsers(env.engine, "/api/v1/admin/users/2/topup", body)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

// ---------------------------------------------------------------------------
// TopUp — user not found
// ---------------------------------------------------------------------------

func TestUsers_TopUp_UserNotFound(t *testing.T) {
	env := setupUsersTest(t, 1)

	body := map[string]interface{}{
		"amount": 100.0,
	}
	w := doPostUsers(env.engine, "/api/v1/admin/users/999/topup", body)

	assert.Equal(t, http.StatusNotFound, w.Code)
}

// ---------------------------------------------------------------------------
// Mock store for users handler (no DB dependency)
// ---------------------------------------------------------------------------

type mockUserAdminStore struct {
	users   []model.User
	deleted map[uint]bool
	ledger  []model.BalanceLedger
}

func newMockUserAdminStore() *mockUserAdminStore {
	return &mockUserAdminStore{
		deleted: make(map[uint]bool),
	}
}

func (s *mockUserAdminStore) ListUsers(page, perPage int) ([]model.User, int64, error) {
	total := int64(len(s.users))
	start := (page - 1) * perPage
	if start >= len(s.users) {
		return []model.User{}, total, nil
	}
	end := start + perPage
	if end > len(s.users) {
		end = len(s.users)
	}
	return s.users[start:end], total, nil
}

func (s *mockUserAdminStore) FindUserByID(id uint) (*model.User, error) {
	for i := range s.users {
		if s.users[i].ID == id {
			return &s.users[i], nil
		}
	}
	return nil, fmt.Errorf("user not found")
}

func (s *mockUserAdminStore) UpdateUser(user *model.User) error {
	for i := range s.users {
		if s.users[i].ID == user.ID {
			s.users[i] = *user
			return nil
		}
	}
	return fmt.Errorf("user not found")
}

func (s *mockUserAdminStore) DeleteUser(id uint) error {
	for i := range s.users {
		if s.users[i].ID == id {
			s.deleted[id] = true
			return nil
		}
	}
	return fmt.Errorf("user not found")
}

func (s *mockUserAdminStore) TopUpBalance(userID uint, amount decimal.Decimal, description string, operatorID uint) error {
	for i := range s.users {
		if s.users[i].ID == userID {
			s.users[i].Balance = s.users[i].Balance.Add(amount)
			s.ledger = append(s.ledger, model.BalanceLedger{
				UserID:      userID,
				Amount:      amount,
				Type:        "admin_topup",
				Description: description,
				OperatorID:  &operatorID,
			})
			return nil
		}
	}
	return fmt.Errorf("user not found")
}
