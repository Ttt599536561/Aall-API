package auth

import (
	"testing"
	"time"

	"github.com/example/aall-api/server/internal/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ---------------------------------------------------------------------------
// GenerateCode — format and randomness
// ---------------------------------------------------------------------------

func TestGenerateCode_Is6Digits(t *testing.T) {
	code := GenerateCode()
	assert.Len(t, code, 6)
	for _, c := range code {
		assert.True(t, c >= '0' && c <= '9', "code should only contain digits, got: %c", c)
	}
}

func TestGenerateCode_NotAllSame(t *testing.T) {
	// Generate multiple codes and ensure they're not all identical
	codes := make(map[string]bool)
	for i := 0; i < 20; i++ {
		codes[GenerateCode()] = true
	}
	assert.Greater(t, len(codes), 1, "20 generated codes should not all be identical")
}

// ---------------------------------------------------------------------------
// VerificationService.Create — stores code correctly
// ---------------------------------------------------------------------------

func TestVerificationService_Create_StoresCode(t *testing.T) {
	store := newMockCodeStore()
	svc := NewVerificationService(store, nil) // no email service needed for create

	err := svc.Create("test@example.com", "register")
	require.NoError(t, err)

	codes := store.findByEmail("test@example.com")
	require.Len(t, codes, 1)
	assert.Equal(t, "register", codes[0].Purpose)
	assert.Equal(t, 0, codes[0].Attempts)
	assert.Nil(t, codes[0].UsedAt)
	assert.True(t, codes[0].ExpiresAt.After(time.Now()))
	assert.True(t, codes[0].ExpiresAt.Before(time.Now().Add(11*time.Minute)))
}

func TestVerificationService_Create_EmailLowercased(t *testing.T) {
	store := newMockCodeStore()
	svc := NewVerificationService(store, nil)

	err := svc.Create("Test@EXAMPLE.COM", "register")
	require.NoError(t, err)

	codes := store.findByEmail("test@example.com")
	assert.Len(t, codes, 1, "email should be lowercased before storage")
}

// ---------------------------------------------------------------------------
// VerificationService.Create — cooldown
// ---------------------------------------------------------------------------

func TestVerificationService_Create_CooldownEnforced(t *testing.T) {
	store := newMockCodeStore()
	svc := NewVerificationService(store, nil)

	// First send succeeds
	err := svc.Create("test@example.com", "register")
	require.NoError(t, err)

	// Immediate second send should fail (within 60s cooldown)
	err = svc.Create("test@example.com", "register")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cooldown")
}

func TestVerificationService_Create_CooldownExpired_AllowsResend(t *testing.T) {
	store := newMockCodeStore()
	svc := NewVerificationService(store, nil)

	// Create a code with CreatedAt more than 60s ago
	store.codes = append(store.codes, model.VerificationCode{
		Email:     "test@example.com",
		Code:      "111111",
		Purpose:   "register",
		ExpiresAt: time.Now().Add(9 * time.Minute),
	})
	store.codes[0].CreatedAt = time.Now().Add(-61 * time.Second) // older than 60s

	// Should succeed because cooldown has passed
	err := svc.Create("test@example.com", "register")
	require.NoError(t, err)
}

// ---------------------------------------------------------------------------
// VerificationService.Verify — success
// ---------------------------------------------------------------------------

func TestVerificationService_Verify_Success(t *testing.T) {
	store := newMockCodeStore()
	svc := NewVerificationService(store, nil)

	store.codes = append(store.codes, model.VerificationCode{
		Email:     "test@example.com",
		Code:      "123456",
		Purpose:   "register",
		Attempts:  0,
		ExpiresAt: time.Now().Add(10 * time.Minute),
	})

	err := svc.Verify("test@example.com", "123456", "register")
	require.NoError(t, err)

	// Code should be marked as used
	assert.NotNil(t, store.codes[0].UsedAt)
}

// ---------------------------------------------------------------------------
// VerificationService.Verify — failures
// ---------------------------------------------------------------------------

func TestVerificationService_Verify_WrongCode(t *testing.T) {
	store := newMockCodeStore()
	svc := NewVerificationService(store, nil)

	store.codes = append(store.codes, model.VerificationCode{
		Email:     "test@example.com",
		Code:      "123456",
		Purpose:   "register",
		Attempts:  0,
		ExpiresAt: time.Now().Add(10 * time.Minute),
	})

	err := svc.Verify("test@example.com", "999999", "register")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid")

	// Attempts should be incremented
	assert.Equal(t, 1, store.codes[0].Attempts)
}

func TestVerificationService_Verify_Expired(t *testing.T) {
	store := newMockCodeStore()
	svc := NewVerificationService(store, nil)

	store.codes = append(store.codes, model.VerificationCode{
		Email:     "test@example.com",
		Code:      "123456",
		Purpose:   "register",
		Attempts:  0,
		ExpiresAt: time.Now().Add(-1 * time.Minute), // already expired
	})

	err := svc.Verify("test@example.com", "123456", "register")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "expired")
}

