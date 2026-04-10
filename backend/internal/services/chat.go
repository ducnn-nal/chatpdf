package services

import (
	"chatpdf/backend/internal/database"
	"chatpdf/backend/internal/models"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	openai "github.com/sashabaranov/go-openai"
)

// Ensure models package is used (DailyUsage references it).
var _ = models.PlanFree

type ChatService struct {
	docService *DocumentService
}

func NewChatService(docService *DocumentService) *ChatService {
	return &ChatService{docService: docService}
}

// GetOrCreateSession always returns the single session for a document.
// Each document has exactly one chat session.
func (s *ChatService) GetOrCreateSession(ctx context.Context, documentID, _ string) (*models.ChatSession, error) {
	// Try to find the existing session for this document
	session := &models.ChatSession{}
	err := database.Pool.QueryRow(ctx, `
		SELECT id, document_id, COALESCE(title, ''), created_at, updated_at
		FROM chat_sessions WHERE document_id = $1
		ORDER BY created_at ASC LIMIT 1
	`, documentID).Scan(&session.ID, &session.DocumentID, &session.Title, &session.CreatedAt, &session.UpdatedAt)
	if err == nil {
		return session, nil
	}

	// Create the one session for this document
	session = &models.ChatSession{
		ID:         uuid.New().String(),
		DocumentID: documentID,
		Title:      "Chat",
		CreatedAt:  time.Now(),
		UpdatedAt:  time.Now(),
	}

	_, err = database.Pool.Exec(ctx, `
		INSERT INTO chat_sessions (id, document_id, title, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5)
	`, session.ID, session.DocumentID, session.Title, session.CreatedAt, session.UpdatedAt)

	return session, err
}

func (s *ChatService) GetSessionMessages(ctx context.Context, sessionID string) ([]*models.Message, error) {
	rows, err := database.Pool.Query(ctx, `
		SELECT id, session_id, role, content, COALESCE(sources::text, '[]'), COALESCE(feedback, ''), created_at
		FROM messages WHERE session_id = $1 ORDER BY created_at ASC
	`, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var messages []*models.Message
	for rows.Next() {
		msg := &models.Message{}
		var sourcesJSON string
		if err := rows.Scan(&msg.ID, &msg.SessionID, &msg.Role, &msg.Content, &sourcesJSON, &msg.Feedback, &msg.CreatedAt); err != nil {
			return nil, err
		}
		json.Unmarshal([]byte(sourcesJSON), &msg.Sources)
		messages = append(messages, msg)
	}
	return messages, nil
}

// CountUserMessagesInDoc returns the number of user-role messages in the session for a document.
func (s *ChatService) CountUserMessagesInDoc(ctx context.Context, documentID string) (int, error) {
	var count int
	err := database.Pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM messages m
		JOIN chat_sessions cs ON m.session_id = cs.id
		WHERE cs.document_id = $1 AND m.role = 'user'
	`, documentID).Scan(&count)
	return count, err
}

// dailyWindowStart returns the start of the current daily usage window.
// The window resets at 07:00 local server time every day.
func dailyWindowStart() time.Time {
	now := time.Now()
	reset := time.Date(now.Year(), now.Month(), now.Day(), 7, 0, 0, 0, now.Location())
	if now.Before(reset) {
		reset = reset.Add(-24 * time.Hour)
	}
	return reset
}

// CountUserMessagesToday counts user-role messages since the daily window start (07:00).
func (s *ChatService) CountUserMessagesToday(ctx context.Context, userID string) (int, error) {
	var count int
	err := database.Pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM messages m
		JOIN chat_sessions cs ON m.session_id = cs.id
		JOIN documents d ON cs.document_id = d.id
		WHERE d.user_id = $1 AND m.role = 'user'
		  AND m.created_at >= $2
	`, userID, dailyWindowStart()).Scan(&count)
	return count, err
}

