package api

import (
	"chatpdf/backend/internal/api/handlers"
	"chatpdf/backend/internal/api/middleware"
	"chatpdf/backend/internal/services"
	"net/http"
	"os"
	"strings"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

func SetupRouter() *gin.Engine {
	r := gin.Default()

	// CORS
	allowOrigins := []string{"http://localhost:3000", "http://localhost:3001"}
	if extra := os.Getenv("CORS_ORIGINS"); extra != "" {
		for _, o := range strings.Split(extra, ",") {
			allowOrigins = append(allowOrigins, strings.TrimSpace(o))
		}
	}
	r.Use(cors.New(cors.Config{
		AllowOrigins:     allowOrigins,
		AllowMethods:     []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Accept", "Authorization", "X-Guest-ID"},
		ExposeHeaders:    []string{"X-Session-ID", "Content-Type"},
		AllowCredentials: true,
	}))

	// Health check
	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	// Services
	authService := services.NewAuthService()
	docService := services.NewDocumentService()
	chatService := services.NewChatService(docService)
	folderService := services.NewFolderService()

	// Handlers
	authHandler := handlers.NewAuthHandler(authService)
	docHandler := handlers.NewDocumentHandler(docService, chatService, authService, folderService)
	chatHandler := handlers.NewChatHandler(chatService, authService)
	folderHandler := handlers.NewFolderHandler(folderService, chatService, authService)
	subHandler := handlers.NewSubscriptionHandler(authService)
	usageHandler := handlers.NewUsageHandler(chatService, authService)

	api := r.Group("/api")

	// ── Public auth routes ──────────────────────────────────────────────────
	auth := api.Group("/auth")
	{
		auth.POST("/register", authHandler.Register)
		auth.POST("/login", authHandler.Login)
		auth.GET("/google", authHandler.GoogleLogin)
		auth.GET("/google/callback", authHandler.GoogleCallback)
	}

	// ── Public document routes (optional auth via middleware.OptionalAuth) ──
	// Upload: public but 10MB limit for guests; doc access: guest docs open to all
	public := api.Group("")
	public.Use(middleware.OptionalAuth())
	{
		public.POST("/documents", docHandler.Upload)
		public.GET("/documents", docHandler.List)
		public.GET("/documents/:id", docHandler.GetByID)
		public.GET("/documents/:id/file", docHandler.ServeFile)
		public.GET("/documents/:id/html", docHandler.ServeHTML)
		public.POST("/documents/:id/chat", chatHandler.StreamChat)
		public.GET("/documents/:id/sessions", chatHandler.GetSessions)

		// Folder routes (read + chat are public; create requires userID check inside handler)
		public.POST("/folders", folderHandler.Create)
		public.GET("/folders", folderHandler.List)
		public.GET("/folders/:id", folderHandler.GetByID)
		public.GET("/folders/:id/documents", folderHandler.ListDocuments)
		public.GET("/folders/:id/sessions", folderHandler.GetSessions)
		public.POST("/folders/:id/chat", folderHandler.StreamChat)
	}

	// ── Protected routes (JWT required) ────────────────────────────────────
	protected := api.Group("")
	protected.Use(middleware.Auth())
	{
		protected.GET("/auth/me", authHandler.Me)
		protected.DELETE("/documents/:id", docHandler.Delete)
		protected.DELETE("/folders/:id", folderHandler.Delete)
		protected.POST("/documents/:id/quiz", docHandler.GenerateQuiz)
		protected.POST("/documents/:id/summary", docHandler.GenerateSummary)
		protected.GET("/sessions/:sessionId/messages", chatHandler.GetMessages)
		protected.POST("/messages/:messageId/feedback", chatHandler.SetFeedback)
		// Subscription
		protected.GET("/subscription", subHandler.GetStatus)
		protected.POST("/subscription/upgrade", subHandler.Upgrade)
		protected.POST("/subscription/cancel", subHandler.Cancel)
		// Usage
		protected.GET("/usage/daily", usageHandler.GetDailyUsage)
	}

	return r
}
