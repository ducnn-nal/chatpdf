package handlers

import (
	"chatpdf/backend/internal/models"
	"chatpdf/backend/internal/services"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func userPlan(c *gin.Context, authService *services.AuthService) models.Plan {
	userID := c.GetString("userID")
	return authService.GetUserPlan(c.Request.Context(), userID)
}

const (
	errDocNotFound  = "Document not found"
	headerCT        = "Content-Type"
	mimeHTML        = "text/html; charset=utf-8"
)

type DocumentHandler struct {
	docService    *services.DocumentService
	chatService   *services.ChatService
	authService   *services.AuthService
	folderService *services.FolderService
}

func NewDocumentHandler(docService *services.DocumentService, chatService *services.ChatService, authService *services.AuthService, folderService *services.FolderService) *DocumentHandler {
	return &DocumentHandler{docService: docService, chatService: chatService, authService: authService, folderService: folderService}
}

func (h *DocumentHandler) Upload(c *gin.Context) {
	file, header, err := c.Request.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "No file provided"})
		return
	}
	defer file.Close()

	// Validate file type
	ext := strings.ToLower(filepath.Ext(header.Filename))
	allowedExts := map[string]bool{
		".pdf": true, ".doc": true, ".docx": true,
		".ppt": true, ".pptx": true,
		".odt": true, ".odp": true,
		".rtf": true,
		".html": true, ".htm": true,
		".md": true,
		".txt": true,
		".jpg": true, ".jpeg": true, ".png": true,
	}
	if !allowedExts[ext] {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Unsupported file type"})
		return
	}

	userID := c.GetString("userID")
	plan := userPlan(c, h.authService)

	// Enforce document count limit for free/guest users
	if plan == models.PlanFree && userID != "" {
		count, _ := h.docService.CountByUser(c.Request.Context(), userID)
		if count >= models.LimitFreeMaxDocs {
			c.JSON(http.StatusForbidden, gin.H{
				"error":       fmt.Sprintf("Free plan limit: %d documents. Upgrade to Plus for unlimited documents.", models.LimitFreeMaxDocs),
				"limit_type":  "document_count",
			})
			return
		}
	}

	// File size limit: Plus 150MB, free 10MB
	var maxFileMB int64 = models.LimitFreeMaxFileMB
	if plan == models.PlanPlus {
		maxFileMB = models.LimitPlusMaxFileMB
	}
	maxSize := maxFileMB * 1024 * 1024
	if header.Size > maxSize {
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("File too large. Maximum %dMB for your plan.", maxFileMB)})
		return
	}

	// Create upload directory
	uploadDir := os.Getenv("UPLOAD_DIR")
	if uploadDir == "" {
		uploadDir = "./uploads"
	}

	// Each document gets its own upload dir: uploads/{uuid}/
	uploadDirID := uuid.New().String()
	docDir := filepath.Join(uploadDir, uploadDirID)
	os.MkdirAll(docDir, 0755)

	// Original file stored as: {uuid}/{uuid}.ext
	storedName := uploadDirID + "/" + uploadDirID + ext
	filePath := filepath.Join(uploadDir, storedName)

	// Save file
	dst, err := os.Create(filePath)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save file"})
		return
	}
	defer dst.Close()

	buf := make([]byte, 32*1024)
	for {
		n, err := file.Read(buf)
		if n > 0 {
			dst.Write(buf[:n])
		}
		if err != nil {
			break
		}
	}

	// Create document record (optional folder_id from form field)
	folderID := c.Request.FormValue("folder_id") // user-created folder, not upload dir
	if folderID != "" {
		existing, _ := h.folderService.ListDocuments(c.Request.Context(), folderID)
		if len(existing) > 0 {
			os.Remove(filePath)
			c.JSON(http.StatusBadRequest, gin.H{"error": "Folder already has documents. Remove existing documents before uploading new ones."})
			return
		}
	}
	fileType := strings.TrimPrefix(ext, ".")
	doc, err := h.docService.Create(c.Request.Context(), userID, header.Filename, storedName, fileType, header.Size, folderID)
	if err != nil {
		os.Remove(filePath)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create document record"})
		return
	}

	// Process document asynchronously
	go h.docService.ProcessDocument(doc.ID, filePath)

	c.JSON(http.StatusCreated, doc)
}

func (h *DocumentHandler) List(c *gin.Context) {
	userID := c.GetString("userID")
	docs, err := h.docService.List(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	if docs == nil {
		docs = []*models.Document{}
	}

	c.JSON(http.StatusOK, docs)
}

func (h *DocumentHandler) GetByID(c *gin.Context) {
	doc, ok := h.requireOwned(c)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, doc)
}

