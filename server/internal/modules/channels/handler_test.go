package channels

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/example/aall-api/server/internal/model"
	"github.com/example/aall-api/server/internal/security"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func init() {
	gin.SetMode(gin.TestMode)
}

// ---------------------------------------------------------------------------
// Mock ChannelStore
// ---------------------------------------------------------------------------

type mockChannelStore struct {
	channels []model.Channel
	nextID   uint
}

func newMockStore() *mockChannelStore {
	return &mockChannelStore{nextID: 1}
}

func (s *mockChannelStore) List(page, perPage int) ([]model.Channel, int64, error) {
	total := int64(len(s.channels))
	start := (page - 1) * perPage
	if start >= len(s.channels) {
		return []model.Channel{}, total, nil
	}
	end := start + perPage
	if end > len(s.channels) {
		end = len(s.channels)
	}
	return s.channels[start:end], total, nil
}

func (s *mockChannelStore) FindByID(id uint) (*model.Channel, error) {
	for i := range s.channels {
		if s.channels[i].ID == id {
			return &s.channels[i], nil
		}
	}
	return nil, fmt.Errorf("not found")
}

func (s *mockChannelStore) Create(channel *model.Channel) error {
	channel.ID = s.nextID
	channel.CreatedAt = time.Now()
	s.nextID++
	s.channels = append(s.channels, *channel)
	return nil
}

func (s *mockChannelStore) Update(channel *model.Channel) error {
	for i := range s.channels {
		if s.channels[i].ID == channel.ID {
			s.channels[i] = *channel
			return nil
		}
	}
	return fmt.Errorf("not found")
}

