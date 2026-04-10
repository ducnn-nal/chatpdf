package handlers

import (
	"chatpdf/backend/internal/models"
	"chatpdf/backend/internal/services"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
)

type ChatHandler struct {
	chatService *services.ChatService
	authService *services.AuthService
}

func NewChatHandler(chatService *services.ChatService, authService *services.AuthService) *ChatHandler {
	return &ChatHandler{chatService: chatService, authService: authService}
}

func (h *ChatHandler) GetSessions(c *gin.Context) {
	documentID := c.Param("id")
	sessions, err := h.chatService.GetDocumentSessions(c.Request.Context(), documentID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if sessions == nil {
		sessions = []*models.ChatSession{}
	}
	c.JSON(http.StatusOK, sessions)
}

func (h *ChatHandler) GetMessages(c *gin.Context) {
	sessionID := c.Param("sessionId")
	messages, err := h.chatService.GetSessionMessages(c.Request.Context(), sessionID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if messages == nil {
		messages = []*models.Message{}
	}
	c.JSON(http.StatusOK, messages)
}

func (h *ChatHandler) SetFeedback(c *gin.Context) {
	messageID := c.Param("messageId")
	var body struct {
		Feedback string `json:"feedback"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid body"})
		return
	}
	if err := h.chatService.SetMessageFeedback(c.Request.Context(), messageID, body.Feedback); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// enforceFreeChat checks all free-plan chat limits and writes a 403 JSON response if exceeded.
// Returns a non-nil error when the request should be aborted.
func (h *ChatHandler) enforceFreeChat(c *gin.Context, userID, documentID string) error {
	ctx := c.Request.Context()

	// 1. Max questions per document
	qCount, _ := h.chatService.CountUserMessagesInDoc(ctx, documentID)
	if qCount >= models.LimitFreeMaxQuestions {
		c.JSON(http.StatusForbidden, gin.H{
			"error":      fmt.Sprintf("Free plan limit: %d questions per document. Upgrade to Plus for unlimited questions.", models.LimitFreeMaxQuestions),
			"limit_type": "question_count",
		})
		return fmt.Errorf("limit")
	}

	if userID == "" {
		return nil
	}

	// 2. Max messages per day
	dayCount, _ := h.chatService.CountUserMessagesToday(ctx, userID)
	if dayCount >= models.LimitFreeMaxMsgsPerDay {
		c.JSON(http.StatusForbidden, gin.H{
			"error":      fmt.Sprintf("Free plan limit: %d messages per day. Upgrade to Plus for unlimited messages.", models.LimitFreeMaxMsgsPerDay),
			"limit_type": "daily_message_count",
		})
		return fmt.Errorf("limit")
	}

	// 3. Max sessions per day
	sessionCount, _ := h.chatService.CountUserSessionsToday(ctx, userID)
	// Only counts if this document doesn't already have a session started today.
	hasSession, _ := h.chatService.DocumentHasSessionToday(ctx, documentID)
	if !hasSession && sessionCount >= models.LimitFreeMaxSessions {
		c.JSON(http.StatusForbidden, gin.H{
			"error":      fmt.Sprintf("Free plan limit: %d chat conversations per day. Resets at midnight. Upgrade to Plus for unlimited conversations.", models.LimitFreeMaxSessions),
			"limit_type": "session_count",
		})
		return fmt.Errorf("limit")
	}

	return nil
}

func (h *ChatHandler) StreamChat(c *gin.Context) {
	var req models.ChatRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "message is required"})
		return
	}

	documentID := c.Param("id")
	userID := c.GetString("userID")
	plan := h.authService.GetUserPlan(c.Request.Context(), userID)

	// Enforce free plan limits
	if plan == models.PlanFree {
		if err := h.enforceFreeChat(c, userID, documentID); err != nil {
			return
		}
	}

	// Model selection: only Plus users can request premium model
	if req.Model == "premium" && plan != models.PlanPlus {
		req.Model = ""
	}

	// Get or create session
	session, err := h.chatService.GetOrCreateSession(c.Request.Context(), documentID, req.SessionID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create session"})
		return
	}

	// Set SSE headers
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Session-ID", session.ID)

	// Send session ID as first event
	c.Writer.WriteString("data: {\"session_id\":\"" + session.ID + "\",\"type\":\"session\"}\n\n")
	c.Writer.Flush()

	// Stream the response
	lang := req.Lang
	assistantMsg, err := h.chatService.StreamChat(c.Request.Context(), documentID, session.ID, req.Message, lang, req.Model, c.Writer)
	if err != nil {
		c.Writer.WriteString("data: {\"error\":\"" + err.Error() + "\"}\n\n")
		c.Writer.Flush()
		return
	}

	// Send sources event so the client can render inline citations
	if assistantMsg != nil && len(assistantMsg.Sources) > 0 {
		type sourcesEvent struct {
			Type    string          `json:"type"`
			Sources []models.Source `json:"sources"`
		}
		evtJSON, _ := json.Marshal(sourcesEvent{Type: "sources", Sources: assistantMsg.Sources})
		c.Writer.WriteString("data: " + string(evtJSON) + "\n\n")
		c.Writer.Flush()
	}

	// Send done signal
	c.Writer.WriteString("data: [DONE]\n\n")
	c.Writer.Flush()
}
