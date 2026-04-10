package handlers

import (
	"chatpdf/backend/internal/models"
	"chatpdf/backend/internal/services"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
)

type FolderHandler struct {
	folderService *services.FolderService
	chatService   *services.ChatService
	authService   *services.AuthService
}

func NewFolderHandler(folderService *services.FolderService, chatService *services.ChatService, authService *services.AuthService) *FolderHandler {
	return &FolderHandler{folderService: folderService, chatService: chatService, authService: authService}
}

func (h *FolderHandler) Create(c *gin.Context) {
	userID := c.GetString("userID")
	if userID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Login required to create folders"})
		return
	}

	var body struct {
		Name string `json:"name" binding:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Folder name is required"})
		return
	}

	folder, err := h.folderService.Create(c.Request.Context(), userID, body.Name)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, folder)
}

func (h *FolderHandler) List(c *gin.Context) {
	userID := c.GetString("userID")
	folders, err := h.folderService.List(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if folders == nil {
		folders = []*models.Folder{}
	}
	c.JSON(http.StatusOK, folders)
}

func (h *FolderHandler) GetByID(c *gin.Context) {
	folder, err := h.folderService.GetByID(c.Request.Context(), c.Param("id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Folder not found"})
		return
	}
	c.JSON(http.StatusOK, folder)
}

func (h *FolderHandler) Delete(c *gin.Context) {
	folderID := c.Param("id")
	folder, err := h.folderService.GetByID(c.Request.Context(), folderID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Folder not found"})
		return
	}
	if folder.UserID != c.GetString("userID") {
		c.JSON(http.StatusForbidden, gin.H{"error": "Forbidden"})
		return
	}
	if err := h.folderService.Delete(c.Request.Context(), folderID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *FolderHandler) ListDocuments(c *gin.Context) {
	docs, err := h.folderService.ListDocuments(c.Request.Context(), c.Param("id"))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if docs == nil {
		docs = []*models.Document{}
	}
	c.JSON(http.StatusOK, docs)
}

func (h *FolderHandler) GetSessions(c *gin.Context) {
	sessions, err := h.chatService.GetFolderSessions(c.Request.Context(), c.Param("id"))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if sessions == nil {
		sessions = []*models.ChatSession{}
	}
	c.JSON(http.StatusOK, sessions)
}

func (h *FolderHandler) StreamChat(c *gin.Context) {
	folderID := c.Param("id")

	var req models.ChatRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "message is required"})
		return
	}

	// Get all ready documents in the folder
	docIDs, err := h.folderService.ReadyDocumentIDs(c.Request.Context(), folderID)
	if err != nil || len(docIDs) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "No ready documents in this folder"})
		return
	}

	userID := c.GetString("userID")
	plan := h.authService.GetUserPlan(c.Request.Context(), userID)
	if req.Model == "premium" && plan != models.PlanPlus {
		req.Model = ""
	}

	session, err := h.chatService.GetOrCreateFolderSession(c.Request.Context(), folderID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create session"})
		return
	}

	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Session-ID", session.ID)

	c.Writer.WriteString("data: {\"session_id\":\"" + session.ID + "\",\"type\":\"session\"}\n\n")
	c.Writer.Flush()

	lang := req.Lang

	assistantMsg, err := h.chatService.StreamFolderChat(c.Request.Context(), docIDs, session.ID, req.Message, lang, req.Model, c.Writer)
	if err != nil {
		c.Writer.WriteString("data: {\"error\":\"" + err.Error() + "\"}\n\n")
		c.Writer.Flush()
		return
	}

	if assistantMsg != nil && len(assistantMsg.Sources) > 0 {
		type sourcesEvent struct {
			Type    string          `json:"type"`
			Sources []models.Source `json:"sources"`
		}
		evtJSON, _ := json.Marshal(sourcesEvent{Type: "sources", Sources: assistantMsg.Sources})
		c.Writer.WriteString(fmt.Sprintf("data: %s\n\n", string(evtJSON)))
		c.Writer.Flush()
	}

	c.Writer.WriteString("data: [DONE]\n\n")
	c.Writer.Flush()
}