// CountUserSessionsToday counts chat sessions created since the daily window start (07:00).
func (s *ChatService) CountUserSessionsToday(ctx context.Context, userID string) (int, error) {
	var count int
	err := database.Pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM chat_sessions cs
		JOIN documents d ON cs.document_id = d.id
		WHERE d.user_id = $1 AND cs.created_at >= $2
	`, userID, dailyWindowStart()).Scan(&count)
	return count, err
}

// DocumentHasSessionToday returns true if the document already has a session since the daily window start.
func (s *ChatService) DocumentHasSessionToday(ctx context.Context, documentID string) (bool, error) {
	var count int
	err := database.Pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM chat_sessions WHERE document_id = $1 AND created_at >= $2`,
		documentID, dailyWindowStart(),
	).Scan(&count)
	return count > 0, err
}

// DailyUsage holds the current window usage for a free user.
type DailyUsage struct {
	MessagesUsed  int       `json:"messages_used"`
	MessagesLimit int       `json:"messages_limit"`
	SessionsUsed  int       `json:"sessions_used"`
	SessionsLimit int       `json:"sessions_limit"`
	ResetsAt      time.Time `json:"resets_at"`
}

// GetDailyUsage returns usage stats for the current daily window.
func (s *ChatService) GetDailyUsage(ctx context.Context, userID string) (*DailyUsage, error) {
	msgs, err := s.CountUserMessagesToday(ctx, userID)
	if err != nil {
		return nil, err
	}
	sessions, err := s.CountUserSessionsToday(ctx, userID)
	if err != nil {
		return nil, err
	}
	// Next reset = window start + 24h
	resetsAt := dailyWindowStart().Add(24 * time.Hour)
	return &DailyUsage{
		MessagesUsed:  msgs,
		MessagesLimit: models.LimitFreeMaxMsgsPerDay,
		SessionsUsed:  sessions,
		SessionsLimit: models.LimitFreeMaxSessions,
		ResetsAt:      resetsAt,
	}, nil
}

func (s *ChatService) SetMessageFeedback(ctx context.Context, messageID, feedback string) error {
	var val interface{}
	if feedback == "like" || feedback == "dislike" {
		val = feedback
	}
	_, err := database.Pool.Exec(ctx,
		`UPDATE messages SET feedback = $1 WHERE id = $2`,
		val, messageID,
	)
	return err
}

