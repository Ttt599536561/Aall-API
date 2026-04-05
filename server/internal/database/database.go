package database

import (
	"fmt"

	"github.com/example/aall-api/server/internal/config"
	"github.com/example/aall-api/server/internal/model"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func Connect(cfg config.DatabaseConfig) (*gorm.DB, error) {
	switch cfg.Driver {
	case "mysql":
		return gorm.Open(mysql.Open(cfg.ConnectionString()), &gorm.Config{})
	case "postgres":
		return gorm.Open(postgres.Open(cfg.ConnectionString()), &gorm.Config{})
	default:
		return nil, fmt.Errorf("unsupported database driver: %s", cfg.Driver)
	}
}

func AutoMigrate(db *gorm.DB) error {
	return db.AutoMigrate(
		&model.User{},
		&model.AccessToken{},
		&model.Channel{},
		&model.RedeemCode{},
		&model.QuotaLedger{},
		&model.VerificationCode{},
		&model.BalanceLedger{},
	)
}