func TestVerificationService_Verify_AlreadyUsed(t *testing.T) {
	store := newMockCodeStore()
	svc := NewVerificationService(store, nil)

	usedAt := time.Now().Add(-5 * time.Minute)
	store.codes = append(store.codes, model.VerificationCode{
		Email:     "test@example.com",
		Code:      "123456",
		Purpose:   "register",
		Attempts:  0,
		ExpiresAt: time.Now().Add(5 * time.Minute),
		UsedAt:    &usedAt,
	})

	err := svc.Verify("test@example.com", "123456", "register")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "used")
}

func TestVerificationService_Verify_MaxAttemptsExceeded(t *testing.T) {
	store := newMockCodeStore()
	svc := NewVerificationService(store, nil)

	store.codes = append(store.codes, model.VerificationCode{
		Email:     "test@example.com",
		Code:      "123456",
		Purpose:   "register",
		Attempts:  5, // already at max
		ExpiresAt: time.Now().Add(10 * time.Minute),
	})

	err := svc.Verify("test@example.com", "123456", "register")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "attempts")
}

func TestVerificationService_Verify_WrongPurpose(t *testing.T) {
	store := newMockCodeStore()
	svc := NewVerificationService(store, nil)

	store.codes = append(store.codes, model.VerificationCode{
		Email:     "test@example.com",
		Code:      "123456",
		Purpose:   "register",
		Attempts:  0,
		ExpiresAt: time.Now().Add(10 * time.Minute),
	})

	err := svc.Verify("test@example.com", "123456", "rebind_email")
	require.Error(t, err)
}

func TestVerificationService_Verify_NoCodeExists(t *testing.T) {
	store := newMockCodeStore()
	svc := NewVerificationService(store, nil)

	err := svc.Verify("test@example.com", "123456", "register")
	require.Error(t, err)
}

func TestVerificationService_Verify_EmailCaseInsensitive(t *testing.T) {
	store := newMockCodeStore()
	svc := NewVerificationService(store, nil)

	store.codes = append(store.codes, model.VerificationCode{
		Email:     "test@example.com",
		Code:      "123456",
		Purpose:   "register",
		Attempts:  0,
		ExpiresAt: time.Now().Add(10 * time.Minute),
	})

	err := svc.Verify("Test@Example.COM", "123456", "register")
	require.NoError(t, err)
}

// ---------------------------------------------------------------------------
// VerificationService.Verify — attempts increment on each failure
// ---------------------------------------------------------------------------

func TestVerificationService_Verify_AttemptsIncrementOnFailure(t *testing.T) {
	store := newMockCodeStore()
	svc := NewVerificationService(store, nil)

	store.codes = append(store.codes, model.VerificationCode{
		Email:     "test@example.com",
		Code:      "123456",
		Purpose:   "register",
		Attempts:  0,
		ExpiresAt: time.Now().Add(10 * time.Minute),
	})

	// Fail 4 times
	for i := 0; i < 4; i++ {
		err := svc.Verify("test@example.com", "000000", "register")
		require.Error(t, err)
	}
	assert.Equal(t, 4, store.codes[0].Attempts)

	// 5th attempt still with wrong code, should fail and reach max
	err := svc.Verify("test@example.com", "000000", "register")
	require.Error(t, err)
	assert.Equal(t, 5, store.codes[0].Attempts)

	// 6th attempt with correct code should fail because max attempts exceeded
	err = svc.Verify("test@example.com", "123456", "register")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "attempts")
}

// ---------------------------------------------------------------------------
// Mock store for testing (no DB dependency)
// ---------------------------------------------------------------------------

type mockCodeStore struct {
	codes []model.VerificationCode
}

func newMockCodeStore() *mockCodeStore {
	return &mockCodeStore{}
}

func (s *mockCodeStore) findByEmail(email string) []model.VerificationCode {
	var result []model.VerificationCode
	for _, c := range s.codes {
		if c.Email == email {
			result = append(result, c)
		}
	}
	return result
}

// CodeStore interface methods — implementations will be matched in verification.go
func (s *mockCodeStore) SaveCode(code *model.VerificationCode) error {
	code.CreatedAt = time.Now()
	s.codes = append(s.codes, *code)
	return nil
}

func (s *mockCodeStore) FindLatestCode(email, purpose string) (*model.VerificationCode, error) {
	var latest *model.VerificationCode
	for i := len(s.codes) - 1; i >= 0; i-- {
		if s.codes[i].Email == email && s.codes[i].Purpose == purpose {
			latest = &s.codes[i]
			break
		}
	}
	if latest == nil {
		return nil, ErrCodeNotFound
	}
	return latest, nil
}

func (s *mockCodeStore) UpdateCode(code *model.VerificationCode) error {
	for i := range s.codes {
		if s.codes[i].Email == code.Email && s.codes[i].Code == code.Code {
			s.codes[i] = *code
			return nil
		}
	}
	return nil
}