// GetOrCreateFolderSession returns (or creates) the single chat session for a folder.
func (s *ChatService) GetOrCreateFolderSession(ctx context.Context, folderID string) (*models.ChatSession, error) {
	session := &models.ChatSession{}
	err := database.Pool.QueryRow(ctx, `
		SELECT id, COALESCE(document_id::text,''), COALESCE(folder_id::text,''), COALESCE(title,''), created_at, updated_at
		FROM chat_sessions WHERE folder_id = $1
		ORDER BY created_at ASC LIMIT 1
	`, folderID).Scan(&session.ID, &session.DocumentID, &session.FolderID, &session.Title, &session.CreatedAt, &session.UpdatedAt)
	if err == nil {
		return session, nil
	}

	session = &models.ChatSession{
		ID:        uuid.New().String(),
		FolderID:  folderID,
		Title:     "Folder Chat",
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
	_, err = database.Pool.Exec(ctx, `
		INSERT INTO chat_sessions (id, folder_id, title, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5)
	`, session.ID, folderID, session.Title, session.CreatedAt, session.UpdatedAt)
	return session, err
}

// GetFolderSessions returns chat sessions for a folder.
func (s *ChatService) GetFolderSessions(ctx context.Context, folderID string) ([]*models.ChatSession, error) {
	rows, err := database.Pool.Query(ctx, `
		SELECT id, COALESCE(document_id::text,''), COALESCE(folder_id::text,''), COALESCE(title,''), created_at, updated_at
		FROM chat_sessions WHERE folder_id = $1 ORDER BY created_at DESC
	`, folderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var sessions []*models.ChatSession
	for rows.Next() {
		sess := &models.ChatSession{}
		if err := rows.Scan(&sess.ID, &sess.DocumentID, &sess.FolderID, &sess.Title, &sess.CreatedAt, &sess.UpdatedAt); err != nil {
			return nil, err
		}
		sessions = append(sessions, sess)
	}
	return sessions, nil
}

// StreamFolderChat performs RAG across all documents in the folder and streams the response.
func (s *ChatService) StreamFolderChat(ctx context.Context, documentIDs []string, sessionID, userMessage, lang, modelHint string, writer io.Writer) (*models.Message, error) {
	// 1. Retrieve relevant chunks across all folder documents
	sources, err := s.docService.SearchSimilarChunksMulti(ctx, documentIDs, userMessage, 8)
	if err != nil {
		return nil, fmt.Errorf("search chunks: %w", err)
	}

	// 2. Build context
	var contextBuilder strings.Builder
	contextBuilder.WriteString("Relevant document excerpts:\n\n")
	for i, src := range sources {
		label := src.DocumentName
		if label == "" {
			label = "document"
		}
		contextBuilder.WriteString(fmt.Sprintf("[Excerpt %d] (from \"%s\"):\n%s\n\n", i+1, label, src.Content))
	}

	// 3. Get conversation history
	history, _ := s.GetSessionMessages(ctx, sessionID)

	// 4. Build LLM messages
	systemPrompt := buildSystemPrompt(lang)

	llmMessages := []openai.ChatCompletionMessage{
		{Role: openai.ChatMessageRoleSystem, Content: systemPrompt},
		{Role: openai.ChatMessageRoleSystem, Content: contextBuilder.String()},
	}

	start := 0
	if len(history) > 10 {
		start = len(history) - 10
	}
	for _, msg := range history[start:] {
		role := openai.ChatMessageRoleUser
		if msg.Role == models.RoleAssistant {
			role = openai.ChatMessageRoleAssistant
		}
		llmMessages = append(llmMessages, openai.ChatCompletionMessage{Role: role, Content: msg.Content})
	}
	llmMessages = append(llmMessages, openai.ChatCompletionMessage{
		Role:    openai.ChatMessageRoleUser,
		Content: userMessage,
	})

	// 5. Save user message
	userMsg := &models.Message{
		ID:        uuid.New().String(),
		SessionID: sessionID,
		Role:      models.RoleUser,
		Content:   userMessage,
		CreatedAt: time.Now(),
	}
	s.saveMessage(ctx, userMsg, nil)

	// 6. Stream LLM response
	model := ChatModel()
	if modelHint == "premium" {
		model = PremiumChatModel()
	}
	client := getOpenAIClient()
	stream, err := client.CreateChatCompletionStream(ctx, openai.ChatCompletionRequest{
		Model:       model,
		Messages:    llmMessages,
		Stream:      true,
		Temperature: 0.2,
		MaxTokens:   2000,
	})
	if err != nil {
		return nil, fmt.Errorf("create chat stream: %w", err)
	}
	defer stream.Close()

	var fullResponse strings.Builder
	for {
		resp, err := stream.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			break
		}
		if len(resp.Choices) > 0 {
			delta := resp.Choices[0].Delta.Content
			fullResponse.WriteString(delta)
			fmt.Fprintf(writer, "data: %s\n\n", jsonEscape(delta))
		}
	}

	// 7. Annotate and save assistant message
	annotated := injectCitations(fullResponse.String(), sources)
	assistantMsg := &models.Message{
		ID:        uuid.New().String(),
		SessionID: sessionID,
		Role:      models.RoleAssistant,
		Content:   annotated,
		Sources:   sources,
		CreatedAt: time.Now(),
	}
	s.saveMessage(ctx, assistantMsg, sources)
	return assistantMsg, nil
}

func (s *ChatService) GetDocumentSessions(ctx context.Context, documentID string) ([]*models.ChatSession, error) {
	rows, err := database.Pool.Query(ctx, `
		SELECT id, document_id, COALESCE(title, ''), created_at, updated_at
		FROM chat_sessions WHERE document_id = $1 ORDER BY created_at DESC
	`, documentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var sessions []*models.ChatSession
	for rows.Next() {
		s := &models.ChatSession{}
		if err := rows.Scan(&s.ID, &s.DocumentID, &s.Title, &s.CreatedAt, &s.UpdatedAt); err != nil {
			return nil, err
		}
		sessions = append(sessions, s)
	}
	return sessions, nil
}

// langNames maps BCP-47 lang codes to their native language names used in
// the generic system prompt so the LLM knows which language to reply in.
var langNames = map[string]string{
	"en":    "English",
	"vi":    "Vietnamese (Tiếng Việt)",
	"es":    "Spanish (Español)",
	"fr":    "French (Français)",
	"zh":    "Chinese Simplified (中文)",
	"zh-TW": "Chinese Traditional (中文繁體)",
	"ja":    "Japanese (日本語)",
	"ko":    "Korean (한국어)",
	"id":    "Indonesian (Bahasa Indonesia)",
	"ms":    "Malay (Bahasa Melayu)",
	"de":    "German (Deutsch)",
	"it":    "Italian (Italiano)",
	"pt-BR": "Brazilian Portuguese (Português do Brasil)",
	"pt-PT": "European Portuguese (Português de Portugal)",
	"nl":    "Dutch (Nederlands)",
	"pl":    "Polish (Polski)",
	"ru":    "Russian (Русский)",
	"tr":    "Turkish (Türkçe)",
	"ar":    "Arabic (العربية)",
	"hi":    "Hindi (हिन्दी)",
	"bn":    "Bengali (বাংলা)",
	"th":    "Thai (ภาษาไทย)",
	"cs":    "Czech (Čeština)",
	"da":    "Danish (Dansk)",
	"fi":    "Finnish (Suomi)",
	"nb":    "Norwegian Bokmål (Norsk bokmål)",
	"sv":    "Swedish (Svenska)",
	"ro":    "Romanian (Română)",
	"hu":    "Hungarian (Magyar)",
	"hr":    "Croatian (Hrvatski)",
	"sk":    "Slovak (Slovenčina)",
	"bg":    "Bulgarian (Български)",
	"uk":    "Ukrainian (Українська)",
	"el":    "Greek (Ελληνικά)",
	"he":    "Hebrew (עברית)",
	"fil":   "Filipino",
	"pa":    "Punjabi (ਪੰਜਾਬੀ)",
	"ta":    "Tamil (தமிழ்)",
	"kn":    "Kannada (ಕನ್ನಡ)",
}

// buildSystemPrompt returns a language-specific system prompt.
// For languages without a hand-crafted prompt it injects the language name
// into a generic template so the LLM still replies in the right language.
func buildSystemPrompt(lang string) string {
	const base = `You are a helpful AI assistant that answers questions about documents.
Use ONLY the provided document excerpts to answer questions.
If the answer cannot be found in the excerpts, say so clearly.
Format your response in clear, readable markdown.
IMPORTANT: Whenever you use information from an excerpt, place an inline citation immediately after the relevant sentence or claim using the format [1], [2], [3], etc. The number must match the excerpt number (e.g., information from [Excerpt 2] gets cited as [2]). Every key claim must have a citation.
IMPORTANT: You MUST respond in %s. Do not switch to any other language.`

	// Hand-crafted prompts for languages with native phrasing
	switch lang {
	case "vi":
		return `Bạn là trợ lý AI hữu ích trả lời câu hỏi về tài liệu.
Chỉ sử dụng các đoạn trích từ tài liệu được cung cấp để trả lời câu hỏi.
Nếu câu trả lời không có trong các đoạn trích, hãy nói rõ điều đó.
Định dạng câu trả lời bằng markdown rõ ràng, dễ đọc.
QUAN TRỌNG: Mỗi khi sử dụng thông tin từ một đoạn trích, hãy đặt trích dẫn ngay sau câu hoặc luận điểm liên quan theo định dạng [1], [2], [3], v.v. Số phải khớp với số thứ tự đoạn trích. Mọi luận điểm quan trọng đều phải có trích dẫn.
QUAN TRỌNG: Luôn trả lời bằng tiếng Việt.`
	case "zh", "zh-TW":
		return `你是一个有用的AI助手，回答关于文档的问题。
仅使用提供的文档摘录来回答问题。
如果答案在摘录中找不到，请明确说明。
用清晰、易读的markdown格式化你的回答。
重要：每当你使用摘录中的信息时，立即在相关句子或论点后用[1]、[2]、[3]等格式添加内联引用。数字必须与摘录编号匹配。
重要：必须用中文回答。`
	case "ja":
		return `あなたはドキュメントに関する質問に答える役立つAIアシスタントです。
提供されたドキュメントの抜粋のみを使用して質問に答えてください。
抜粋から回答が見つからない場合は、その旨を明確に述べてください。
回答は明確で読みやすいマークダウンでフォーマットしてください。
重要：抜粋からの情報を使用する際は、関連する文や主張の直後に[1]、[2]、[3]などの形式でインライン引用を配置してください。番号は抜粋番号と一致している必要があります。
重要：必ず日本語で回答してください。`
	case "ko":
		return `당신은 문서에 관한 질문에 답변하는 유용한 AI 어시스턴트입니다.
질문에 답변할 때 제공된 문서 발췌문만 사용하세요.
발췌문에서 답변을 찾을 수 없는 경우 명확하게 말씀해 주세요.
답변을 명확하고 읽기 쉬운 마크다운으로 형식화하세요.
중요: 발췌문의 정보를 사용할 때마다 관련 문장이나 주장 바로 뒤에 [1], [2], [3] 등의 형식으로 인라인 인용을 배치하세요. 번호는 발췌문 번호와 일치해야 합니다.
중요: 반드시 한국어로 답변하세요.`
	}

	// Generic template for all other languages
	name, ok := langNames[lang]
	if !ok {
		name = "English" // ultimate fallback
	}
	return fmt.Sprintf(base, name)
}

// StreamChat performs RAG and streams the LLM response.
// modelHint: "premium" uses a higher-quality model (Plus only); anything else uses the default.
func (s *ChatService) StreamChat(ctx context.Context, documentID, sessionID, userMessage, lang, modelHint string, writer io.Writer) (*models.Message, error) {
	// 1. Retrieve relevant chunks
	sources, err := s.docService.SearchSimilarChunks(ctx, documentID, userMessage, 8)
	if err != nil {
		return nil, fmt.Errorf("search chunks: %w", err)
	}

	// 2. Build context from retrieved chunks
	var contextBuilder strings.Builder
	contextBuilder.WriteString("Relevant document excerpts:\n\n")
	for i, src := range sources {
		contextBuilder.WriteString(fmt.Sprintf("[Excerpt %d]:\n%s\n\n", i+1, src.Content))
	}

	// 3. Get conversation history (last 10 messages)
	history, _ := s.GetSessionMessages(ctx, sessionID)

	// 4. Build messages for LLM
	systemPrompt := buildSystemPrompt(lang)

	llmMessages := []openai.ChatCompletionMessage{
		{Role: openai.ChatMessageRoleSystem, Content: systemPrompt},
		{Role: openai.ChatMessageRoleSystem, Content: contextBuilder.String()},
	}

	// Add recent history
	start := 0
	if len(history) > 10 {
		start = len(history) - 10
	}
	for _, msg := range history[start:] {
		role := openai.ChatMessageRoleUser
		if msg.Role == models.RoleAssistant {
			role = openai.ChatMessageRoleAssistant
		}
		llmMessages = append(llmMessages, openai.ChatCompletionMessage{
			Role:    role,
			Content: msg.Content,
		})
	}

	llmMessages = append(llmMessages, openai.ChatCompletionMessage{
		Role:    openai.ChatMessageRoleUser,
		Content: userMessage,
	})

	// 5. Save user message
	userMsg := &models.Message{
		ID:        uuid.New().String(),
		SessionID: sessionID,
		Role:      models.RoleUser,
		Content:   userMessage,
		CreatedAt: time.Now(),
	}
	s.saveMessage(ctx, userMsg, nil)

	// 6. Stream LLM response
	model := ChatModel()
	if modelHint == "premium" {
		model = PremiumChatModel()
	}
	client := getOpenAIClient()
	stream, err := client.CreateChatCompletionStream(ctx, openai.ChatCompletionRequest{
		Model:       model,
		Messages:    llmMessages,
		Stream:      true,
		Temperature: 0.2,
		MaxTokens:   2000,
	})
	if err != nil {
		return nil, fmt.Errorf("create chat stream: %w", err)
	}
	defer stream.Close()

	var fullResponse strings.Builder
	for {
		resp, err := stream.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			break
		}
		if len(resp.Choices) > 0 {
			delta := resp.Choices[0].Delta.Content
			fullResponse.WriteString(delta)
			fmt.Fprintf(writer, "data: %s\n\n", jsonEscape(delta))
		}
	}

	// 7. Inject citations if LLM didn't produce them, then save
	annotated := injectCitations(fullResponse.String(), sources)
	assistantMsg := &models.Message{
		ID:        uuid.New().String(),
		SessionID: sessionID,
		Role:      models.RoleAssistant,
		Content:   annotated,
		Sources:   sources,
		CreatedAt: time.Now(),
	}
	s.saveMessage(ctx, assistantMsg, sources)

	return assistantMsg, nil
}

func (s *ChatService) saveMessage(ctx context.Context, msg *models.Message, sources []models.Source) {
	sourcesJSON, _ := json.Marshal(sources)
	database.Pool.Exec(ctx, `
		INSERT INTO messages (id, session_id, role, content, sources, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)
	`, msg.ID, msg.SessionID, msg.Role, msg.Content, sourcesJSON, msg.CreatedAt)
}

func (s *ChatService) updateSessionTitle(ctx context.Context, sessionID, firstMessage string) {
	// Only update if title is still "New Chat"
	title := firstMessage
	if len(title) > 60 {
		title = title[:60] + "..."
	}
	database.Pool.Exec(ctx, `
		UPDATE chat_sessions SET title = $1, updated_at = NOW()
		WHERE id = $2 AND title = 'New Chat'
	`, title, sessionID)
}

// GenerateQuiz creates quiz questions from the document
func (s *ChatService) GenerateQuiz(ctx context.Context, documentID string, numQuestions int) (*models.QuizResponse, error) {
	// Get random chunks from document
	rows, err := database.Pool.Query(ctx, `
		SELECT content FROM chunks WHERE document_id = $1
		ORDER BY RANDOM() LIMIT 10
	`, documentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var contextParts []string
	for rows.Next() {
		var content string
		if err := rows.Scan(&content); err != nil {
			continue
		}
		contextParts = append(contextParts, content)
	}

	if len(contextParts) == 0 {
		return nil, fmt.Errorf("no content found for document")
	}

	context := strings.Join(contextParts, "\n\n")
	if len(context) > 8000 {
		context = context[:8000]
	}

	prompt := fmt.Sprintf(`Based on the following document excerpts, create %d multiple-choice quiz questions.

Document content:
%s

Return a JSON array with this exact structure (no markdown, pure JSON):
[
  {
    "question": "Question text here",
    "options": ["A) Option 1", "B) Option 2", "C) Option 3", "D) Option 4"],
    "answer": "A) Option 1",
    "explanation": "Brief explanation why this is correct"
  }
]`, numQuestions, context)

	client := getOpenAIClient()
	resp, err := client.CreateChatCompletion(ctx, openai.ChatCompletionRequest{
		Model: ChatModel(),
		Messages: []openai.ChatCompletionMessage{
			{Role: openai.ChatMessageRoleUser, Content: prompt},
		},
		Temperature: 0.7,
		MaxTokens:   3000,
	})
	if err != nil {
		return nil, fmt.Errorf("generate quiz: %w", err)
	}

	content := resp.Choices[0].Message.Content
	// Strip markdown code blocks if present
	content = strings.TrimPrefix(content, "```json")
	content = strings.TrimPrefix(content, "```")
	content = strings.TrimSuffix(content, "```")
	content = strings.TrimSpace(content)

	var questions []models.QuizQuestion
	if err := json.Unmarshal([]byte(content), &questions); err != nil {
		return nil, fmt.Errorf("parse quiz response: %w", err)
	}

	return &models.QuizResponse{
		DocumentID: documentID,
		Questions:  questions,
	}, nil
}

// GenerateSummary creates a summary of the document
func (s *ChatService) GenerateSummary(ctx context.Context, documentID string) (string, error) {
	rows, err := database.Pool.Query(ctx, `
		SELECT content FROM chunks WHERE document_id = $1
		ORDER BY chunk_index
	`, documentID)
	if err != nil {
		return "", err
	}
	defer rows.Close()

	var parts []string
	for rows.Next() {
		var content string
		if err := rows.Scan(&content); err != nil {
			continue
		}
		parts = append(parts, content)
	}

	if len(parts) == 0 {
		return "", fmt.Errorf("no content found")
	}

	context := strings.Join(parts, "\n\n")
	if len(context) > 10000 {
		context = context[:10000]
	}

	prompt := fmt.Sprintf(`Provide a comprehensive summary of this document. Include:
1. Main topic and purpose
2. Key points and findings
3. Important conclusions or recommendations
4. Target audience

Document content:
%s`, context)

	client := getOpenAIClient()
	resp, err := client.CreateChatCompletion(ctx, openai.ChatCompletionRequest{
		Model: ChatModel(),
		Messages: []openai.ChatCompletionMessage{
			{Role: openai.ChatMessageRoleUser, Content: prompt},
		},
		Temperature: 0.3,
		MaxTokens:   1500,
	})
	if err != nil {
		return "", fmt.Errorf("generate summary: %w", err)
	}

	return resp.Choices[0].Message.Content, nil
}

func jsonEscape(s string) string {
	b, _ := json.Marshal(s)
	// Remove surrounding quotes
	return string(b[1 : len(b)-1])
}

// tokenize lowercases and splits into meaningful words (length > 3).
func tokenize(s string) []string {
	s = strings.ToLower(s)
	var buf strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			buf.WriteRune(r)
		} else {
			buf.WriteRune(' ')
		}
	}
	words := strings.Fields(buf.String())
	result := words[:0]
	for _, w := range words {
		if len(w) > 3 {
			result = append(result, w)
		}
	}
	return result
}