func (h *DocumentHandler) Delete(c *gin.Context) {
	if _, ok := h.requireOwned(c); !ok {
		return
	}
	id := c.Param("id")
	if err := h.docService.Delete(c.Request.Context(), id); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Document deleted"})
}

// requireOwned fetches the document and verifies ownership.
// Guest docs (UserID == "") are accessible to everyone.
// Owned docs require the caller to be the owner.
func (h *DocumentHandler) requireOwned(c *gin.Context) (*models.Document, bool) {
	id := c.Param("id")
	doc, err := h.docService.GetByID(c.Request.Context(), id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": errDocNotFound})
		return nil, false
	}
	if doc.UserID != "" && doc.UserID != c.GetString("userID") {
		c.JSON(http.StatusForbidden, gin.H{"error": "Access denied"})
		return nil, false
	}
	return doc, true
}

func (h *DocumentHandler) GenerateQuiz(c *gin.Context) {
	doc, ok := h.requireOwned(c)
	if !ok {
		return
	}
	quiz, err := h.chatService.GenerateQuiz(c.Request.Context(), doc.ID, 5)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Failed to generate quiz: %v", err)})
		return
	}
	c.JSON(http.StatusOK, quiz)
}

func (h *DocumentHandler) ServeFile(c *gin.Context) {
	doc, ok := h.requireOwned(c)
	if !ok {
		return
	}

	uploadDir := os.Getenv("UPLOAD_DIR")
	if uploadDir == "" {
		uploadDir = "./uploads"
	}

	srcPath := filepath.Join(uploadDir, doc.Name)

	// Non-PDF, non-image files: serve as PDF so the frontend viewer can render them.
	isImage := doc.FileType == "jpg" || doc.FileType == "jpeg" || doc.FileType == "png"
	if doc.FileType != "pdf" && !isImage {
		pdfPath, err := services.ConvertToPDF(srcPath)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("PDF conversion failed: %v", err)})
			return
		}
		c.Header("Content-Disposition", "inline; filename=\""+strings.TrimSuffix(doc.OriginalName, filepath.Ext(doc.OriginalName))+".pdf\"")
		c.Header(headerCT, "application/pdf")
		c.File(pdfPath)
		return
	}

	mimeTypes := map[string]string{
		"pdf":  "application/pdf",
		"jpg":  "image/jpeg",
		"jpeg": "image/jpeg",
		"png":  "image/png",
	}
	mime := mimeTypes[doc.FileType]
	if mime == "" {
		mime = "application/octet-stream"
	}

	c.Header("Content-Disposition", "inline; filename=\""+doc.OriginalName+"\"")
	c.Header(headerCT, mime)
	c.File(srcPath)
}

func (h *DocumentHandler) ServeHTML(c *gin.Context) {
	doc, ok := h.requireOwned(c)
	if !ok {
		return
	}

	uploadDir := os.Getenv("UPLOAD_DIR")
	if uploadDir == "" {
		uploadDir = "./uploads"
	}

	srcPath := filepath.Join(uploadDir, doc.Name)
	docDir := filepath.Dir(srcPath)

	// Always render via pdftohtml so the output preserves the original
	// visual layout (fonts, positioning, images). Docling blocks are used
	// only for the RAG pipeline (chunking / embedding / search).
	pdfPath := srcPath
	if doc.FileType != "pdf" {
		converted, convErr := services.ConvertToPDF(srcPath)
		if convErr != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("PDF conversion failed: %v", convErr)})
			return
		}
		pdfPath = converted
	}

	htmlName := strings.TrimSuffix(filepath.Base(doc.Name), filepath.Ext(doc.Name)) + ".html"
	htmlPath := filepath.Join(docDir, htmlName)

	if _, statErr := os.Stat(htmlPath); os.IsNotExist(statErr) {
		if convErr := services.ConvertPDFToHTML(pdfPath, docDir, htmlName); convErr != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("HTML conversion failed: %v", convErr)})
			return
		}
	}

	c.Header(headerCT, mimeHTML)
	c.File(htmlPath)
}

func (h *DocumentHandler) GenerateSummary(c *gin.Context) {
	doc, ok := h.requireOwned(c)
	if !ok {
		return
	}

	summary, err := h.chatService.GenerateSummary(c.Request.Context(), doc.ID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Failed to generate summary: %v", err)})
		return
	}
	c.JSON(http.StatusOK, gin.H{"summary": summary, "document_id": doc.ID})
}
