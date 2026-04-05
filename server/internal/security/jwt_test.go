package security

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ---------------------------------------------------------------------------
// Issue — existing behavior preserved
// ---------------------------------------------------------------------------

func TestJWTManager_Issue_ValidToken(t *testing.T) {
	m := NewJWTManager("test-secret", "test-issuer", 24*time.Hour)

	token, err := m.Issue(42, "user")
	require.NoError(t, err)
	assert.NotEmpty(t, token)

	claims, err := m.Parse(token)
	require.NoError(t, err)
	assert.Equal(t, uint(42), claims.UserID)
	assert.Equal(t, "user", claims.Role)
	assert.Equal(t, "test-issuer", claims.Issuer)
}

func TestJWTManager_Issue_ExpiresWithinDefaultTTL(t *testing.T) {
	ttl := 2 * time.Hour
	m := NewJWTManager("test-secret", "test-issuer", ttl)

	token, err := m.Issue(1, "admin")
	require.NoError(t, err)

	claims, err := m.Parse(token)
	require.NoError(t, err)

	// Expiry should be within a few seconds of now + ttl
	expectedExpiry := time.Now().Add(ttl)
	assert.WithinDuration(t, expectedExpiry, claims.ExpiresAt.Time, 5*time.Second)
}

// ---------------------------------------------------------------------------
// IssueWithTTL — custom TTL
// ---------------------------------------------------------------------------

func TestJWTManager_IssueWithTTL_ShortTTL(t *testing.T) {
	m := NewJWTManager("test-secret", "test-issuer", 24*time.Hour)

	// Issue with a shorter custom TTL
	customTTL := 1 * time.Hour
	token, err := m.IssueWithTTL(10, "user", customTTL)
	require.NoError(t, err)

	claims, err := m.Parse(token)
	require.NoError(t, err)
	assert.Equal(t, uint(10), claims.UserID)
	assert.Equal(t, "user", claims.Role)

	expectedExpiry := time.Now().Add(customTTL)
	assert.WithinDuration(t, expectedExpiry, claims.ExpiresAt.Time, 5*time.Second)
}

func TestJWTManager_IssueWithTTL_LongTTL_RememberMe(t *testing.T) {
	m := NewJWTManager("test-secret", "test-issuer", 24*time.Hour)

	// Simulate "remember me" with 30 day TTL
	rememberTTL := 30 * 24 * time.Hour
	token, err := m.IssueWithTTL(5, "admin", rememberTTL)
	require.NoError(t, err)

	claims, err := m.Parse(token)
	require.NoError(t, err)
	assert.Equal(t, uint(5), claims.UserID)
	assert.Equal(t, "admin", claims.Role)

	expectedExpiry := time.Now().Add(rememberTTL)
	assert.WithinDuration(t, expectedExpiry, claims.ExpiresAt.Time, 5*time.Second)
}

func TestJWTManager_IssueWithTTL_DifferentFromDefaultTTL(t *testing.T) {
	defaultTTL := 24 * time.Hour
	m := NewJWTManager("test-secret", "test-issuer", defaultTTL)

	// Issue with default
	tokenDefault, err := m.Issue(1, "user")
	require.NoError(t, err)

	// Issue with custom 30-day TTL
	tokenCustom, err := m.IssueWithTTL(1, "user", 30*24*time.Hour)
	require.NoError(t, err)

	claimsDefault, err := m.Parse(tokenDefault)
	require.NoError(t, err)
	claimsCustom, err := m.Parse(tokenCustom)
	require.NoError(t, err)

	// Custom expiry should be ~29 days later than default
	diff := claimsCustom.ExpiresAt.Time.Sub(claimsDefault.ExpiresAt.Time)
	assert.InDelta(t, (29 * 24 * time.Hour).Seconds(), diff.Seconds(), 10)
}

// ---------------------------------------------------------------------------
// Parse — expired token
// ---------------------------------------------------------------------------

func TestJWTManager_Parse_ExpiredToken(t *testing.T) {
	m := NewJWTManager("test-secret", "test-issuer", 24*time.Hour)

	// Issue a token with a very short TTL (already expired)
	token, err := m.IssueWithTTL(1, "user", -1*time.Hour)
	require.NoError(t, err)

	_, err = m.Parse(token)
	require.Error(t, err)
}

// ---------------------------------------------------------------------------
// Parse — wrong secret
// ---------------------------------------------------------------------------

func TestJWTManager_Parse_WrongSecret(t *testing.T) {
	m1 := NewJWTManager("secret-one", "test-issuer", 24*time.Hour)
	m2 := NewJWTManager("secret-two", "test-issuer", 24*time.Hour)

	token, err := m1.Issue(1, "user")
	require.NoError(t, err)

	_, err = m2.Parse(token)
	require.Error(t, err)
}

// ---------------------------------------------------------------------------
// Issue preserves original behavior after IssueWithTTL is added
// ---------------------------------------------------------------------------

func TestJWTManager_Issue_StillUsesDefaultTTL(t *testing.T) {
	defaultTTL := 12 * time.Hour
	m := NewJWTManager("test-secret", "test-issuer", defaultTTL)

	token, err := m.Issue(1, "user")
	require.NoError(t, err)

	claims, err := m.Parse(token)
	require.NoError(t, err)

	expectedExpiry := time.Now().Add(defaultTTL)
	assert.WithinDuration(t, expectedExpiry, claims.ExpiresAt.Time, 5*time.Second)
}
