package handlers

import (
	"chatpdf/backend/internal/services"
	"net/http"

	"github.com/gin-gonic/gin"
)

type UsageHandler struct {
	chatService *services.ChatService
	authService *services.AuthService
}

func NewUsageHandler(chatService *services.ChatService, authService *services.AuthService) *UsageHandler {
	return &UsageHandler{chatService: chatService, authService: authService}
}

// GetDailyUsage returns the current daily usage stats for the authenticated user.
func (h *UsageHandler) GetDailyUsage(c *gin.Context) {
	userID := c.GetString("userID")
	plan := h.authService.GetUserPlan(c.Request.Context(), userID)

	usage, err := h.chatService.GetDailyUsage(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch usage"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"plan":           plan,
		"messages_used":  usage.MessagesUsed,
		"messages_limit": usage.MessagesLimit,
		"sessions_used":  usage.SessionsUsed,
		"sessions_limit": usage.SessionsLimit,
		"resets_at":      usage.ResetsAt,
	})
}
