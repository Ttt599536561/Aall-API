package auth

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ---------------------------------------------------------------------------
// EmailService.SendVerificationCode — request construction
// ---------------------------------------------------------------------------

func TestEmailService_SendVerificationCode_RequestFormat(t *testing.T) {
	var receivedBody map[string]interface{}
	var receivedAuth string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedAuth = r.Header.Get("Authorization")

		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &receivedBody)

		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"id": "email_123"}`))
	}))
	defer server.Close()

	svc := NewEmailService("re_test_api_key", "noreply@test.com")
	svc.baseURL = server.URL // override for testing

	err := svc.SendVerificationCode("user@example.com", "654321")
	require.NoError(t, err)

	// Check authorization header
	assert.Equal(t, "Bearer re_test_api_key", receivedAuth)

	// Check body structure
	assert.Equal(t, "noreply@test.com", receivedBody["from"])
	assert.Contains(t, receivedBody["subject"], "验证码")

	// Check recipient
	to, ok := receivedBody["to"].([]interface{})
	require.True(t, ok)
	assert.Len(t, to, 1)
	assert.Equal(t, "user@example.com", to[0])

	// Check HTML contains the code
	html, ok := receivedBody["html"].(string)
	require.True(t, ok)
	assert.Contains(t, html, "654321")
}

// ---------------------------------------------------------------------------
// EmailService.SendVerificationCode — API error
// ---------------------------------------------------------------------------

func TestEmailService_SendVerificationCode_APIError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"statusCode": 401, "message": "Invalid API key"}`))
	}))
	defer server.Close()

	svc := NewEmailService("invalid_key", "noreply@test.com")
	svc.baseURL = server.URL

	err := svc.SendVerificationCode("user@example.com", "123456")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "401")
}

// ---------------------------------------------------------------------------
// EmailService.SendVerificationCode — network error
// ---------------------------------------------------------------------------

func TestEmailService_SendVerificationCode_NetworkError(t *testing.T) {
	svc := NewEmailService("re_test_key", "noreply@test.com")
	svc.baseURL = "http://localhost:1" // non-routable, will fail

	err := svc.SendVerificationCode("user@example.com", "123456")
	require.Error(t, err)
}

// ---------------------------------------------------------------------------
// EmailService — constructor
// ---------------------------------------------------------------------------

func TestNewEmailService_SetsFields(t *testing.T) {
	svc := NewEmailService("my-api-key", "sender@test.com")
	assert.Equal(t, "my-api-key", svc.apiKey)
	assert.Equal(t, "sender@test.com", svc.fromEmail)
	assert.NotNil(t, svc.httpClient)
}