// wordOverlap returns fraction of words in `a` that appear in `b`.
func wordOverlap(a, b string) float64 {
	wa := tokenize(a)
	wb := tokenize(b)
	if len(wa) == 0 || len(wb) == 0 {
		return 0
	}
	setB := make(map[string]bool, len(wb))
	for _, w := range wb {
		setB[w] = true
	}
	count := 0
	for _, w := range wa {
		if setB[w] {
			count++
		}
	}
	return float64(count) / float64(len(wa))
}

// injectCitations scans the LLM response line-by-line and appends [N] to each
// line that best matches one of the source chunks (overlap > 10%).
// This is used when the LLM doesn't produce citations on its own.
func injectCitations(response string, sources []models.Source) string {
	if len(sources) == 0 {
		return response
	}

	// Check if the model already placed citations — if so, leave as-is.
	for i := range sources {
		marker := fmt.Sprintf("[%d]", i+1)
		if strings.Contains(response, marker) {
			return response
		}
	}

	lines := strings.Split(response, "\n")
	usedSources := make(map[int]bool)

	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		// Only annotate substantive lines (not headers, empty, or short lines)
		if len(trimmed) < 20 {
			continue
		}
		// Skip markdown headings
		if strings.HasPrefix(trimmed, "#") {
			continue
		}

		bestIdx := -1
		bestScore := 0.10 // minimum overlap threshold

		for si, src := range sources {
			score := wordOverlap(trimmed, src.Content)
			if score > bestScore {
				bestScore = score
				bestIdx = si
			}
		}

		if bestIdx >= 0 {
			usedSources[bestIdx] = true
			// Append citation at the end of the line (before any trailing spaces)
			lines[i] = strings.TrimRight(line, " \t") + fmt.Sprintf(" [%d]", bestIdx+1)
		}
	}

	_ = usedSources
	return strings.Join(lines, "\n")
}
