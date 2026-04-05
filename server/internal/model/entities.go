package model

import (
	"time"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

const (
	RoleUser  = "user"
	RoleAdmin = "admin"

	StatusActive   = "active"
	StatusDisabled = "disabled"

	// Channel status reuses StatusActive / StatusDisabled.
	// Legacy aliases kept for migration — remove after data migration.
	ChannelStatusHealthy = StatusActive
	ChannelStatusPaused  = StatusDisabled

	// Provider type constants
	ProviderOpenAI    = "openai"
	ProviderAnthropic = "anthropic"
	ProviderGemini    = "gemini"
	ProviderDeepSeek  = "deepseek"
	ProviderGLM       = "glm"
	ProviderQwen      = "qwen"
	ProviderKimi      = "kimi"
	ProviderMiniMax   = "minimax"

	RedeemStatusReady   = "ready"
	RedeemStatusClaimed = "claimed"
)

type User struct {
	gorm.Model
	Name          string          `gorm:"size:64;not null"`
	Email         string          `gorm:"size:160;uniqueIndex;not null"`
	PasswordHash  string          `gorm:"size:255;not null"`
	Role          string          `gorm:"size:24;default:user;not null"`
	Status        string          `gorm:"size:24;default:active;not null"`
	EmailVerified bool            `gorm:"default:false;not null"`
	Quota         int64           `gorm:"default:0;not null"`
	Balance       decimal.Decimal `gorm:"type:decimal(16,6);default:0;not null"`
	Tokens        []AccessToken   `gorm:"foreignKey:UserID"`
}

type AccessToken struct {
	gorm.Model
	UserID     uint       `gorm:"index;not null"`
	Name       string     `gorm:"size:80;not null"`
	Prefix     string     `gorm:"size:24;index;not null"`
	SecretHash string     `gorm:"size:64;uniqueIndex;not null"`
	QuotaLimit int64      `gorm:"default:0;not null"`
	UsedQuota  int64      `gorm:"default:0;not null"`
	ExpiresAt  *time.Time
	LastUsedAt *time.Time
	IsDisabled bool `gorm:"default:false;not null"`
}

type Channel struct {
	gorm.Model
	Name            string `gorm:"size:80;not null"`
	Provider        string `gorm:"size:40;index;not null"`
	BaseURL         string `gorm:"size:255;not null"`
	APIKeys         string `gorm:"column:api_key;type:text"`
	SupportedModels string `gorm:"type:text"`
	Weight          int    `gorm:"default:1;not null"`
	Status          string `gorm:"size:24;default:active;not null"`
}

type RedeemCode struct {
	gorm.Model
	Code       string     `gorm:"size:64;uniqueIndex;not null"`
	BatchID    string     `gorm:"size:48;index"`
	Quota      int64      `gorm:"not null"`
	Status     string     `gorm:"size:24;default:ready;not null"`
	ExpiresAt  *time.Time
	RedeemedAt *time.Time
	RedeemedBy *uint `gorm:"index"`
	CreatedBy  *uint `gorm:"index"`
}

type QuotaLedger struct {
	gorm.Model
	UserID        uint  `gorm:"index;not null"`
	AccessTokenID *uint `gorm:"index"`
	Delta         int64 `gorm:"not null"`
	Type          string `gorm:"size:32;not null"`
	Description   string `gorm:"size:255"`
}

type VerificationCode struct {
	gorm.Model
	Email     string     `gorm:"size:160;index;not null"`
	Code      string     `gorm:"size:6;not null"`
	Purpose   string     `gorm:"size:24;not null"`
	Attempts  int        `gorm:"default:0;not null"`
	ExpiresAt time.Time  `gorm:"not null"`
	UsedAt    *time.Time
}

type BalanceLedger struct {
	gorm.Model
	UserID      uint            `gorm:"index;not null"`
	Amount      decimal.Decimal `gorm:"type:decimal(16,6);not null"`
	Type        string          `gorm:"size:32;not null"`
	Description string          `gorm:"size:255"`
	OperatorID  *uint           `gorm:"index"`
}