func (s *mockChannelStore) Delete(id uint) error {
	for i := range s.channels {
		if s.channels[i].ID == id {
			s.channels = append(s.channels[:i], s.channels[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("not found")
}

func (s *mockChannelStore) ListAllActive() ([]model.Channel, error) {
	var result []model.Channel
	for _, ch := range s.channels {
		if ch.Status == model.StatusActive {
			result = append(result, ch)
		}
	}
	return result, nil
}

// ---------------------------------------------------------------------------
// Test helpers
// ---------------------------------------------------------------------------

func testEncKey() []byte {
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	return key
}

func encryptKeys(t *testing.T, keys []string, encKey []byte) string {
	t.Helper()
	data, err := json.Marshal(keys)
	require.NoError(t, err)
	encrypted, err := security.EncryptString(string(data), encKey)
	require.NoError(t, err)
	return encrypted
}

func setupHandler(t *testing.T) (*Handler, *mockChannelStore, []byte) {
	t.Helper()
	store := newMockStore()
	encKey := testEncKey()
	h := NewHandler(store, encKey)
	return h, store, encKey
}

func doRequest(handler gin.HandlerFunc, method, path string, body interface{}) *httptest.ResponseRecorder {
	var reqBody *bytes.Buffer
	if body != nil {
		data, _ := json.Marshal(body)
		reqBody = bytes.NewBuffer(data)
	} else {
		reqBody = bytes.NewBuffer(nil)
	}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(method, path, reqBody)
	c.Request.Header.Set("Content-Type", "application/json")
	handler(c)
	return w
}

func doRequestWithParam(handler gin.HandlerFunc, method, path, paramKey, paramVal string, body interface{}) *httptest.ResponseRecorder {
	var reqBody *bytes.Buffer
	if body != nil {
		data, _ := json.Marshal(body)
		reqBody = bytes.NewBuffer(data)
	} else {
		reqBody = bytes.NewBuffer(nil)
	}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(method, path, reqBody)
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = gin.Params{{Key: paramKey, Value: paramVal}}
	handler(c)
	return w
}

// extractData unwraps the response envelope {success:true, data:{...}}
func extractData(t *testing.T, w *httptest.ResponseRecorder) map[string]interface{} {
	t.Helper()
	var envelope map[string]interface{}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &envelope))
	data, ok := envelope["data"].(map[string]interface{})
	require.True(t, ok, "expected data field in response, got: %v", envelope)
	return data
}

// ---------------------------------------------------------------------------
// Create — success
// ---------------------------------------------------------------------------

func TestCreate_Success(t *testing.T) {
	h, store, _ := setupHandler(t)

	w := doRequest(h.Create, "POST", "/channels", map[string]interface{}{
		"name":     "OpenAI Main",
		"provider": "openai",
		"base_url": "https://api.openai.com",
		"api_keys": []string{"sk-abc123456789"},
		"models":   "gpt-4o,gpt-4o-mini",
		"weight":   3,
	})

	assert.Equal(t, http.StatusCreated, w.Code)
	require.Len(t, store.channels, 1)
	assert.Equal(t, "OpenAI Main", store.channels[0].Name)
	assert.Equal(t, "openai", store.channels[0].Provider)
	assert.Equal(t, 3, store.channels[0].Weight)
	assert.Equal(t, model.StatusActive, store.channels[0].Status)

	// APIKeys should be encrypted (not plaintext)
	assert.NotContains(t, store.channels[0].APIKeys, "sk-abc")
}

// ---------------------------------------------------------------------------
// Create — default weight and status
// ---------------------------------------------------------------------------

func TestCreate_DefaultWeightAndStatus(t *testing.T) {
	h, store, _ := setupHandler(t)

	w := doRequest(h.Create, "POST", "/channels", map[string]interface{}{
		"name":     "Test",
		"provider": "anthropic",
		"base_url": "https://api.anthropic.com",
		"api_keys": []string{"sk-ant-xxx"},
		"models":   "claude-sonnet-4-20250514",
	})

	assert.Equal(t, http.StatusCreated, w.Code)
	assert.Equal(t, 1, store.channels[0].Weight)
	assert.Equal(t, model.StatusActive, store.channels[0].Status)
}

// ---------------------------------------------------------------------------
// Create — missing required fields
// ---------------------------------------------------------------------------

func TestCreate_MissingName(t *testing.T) {
	h, _, _ := setupHandler(t)

	w := doRequest(h.Create, "POST", "/channels", map[string]interface{}{
		"provider": "openai",
		"base_url": "https://api.openai.com",
		"api_keys": []string{"sk-xxx"},
		"models":   "gpt-4o",
	})

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestCreate_MissingAPIKeys(t *testing.T) {
	h, _, _ := setupHandler(t)

	w := doRequest(h.Create, "POST", "/channels", map[string]interface{}{
		"name":     "Test",
		"provider": "openai",
		"base_url": "https://api.openai.com",
		"models":   "gpt-4o",
	})

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

// ---------------------------------------------------------------------------
// Create — invalid provider
// ---------------------------------------------------------------------------

func TestCreate_InvalidProvider(t *testing.T) {
	h, _, _ := setupHandler(t)

	w := doRequest(h.Create, "POST", "/channels", map[string]interface{}{
		"name":     "Test",
		"provider": "unknown_provider",
		"base_url": "https://api.example.com",
		"api_keys": []string{"sk-xxx"},
		"models":   "model-1",
	})

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

// ---------------------------------------------------------------------------
// Create — invalid weight
// ---------------------------------------------------------------------------

func TestCreate_WeightOutOfRange(t *testing.T) {
	h, _, _ := setupHandler(t)

	w := doRequest(h.Create, "POST", "/channels", map[string]interface{}{
		"name":     "Test",
		"provider": "openai",
		"base_url": "https://api.openai.com",
		"api_keys": []string{"sk-xxx"},
		"models":   "gpt-4o",
		"weight":   200,
	})

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

// ---------------------------------------------------------------------------
// Create — invalid base_url
// ---------------------------------------------------------------------------

func TestCreate_InvalidBaseURL(t *testing.T) {
	h, _, _ := setupHandler(t)

	w := doRequest(h.Create, "POST", "/channels", map[string]interface{}{
		"name":     "Test",
		"provider": "openai",
		"base_url": "not-a-valid-url",
		"api_keys": []string{"sk-xxx"},
		"models":   "gpt-4o",
	})

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

// ---------------------------------------------------------------------------
// List — paginated with masked keys
// ---------------------------------------------------------------------------

func TestList_Paginated(t *testing.T) {
	h, store, encKey := setupHandler(t)

	// Add 3 channels
	for i := 1; i <= 3; i++ {
		store.channels = append(store.channels, model.Channel{
			Name:            fmt.Sprintf("Channel %d", i),
			Provider:        "openai",
			BaseURL:         "https://api.openai.com",
			APIKeys:         encryptKeys(t, []string{fmt.Sprintf("sk-key%dvalue12345", i)}, encKey),
			SupportedModels: "gpt-4o",
			Weight:          i,
			Status:          model.StatusActive,
		})
		store.channels[len(store.channels)-1].ID = uint(i)
		store.channels[len(store.channels)-1].CreatedAt = time.Now()
	}

	// Page 1, per_page 2
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/channels?page=1&per_page=2", nil)
	h.List(c)

	assert.Equal(t, http.StatusOK, w.Code)

	data := extractData(t, w)
	items := data["items"].([]interface{})
	assert.Len(t, items, 2)
	assert.Equal(t, float64(3), data["total"])
}

// ---------------------------------------------------------------------------
// List — keys are masked in response
// ---------------------------------------------------------------------------

func TestList_KeysMasked(t *testing.T) {
	h, store, encKey := setupHandler(t)

	store.channels = append(store.channels, model.Channel{
		Name:            "Test",
		Provider:        "openai",
		BaseURL:         "https://api.openai.com",
		APIKeys:         encryptKeys(t, []string{"sk-proj-abcdefghijk"}, encKey),
		SupportedModels: "gpt-4o",
		Weight:          1,
		Status:          model.StatusActive,
	})
	store.channels[0].ID = 1
	store.channels[0].CreatedAt = time.Now()

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/channels?page=1&per_page=10", nil)
	h.List(c)

	assert.Equal(t, http.StatusOK, w.Code)

	data := extractData(t, w)
	items := data["items"].([]interface{})
	ch := items[0].(map[string]interface{})
	keys := ch["api_keys"].([]interface{})
	maskedKey := keys[0].(string)
	assert.Contains(t, maskedKey, "***")
	assert.NotContains(t, maskedKey, "sk-proj-abcdefghijk")
}

// ---------------------------------------------------------------------------
// GetByID — success
// ---------------------------------------------------------------------------

func TestGetByID_Success(t *testing.T) {
	h, store, encKey := setupHandler(t)

	store.channels = append(store.channels, model.Channel{
		Name:            "Test Channel",
		Provider:        "openai",
		BaseURL:         "https://api.openai.com",
		APIKeys:         encryptKeys(t, []string{"sk-testkey12345"}, encKey),
		SupportedModels: "gpt-4o",
		Weight:          1,
		Status:          model.StatusActive,
	})
	store.channels[0].ID = 1
	store.channels[0].CreatedAt = time.Now()

	w := doRequestWithParam(h.GetByID, "GET", "/channels/1", "id", "1", nil)

	assert.Equal(t, http.StatusOK, w.Code)

	data := extractData(t, w)
	ch := data["channel"].(map[string]interface{})
	assert.Equal(t, "Test Channel", ch["name"])
}

func TestGetByID_NotFound(t *testing.T) {
	h, _, _ := setupHandler(t)

	w := doRequestWithParam(h.GetByID, "GET", "/channels/999", "id", "999", nil)

	assert.Equal(t, http.StatusNotFound, w.Code)
}

// ---------------------------------------------------------------------------
// Update — success
// ---------------------------------------------------------------------------

func TestUpdate_Success(t *testing.T) {
	h, store, encKey := setupHandler(t)

	store.channels = append(store.channels, model.Channel{
		Name:            "Original",
		Provider:        "openai",
		BaseURL:         "https://api.openai.com",
		APIKeys:         encryptKeys(t, []string{"sk-old-key1234567"}, encKey),
		SupportedModels: "gpt-4o",
		Weight:          1,
		Status:          model.StatusActive,
	})
	store.channels[0].ID = 1
	store.channels[0].CreatedAt = time.Now()

	w := doRequestWithParam(h.Update, "PATCH", "/channels/1", "id", "1", map[string]interface{}{
		"name":   "Updated Name",
		"weight": 5,
	})

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "Updated Name", store.channels[0].Name)
	assert.Equal(t, 5, store.channels[0].Weight)
}

// ---------------------------------------------------------------------------
// Update — change status to disabled
// ---------------------------------------------------------------------------

func TestUpdate_DisableChannel(t *testing.T) {
	h, store, encKey := setupHandler(t)

	store.channels = append(store.channels, model.Channel{
		Name:            "Active Channel",
		Provider:        "openai",
		BaseURL:         "https://api.openai.com",
		APIKeys:         encryptKeys(t, []string{"sk-key123456789"}, encKey),
		SupportedModels: "gpt-4o",
		Weight:          1,
		Status:          model.StatusActive,
	})
	store.channels[0].ID = 1
	store.channels[0].CreatedAt = time.Now()

	status := model.StatusDisabled
	w := doRequestWithParam(h.Update, "PATCH", "/channels/1", "id", "1", map[string]interface{}{
		"status": status,
	})

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, model.StatusDisabled, store.channels[0].Status)
}

// ---------------------------------------------------------------------------
// Update — invalid status
// ---------------------------------------------------------------------------

func TestUpdate_InvalidStatus(t *testing.T) {
	h, store, encKey := setupHandler(t)

	store.channels = append(store.channels, model.Channel{
		Name:     "Test",
		Provider: "openai",
		BaseURL:  "https://api.openai.com",
		APIKeys:  encryptKeys(t, []string{"sk-key123456789"}, encKey),
		Weight:   1,
		Status:   model.StatusActive,
	})
	store.channels[0].ID = 1
	store.channels[0].CreatedAt = time.Now()

	w := doRequestWithParam(h.Update, "PATCH", "/channels/1", "id", "1", map[string]interface{}{
		"status": "bogus",
	})

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

// ---------------------------------------------------------------------------
// Update — change api_keys re-encrypts
// ---------------------------------------------------------------------------

func TestUpdate_ChangeAPIKeys(t *testing.T) {
	h, store, encKey := setupHandler(t)

	store.channels = append(store.channels, model.Channel{
		Name:            "Test",
		Provider:        "openai",
		BaseURL:         "https://api.openai.com",
		APIKeys:         encryptKeys(t, []string{"sk-old-key1234567"}, encKey),
		SupportedModels: "gpt-4o",
		Weight:          1,
		Status:          model.StatusActive,
	})
	store.channels[0].ID = 1
	store.channels[0].CreatedAt = time.Now()

	oldEncrypted := store.channels[0].APIKeys

	w := doRequestWithParam(h.Update, "PATCH", "/channels/1", "id", "1", map[string]interface{}{
		"api_keys": []string{"sk-new-key1111111", "sk-new-key2222222"},
	})

	assert.Equal(t, http.StatusOK, w.Code)
	assert.NotEqual(t, oldEncrypted, store.channels[0].APIKeys)

	// Verify new keys can be decrypted
	decrypted, err := security.DecryptString(store.channels[0].APIKeys, encKey)
	require.NoError(t, err)
	var keys []string
	require.NoError(t, json.Unmarshal([]byte(decrypted), &keys))
	assert.Len(t, keys, 2)
	assert.Equal(t, "sk-new-key1111111", keys[0])
}

// ---------------------------------------------------------------------------
// Update — not found
// ---------------------------------------------------------------------------

func TestUpdate_NotFound(t *testing.T) {
	h, _, _ := setupHandler(t)

	w := doRequestWithParam(h.Update, "PATCH", "/channels/999", "id", "999", map[string]interface{}{
		"name": "doesn't matter",
	})

	assert.Equal(t, http.StatusNotFound, w.Code)
}

// ---------------------------------------------------------------------------
// Delete — success
// ---------------------------------------------------------------------------

func TestDelete_Success(t *testing.T) {
	h, store, encKey := setupHandler(t)

	store.channels = append(store.channels, model.Channel{
		Name:     "To Delete",
		Provider: "openai",
		BaseURL:  "https://api.openai.com",
		APIKeys:  encryptKeys(t, []string{"sk-key123456789"}, encKey),
		Weight:   1,
		Status:   model.StatusActive,
	})
	store.channels[0].ID = 1

	w := doRequestWithParam(h.Delete, "DELETE", "/channels/1", "id", "1", nil)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Len(t, store.channels, 0)
}

func TestDelete_NotFound(t *testing.T) {
	h, _, _ := setupHandler(t)

	w := doRequestWithParam(h.Delete, "DELETE", "/channels/999", "id", "999", nil)

	assert.Equal(t, http.StatusNotFound, w.Code)
}

// ---------------------------------------------------------------------------
// Models — public list, deduplicated
// ---------------------------------------------------------------------------

func TestModels_Deduplicated(t *testing.T) {
	h, store, encKey := setupHandler(t)

	// Two active channels both supporting gpt-4o
	for i := 1; i <= 2; i++ {
		store.channels = append(store.channels, model.Channel{
			Name:            fmt.Sprintf("Ch%d", i),
			Provider:        "openai",
			BaseURL:         "https://api.openai.com",
			APIKeys:         encryptKeys(t, []string{"sk-key123456789"}, encKey),
			SupportedModels: "gpt-4o,gpt-4o-mini",
			Weight:          1,
			Status:          model.StatusActive,
		})
		store.channels[len(store.channels)-1].ID = uint(i)
	}
	// One disabled channel
	store.channels = append(store.channels, model.Channel{
		Name:            "Disabled",
		Provider:        "anthropic",
		BaseURL:         "https://api.anthropic.com",
		APIKeys:         encryptKeys(t, []string{"sk-ant-key123456"}, encKey),
		SupportedModels: "claude-sonnet-4-20250514",
		Weight:          1,
		Status:          model.StatusDisabled,
	})
	store.channels[len(store.channels)-1].ID = 3

	w := doRequest(h.Models, "GET", "/models", nil)

	assert.Equal(t, http.StatusOK, w.Code)

	data := extractData(t, w)
	models := data["models"].([]interface{})

	// Should have gpt-4o and gpt-4o-mini only (deduplicated), no claude (disabled)
	assert.Len(t, models, 2)
	ids := make(map[string]bool)
	for _, m := range models {
		mm := m.(map[string]interface{})
		ids[mm["id"].(string)] = true
		// Public endpoint should not expose provider
		_, hasProvider := mm["provider"]
		assert.False(t, hasProvider, "public models endpoint should not expose provider")
	}
	assert.True(t, ids["gpt-4o"])
	assert.True(t, ids["gpt-4o-mini"])
}

// ---------------------------------------------------------------------------
// Templates — returns all provider templates
// ---------------------------------------------------------------------------

func TestTemplates(t *testing.T) {
	h, _, _ := setupHandler(t)

	w := doRequest(h.Templates, "GET", "/channels/templates", nil)

	assert.Equal(t, http.StatusOK, w.Code)

	data := extractData(t, w)
	templates := data["templates"].(map[string]interface{})

	// Should have all 8 providers
	assert.Len(t, templates, 8)
	assert.Contains(t, templates, "openai")
	assert.Contains(t, templates, "anthropic")
	assert.Contains(t, templates, "gemini")
	assert.Contains(t, templates, "deepseek")
	assert.Contains(t, templates, "glm")
	assert.Contains(t, templates, "qwen")
	assert.Contains(t, templates, "kimi")
	assert.Contains(t, templates, "minimax")
}

// ---------------------------------------------------------------------------
// maskKey tests
// ---------------------------------------------------------------------------

func TestMaskKey_LongKey(t *testing.T) {
	result := maskKey("sk-proj-abcdefghijklmnop")
	assert.Contains(t, result, "***")
	assert.NotContains(t, result, "abcdefghijklmnop")
	// Should only show last 4 chars
	assert.True(t, len(result) < len("sk-proj-abcdefghijklmnop"))
}

func TestMaskKey_ShortKey(t *testing.T) {
	result := maskKey("short")
	assert.Equal(t, "***", result)
}

func TestMaskKey_EmptyKey(t *testing.T) {
	result := maskKey("")
	assert.Equal(t, "***", result)
}

// ---------------------------------------------------------------------------
// Provider validation
// ---------------------------------------------------------------------------

func TestValidProviders(t *testing.T) {
	valid := []string{"openai", "anthropic", "gemini", "deepseek", "glm", "qwen", "kimi", "minimax"}
	for _, p := range valid {
		assert.True(t, isValidProvider(p), "provider %q should be valid", p)
	}
	assert.False(t, isValidProvider("unknown"))
	assert.False(t, isValidProvider(""))
}
