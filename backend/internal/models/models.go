package models

import (
	"time"
)

// Plan represents the user subscription tier.
type Plan string

const (
	PlanFree Plan = "free"
	PlanPlus Plan = "plus"
)

// Limits per plan.
const (
	LimitFreeMaxFileMB       int64 = 10
	LimitPlusMaxFileMB       int64 = 150
	LimitFreeMaxDocs         int   = 5
	LimitFreeMaxQuestions    int   = 10
	LimitFreeMaxMsgsPerDay   int   = 20
	LimitFreeMaxSessions     int   = 2
)

type User struct {
	ID            string     `json:"id"`
	Email         string     `json:"email"`
	Name          string     `json:"name"`
	AvatarURL     string     `json:"avatar_url"`
	Provider      string     `json:"provider"` // "local" | "google"
	ProviderID    string     `json:"-"`
	PasswordHash  string     `json:"-"`
	Plan          Plan       `json:"plan"`
	PlanExpiresAt *time.Time `json:"plan_expires_at,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

type DocumentStatus string

const (
	StatusProcessing DocumentStatus = "processing"
	StatusReady      DocumentStatus = "ready"
	StatusError      DocumentStatus = "error"
)

type Folder struct {
	ID        string    `json:"id"`
	UserID    string    `json:"user_id"`
	Name      string    `json:"name"`
	DocCount  int       `json:"doc_count,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type Document struct {
	ID           string         `json:"id"`
	UserID       string         `json:"user_id"`
	FolderID     string         `json:"folder_id,omitempty"`
	Name         string         `json:"name"`
	OriginalName string         `json:"original_name"`
	FileType     string         `json:"file_type"`
	FileSize     int64          `json:"file_size"`
	Status       DocumentStatus `json:"status"`
	PageCount    int            `json:"page_count"`
	WordCount    int            `json:"word_count"`
	ErrorMessage string         `json:"error_message,omitempty"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
}

type Chunk struct {
	ID         string    `json:"id"`
	DocumentID string    `json:"document_id"`
	Content    string    `json:"content"`
	ChunkIndex int       `json:"chunk_index"`
	PageNumber int       `json:"page_number"`
	PageStart  int       `json:"page_start"`
	BlockID    string    `json:"block_id,omitempty"`
	TokenCount int       `json:"token_count"`
	CreatedAt  time.Time `json:"created_at"`
}

// DocumentBlock is a single semantic unit produced by Docling.
type DocumentBlock struct {
	ID         string      `json:"id"`
	DocumentID string      `json:"document_id"`
	BlockIndex int         `json:"block_index"`
	BlockType  string      `json:"block_type"`
	Content    string      `json:"content"`
	PageNumber int         `json:"page_number"`
	Bbox       *BlockBbox  `json:"bbox,omitempty"`
}

type BlockBbox struct {
	L float64 `json:"l"`
	T float64 `json:"t"`
	R float64 `json:"r"`
	B float64 `json:"b"`
}

type ChatSession struct {
	ID         string    `json:"id"`
	DocumentID string    `json:"document_id,omitempty"`
	FolderID   string    `json:"folder_id,omitempty"`
	Title      string    `json:"title"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type MessageRole string

const (
	RoleUser      MessageRole = "user"
	RoleAssistant MessageRole = "assistant"
)

type Source struct {
	ChunkID      string      `json:"chunk_id"`
	BlockID      string      `json:"block_id,omitempty"`
	BlockType    string      `json:"block_type,omitempty"`
	DocumentID   string      `json:"document_id,omitempty"`
	DocumentName string      `json:"document_name,omitempty"`
	Content      string      `json:"content"`
	PageNumber   int         `json:"page_number"`
	PageStart    int         `json:"page_start"`
	// Bbox is the bounding box of the primary block (PDF coordinate space, origin bottom-left).
	// Present only when the document was processed via Docling.
	Bbox         *BlockBbox  `json:"bbox,omitempty"`
	Score        float64     `json:"score"`
}

type Message struct {
	ID        string      `json:"id"`
	SessionID string      `json:"session_id"`
	Role      MessageRole `json:"role"`
	Content   string      `json:"content"`
	Sources   []Source    `json:"sources,omitempty"`
	Feedback  string      `json:"feedback,omitempty"` // "like", "dislike", or ""
	CreatedAt time.Time   `json:"created_at"`
}

type ChatRequest struct {
	SessionID  string `json:"session_id"`
	DocumentID string `json:"document_id"`
	Message    string `json:"message" binding:"required"`
	Lang       string `json:"lang"`   // "en" or "vi"
	Model      string `json:"model"`  // "standard" | "premium" — Plus only
}

type QuizQuestion struct {
	Question string   `json:"question"`
	Options  []string `json:"options"`
	Answer   string   `json:"answer"`
	Explanation string `json:"explanation"`
}

type QuizResponse struct {
	DocumentID string         `json:"document_id"`
	Questions  []QuizQuestion `json:"questions"`
}
