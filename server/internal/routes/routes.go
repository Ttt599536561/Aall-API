package routes

import (
	"log"
	"net/http"
	"strings"

	"github.com/example/aall-api/server/internal/config"
	"github.com/example/aall-api/server/internal/http/response"
	"github.com/example/aall-api/server/internal/middleware"
	"github.com/example/aall-api/server/internal/modules/auth"
	"github.com/example/aall-api/server/internal/modules/channels"
	"github.com/example/aall-api/server/internal/modules/dashboard"
	"github.com/example/aall-api/server/internal/modules/quota"
	"github.com/example/aall-api/server/internal/modules/redeem"
	"github.com/example/aall-api/server/internal/modules/relay"
	"github.com/example/aall-api/server/internal/modules/tokens"
	"github.com/example/aall-api/server/internal/modules/users"
	"github.com/example/aall-api/server/internal/security"
	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type HTTPServer interface {
	Run(addr ...string) error
}

func NewEngine(cfg config.Config, db *gorm.DB) *gin.Engine {
	if strings.EqualFold(cfg.App.Env, "production") {
		gin.SetMode(gin.ReleaseMode)
	}

	engine := gin.New()
	engine.Use(gin.Logger())
	engine.Use(gin.Recovery())
	engine.Use(middleware.RequestID())
	engine.Use(cors.New(cors.Config{
		AllowOrigins:     cfg.Security.AllowedOrigins,
		AllowMethods:     []string{http.MethodGet, http.MethodPost, http.MethodPatch, http.MethodDelete, http.MethodOptions},
		AllowHeaders:     []string{"Authorization", "Content-Type", "X-Request-ID", "X-API-Key"},
		ExposeHeaders:    []string{"X-Request-ID"},
		AllowCredentials: true,
	}))

	jwtManager := security.NewJWTManager(cfg.Auth.JWTSecret, cfg.App.Name, cfg.Auth.AccessTokenTTL)

	// Email service
	emailService := auth.NewEmailService(cfg.Email.ResendAPIKey, cfg.Email.FromEmail)
	if cfg.Email.ResendAPIKey == "" || cfg.Email.FromEmail == "" {
		log.Println("[WARN] RESEND_API_KEY or RESEND_FROM_EMAIL not set — email sending will fail")
	}

	// Auth stores and services
	userStore := auth.NewGormUserStore(db)
	codeStore := auth.NewGormCodeStore(db)
	verifService := auth.NewVerificationService(codeStore, emailService)

	authHandler := auth.NewHandler(userStore, jwtManager, verifService, cfg.Auth.AdminEmail, cfg.Auth.AccessTokenTTL, cfg.Auth.RememberMeTTL)
	usersHandler := users.NewHandler(users.NewGormUserAdminStore(db))
	tokensHandler := tokens.NewHandler(db)
	// Derive encryption key for channel API key storage
	var encryptionKey []byte
	if cfg.Security.EncryptionKey != "" {
		var err error
		encryptionKey, err = security.DeriveEncryptionKey(cfg.Security.EncryptionKey)
		if err != nil {
			log.Fatalf("[FATAL] invalid ENCRYPTION_KEY: %v", err)
		}
	} else {
		log.Println("[WARN] ENCRYPTION_KEY not set — channel API keys cannot be encrypted")
	}

	channelStore := channels.NewGormChannelStore(db)
	channelsHandler := channels.NewHandler(channelStore, encryptionKey)
	redeemHandler := redeem.NewHandler(db)
	quotaHandler := quota.NewHandler(db)
	dashboardHandler := dashboard.NewHandler(db)
	relayService := relay.NewService(db, encryptionKey)
	relayHandler := relay.NewHandler(db, relayService)

	engine.GET("/healthz", func(c *gin.Context) {
		response.JSON(c, http.StatusOK, gin.H{
			"status":  "ok",
			"service": cfg.App.Name,
			"env":     cfg.App.Env,
		})
	})

	api := engine.Group("/api/v1")

	// Public auth routes with rate limiting
	authPublic := api.Group("/auth")
	authPublic.Use(middleware.RateLimit(5, 10))
	authPublic.POST("/send-code", authHandler.SendCode)
	authPublic.POST("/register", authHandler.Register)
	authPublic.POST("/login", authHandler.Login)

	secured := api.Group("/")
	secured.Use(middleware.AuthRequired(jwtManager))
	secured.GET("/auth/me", authHandler.Me)
	secured.PATCH("/auth/profile", authHandler.UpdateProfile)
	secured.POST("/auth/change-password", authHandler.ChangePassword)
	secured.POST("/auth/rebind-email/send-code", authHandler.RebindEmailSendCode)
	secured.POST("/auth/rebind-email", authHandler.RebindEmail)
	secured.GET("/dashboard/overview", dashboardHandler.Overview)
	secured.GET("/tokens", tokensHandler.List)
	secured.POST("/tokens", tokensHandler.Create)
	secured.DELETE("/tokens/:id", tokensHandler.Delete)
	secured.POST("/redeem-codes/claim", redeemHandler.Claim)
	secured.GET("/models", channelsHandler.Models)

	admin := secured.Group("/admin")
	admin.Use(middleware.AdminRequired())
	admin.GET("/users", usersHandler.List)
	admin.PATCH("/users/:id", usersHandler.Update)
	admin.DELETE("/users/:id", usersHandler.Delete)
	admin.POST("/users/:id/topup", usersHandler.TopUp)
	admin.GET("/channels", channelsHandler.List)
	admin.POST("/channels", channelsHandler.Create)
	admin.GET("/channels/templates", channelsHandler.Templates)
	admin.GET("/channels/:id", channelsHandler.GetByID)
	admin.PATCH("/channels/:id", channelsHandler.Update)
	admin.DELETE("/channels/:id", channelsHandler.Delete)
	admin.POST("/channels/:id/test", channelsHandler.TestChannel)
	admin.POST("/redeem-codes/batch", redeemHandler.CreateBatch)
	admin.POST("/quota/adjust", quotaHandler.Adjust)

	relayGroup := engine.Group("/v1")
	relayGroup.Use(middleware.RateLimit(cfg.Security.RateLimitRPS, cfg.Security.RateLimitBurst))
	relayGroup.Use(relay.RelayAPIKeyRequired(db))
	relayGroup.POST("/chat/completions", relayHandler.ChatCompletions)

	return engine
}
