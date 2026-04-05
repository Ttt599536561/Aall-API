package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	App      AppConfig
	HTTP     HTTPConfig
	Database DatabaseConfig
	Auth     AuthConfig
	Email    EmailConfig
	Security SecurityConfig
}

type AppConfig struct {
	Name string
	Env  string
}

type HTTPConfig struct {
	Host string
	Port int
}

func (c HTTPConfig) Address() string {
	return fmt.Sprintf("%s:%d", c.Host, c.Port)
}

type DatabaseConfig struct {
	Driver      string
	DSN         string
	Host        string
	Port        int
	User        string
	Password    string
	Name        string
	SSLMode     string
	AutoMigrate bool
}

func (c DatabaseConfig) ConnectionString() string {
	if strings.TrimSpace(c.DSN) != "" {
		return c.DSN
	}

	switch c.Driver {
	case "mysql":
		return fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?charset=utf8mb4&parseTime=True&loc=Local",
			c.User, c.Password, c.Host, c.Port, c.Name)
	default:
		return fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=%s",
			c.Host, c.Port, c.User, c.Password, c.Name, c.SSLMode)
	}
}

type AuthConfig struct {
	JWTSecret      string
	AccessTokenTTL time.Duration
	RememberMeTTL  time.Duration
	AdminEmail     string
}

type EmailConfig struct {
	ResendAPIKey string
	FromEmail    string
}

type SecurityConfig struct {
	AllowedOrigins []string
	RateLimitRPS   float64
	RateLimitBurst int
	EncryptionKey  string
}

func Load() Config {
	driver := strings.ToLower(envString("DB_DRIVER", "postgres"))
	defaultPort := 5432
	if driver == "mysql" {
		defaultPort = 3306
	}

	return Config{
		App: AppConfig{
			Name: envString("APP_NAME", "Aall API"),
			Env:  envString("APP_ENV", "development"),
		},
		HTTP: HTTPConfig{
			Host: envString("APP_HOST", "0.0.0.0"),
			Port: envInt("APP_PORT", 8080),
		},
		Database: DatabaseConfig{
			Driver:      driver,
			DSN:         envString("DB_DSN", ""),
			Host:        envString("DB_HOST", "localhost"),
			Port:        envInt("DB_PORT", defaultPort),
			User:        envString("DB_USER", "postgres"),
			Password:    envString("DB_PASSWORD", "postgres"),
			Name:        envString("DB_NAME", "aall_api"),
			SSLMode:     envString("DB_SSLMODE", "disable"),
			AutoMigrate: envBool("DB_AUTO_MIGRATE", true),
		},
		Auth: AuthConfig{
			JWTSecret:      envString("JWT_SECRET", "change-me-before-production"),
			AccessTokenTTL: envDuration("JWT_TTL", 24*time.Hour),
			RememberMeTTL:  envDuration("REMEMBER_ME_TTL", 30*24*time.Hour),
			AdminEmail:     envString("ADMIN_EMAIL", ""),
		},
		Email: EmailConfig{
			ResendAPIKey: envString("RESEND_API_KEY", ""),
			FromEmail:    envString("RESEND_FROM_EMAIL", ""),
		},
		Security: SecurityConfig{
			AllowedOrigins: envList("ALLOWED_ORIGINS", []string{"http://localhost:5173", "http://127.0.0.1:5173", "http://localhost:4173"}),
			RateLimitRPS:   envFloat("RATE_LIMIT_RPS", 8),
			RateLimitBurst: envInt("RATE_LIMIT_BURST", 24),
			EncryptionKey:  envString("ENCRYPTION_KEY", ""),
		},
	}
}

func envString(key string, fallback string) string {
	if value, ok := os.LookupEnv(key); ok && strings.TrimSpace(value) != "" {
		return value
	}
	return fallback
}

func envInt(key string, fallback int) int {
	raw, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(raw) == "" {
		return fallback
	}

	value, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return value
}

func envFloat(key string, fallback float64) float64 {
	raw, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(raw) == "" {
		return fallback
	}

	value, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return fallback
	}
	return value
}

func envBool(key string, fallback bool) bool {
	raw, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(raw) == "" {
		return fallback
	}

	value, err := strconv.ParseBool(raw)
	if err != nil {
		return fallback
	}
	return value
}

func envDuration(key string, fallback time.Duration) time.Duration {
	raw, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(raw) == "" {
		return fallback
	}

	value, err := time.ParseDuration(raw)
	if err != nil {
		return fallback
	}
	return value
}

func envList(key string, fallback []string) []string {
	raw, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(raw) == "" {
		return fallback
	}

	items := strings.Split(raw, ",")
	values := make([]string, 0, len(items))
	for _, item := range items {
		trimmed := strings.TrimSpace(item)
		if trimmed != "" {
			values = append(values, trimmed)
		}
	}

	if len(values) == 0 {
		return fallback
	}

	return values
}

