package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/example/aall-api/server/internal/model"
)

const (
	codeLength     = 6
	codeExpiry     = 10 * time.Minute
	codeCooldown   = 60 * time.Second
	maxAttempts    = 5
)

var (
	ErrCodeNotFound  = errors.New("verification code not found")
	ErrUserNotFound  = errors.New("user not found")
	ErrEmailExists   = errors.New("email already exists")
)

// CodeStore abstracts database operations for verification codes.
type CodeStore interface {
	SaveCode(code *model.VerificationCode) error
	FindLatestCode(email, purpose string) (*model.VerificationCode, error)
	UpdateCode(code *model.VerificationCode) error
}

type VerificationService struct {
	store        CodeStore
	emailService *EmailService
}

func NewVerificationService(store CodeStore, emailService *EmailService) *VerificationService {
	return &VerificationService{store: store, emailService: emailService}
}

// GenerateCode returns a cryptographically random 6-digit string.
func GenerateCode() string {
	code := make([]byte, codeLength)
	for i := 0; i < codeLength; i++ {
		n, err := rand.Int(rand.Reader, big.NewInt(10))
		if err != nil {
			panic("crypto/rand failed: " + err.Error())
		}
		code[i] = byte('0' + n.Int64())
	}
	return string(code)
}

// Create generates a verification code and stores it.
// It enforces a 60-second cooldown per email.
func (s *VerificationService) Create(email, purpose string) error {
	email = strings.ToLower(strings.TrimSpace(email))

	// Check cooldown
	existing, err := s.store.FindLatestCode(email, purpose)
	if err == nil && existing != nil {
		if time.Since(existing.CreatedAt) < codeCooldown {
			return fmt.Errorf("cooldown: please wait before requesting another code")
		}
	}

	code := GenerateCode()
	vc := &model.VerificationCode{
		Email:     email,
		Code:      code,
		Purpose:   purpose,
		Attempts:  0,
		ExpiresAt: time.Now().Add(codeExpiry),
	}

	if err := s.store.SaveCode(vc); err != nil {
		return fmt.Errorf("save verification code: %w", err)
	}

	// Send email (if email service is configured)
	if s.emailService != nil {
		if err := s.emailService.SendVerificationCode(email, code); err != nil {
			return fmt.Errorf("send verification email: %w", err)
		}
	}

	return nil
}

// Verify checks a code against the latest stored code for the given email and purpose.
func (s *VerificationService) Verify(email, code, purpose string) error {
	email = strings.ToLower(strings.TrimSpace(email))

	vc, err := s.store.FindLatestCode(email, purpose)
	if err != nil {
		return fmt.Errorf("invalid verification code")
	}

	// Check if already used
	if vc.UsedAt != nil {
		return fmt.Errorf("verification code already used")
	}

	// Check max attempts
	if vc.Attempts >= maxAttempts {
		return fmt.Errorf("too many attempts, code invalidated")
	}

	// Check expiry
	if time.Now().After(vc.ExpiresAt) {
		return fmt.Errorf("verification code expired")
	}

	// Check code match (constant-time comparison)
	if subtle.ConstantTimeCompare([]byte(vc.Code), []byte(code)) != 1 {
		vc.Attempts++
		_ = s.store.UpdateCode(vc)
		return fmt.Errorf("invalid verification code")
	}

	// Mark as used
	now := time.Now()
	vc.UsedAt = &now
	if err := s.store.UpdateCode(vc); err != nil {
		return fmt.Errorf("failed to mark code as used: %w", err)
	}

	return nil
}
