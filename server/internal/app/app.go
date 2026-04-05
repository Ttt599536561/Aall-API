package app

import (
	"fmt"
	"log"
	"time"

	"github.com/example/aall-api/server/internal/config"
	"github.com/example/aall-api/server/internal/database"
	"github.com/example/aall-api/server/internal/model"
	"github.com/example/aall-api/server/internal/routes"
	"gorm.io/gorm"
)

type App struct {
	cfg    config.Config
	engine routes.HTTPServer
}

func New() (*App, error) {
	cfg := config.Load()

	// Validate secrets in production
	if cfg.Auth.JWTSecret == "change-me-before-production" && cfg.App.Env == "production" {
		return nil, fmt.Errorf("JWT_SECRET must be changed from default value in production")
	}
	if cfg.Security.EncryptionKey == "" && cfg.App.Env == "production" {
		return nil, fmt.Errorf("ENCRYPTION_KEY must be set in production")
	}

	db, err := database.Connect(cfg.Database)
	if err != nil {
		return nil, err
	}

	if cfg.Database.AutoMigrate {
		if err := database.AutoMigrate(db); err != nil {
			return nil, err
		}
	}

	// Start verification code cleanup goroutine
	go cleanupExpiredCodes(db)

	engine := routes.NewEngine(cfg, db)
	return &App{cfg: cfg, engine: engine}, nil
}

func (a *App) Run() error {
	return a.engine.Run(a.cfg.HTTP.Address())
}

// cleanupExpiredCodes periodically removes expired/used verification codes older than 24h.
func cleanupExpiredCodes(db *gorm.DB) {
	ticker := time.NewTicker(1 * time.Hour)
	for range ticker.C {
		cutoff := time.Now().Add(-24 * time.Hour)
		result := db.Where("expires_at < ? OR (used_at IS NOT NULL AND used_at < ?)", cutoff, cutoff).
			Delete(&model.VerificationCode{})
		if result.Error != nil {
			log.Printf("[auth] failed to cleanup verification codes: %v", result.Error)
		} else if result.RowsAffected > 0 {
			log.Printf("[auth] cleaned up %d expired verification codes", result.RowsAffected)
		}
	}
}
