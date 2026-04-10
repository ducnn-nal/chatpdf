package services

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"time"

	openai "github.com/sashabaranov/go-openai"
)

// provider returns the active AI provider: "ollama", "gemini", or "openai".
// Priority: OLLAMA_BASE_URL > GEMINI_API_KEY > OPENAI_API_KEY (default)
func provider() string {
	if os.Getenv("OLLAMA_BASE_URL") != "" {
		return "ollama"
	}
	if os.Getenv("GEMINI_API_KEY") != "" {
		return "gemini"
	}
	return "openai"
}

var openaiClient *openai.Client

func getOpenAIClient() *openai.Client {
	if openaiClient != nil {
		return openaiClient
	}

	switch provider() {
	case "ollama":
		cfg := openai.DefaultConfig("ollama")
		cfg.BaseURL = os.Getenv("OLLAMA_BASE_URL") // e.g. http://ollama:11434/v1
		openaiClient = openai.NewClientWithConfig(cfg)
	case "gemini":
		// Gemini exposes an OpenAI-compatible endpoint for chat — no extra SDK needed.
		cfg := openai.DefaultConfig(os.Getenv("GEMINI_API_KEY"))
		cfg.BaseURL = "https://generativelanguage.googleapis.com/v1beta/openai"
		openaiClient = openai.NewClientWithConfig(cfg)
	default:
		openaiClient = openai.NewClient(os.Getenv("OPENAI_API_KEY"))
	}

	return openaiClient
}

// EmbeddingModel returns the configured embedding model name
func EmbeddingModel() string {
	if m := os.Getenv("EMBEDDING_MODEL"); m != "" {
		return m
	}
	switch provider() {
	case "ollama":
		return "nomic-embed-text" // 768 dims
	case "gemini":
		return "gemini-embedding-001" // 3072 dims
	default:
		return string(openai.SmallEmbedding3) // text-embedding-3-small, 1536 dims
	}
}

// EmbeddingDims returns the vector dimension for the configured model
func EmbeddingDims() int {
	if d := os.Getenv("EMBEDDING_DIMS"); d != "" {
		if n, err := strconv.Atoi(d); err == nil {
			return n
		}
	}
	switch provider() {
	case "ollama":
		return 768 // nomic-embed-text
	case "gemini":
		return 3072 // gemini-embedding-001
	default:
		return 1536 // text-embedding-3-small
	}
}

// ChatModel returns the configured chat model name (standard/free tier).
func ChatModel() string {
	if m := os.Getenv("CHAT_MODEL"); m != "" {
		return m
	}
	switch provider() {
	case "ollama":
		return "llama3.2"
	case "gemini":
		return "gemini-2.0-flash"
	default:
		return openai.GPT4oMini
	}
}

// PremiumChatModel returns the high-quality model for Plus users.
func PremiumChatModel() string {
	if m := os.Getenv("PREMIUM_CHAT_MODEL"); m != "" {
		return m
	}
	switch provider() {
	case "ollama":
		return "llama3.2"
	case "gemini":
		return "gemini-2.5-pro"
	default:
		return openai.GPT4o
	}
}

// maxEmbeddingChars is a safe char limit before sending to any embedding model.
// nomic-embed-text: 8192 tokens ≈ ~6000 chars; text-embedding-3-small: 8191 tokens.
const maxEmbeddingChars = 5000

func truncate(s string) string {
	if len(s) <= maxEmbeddingChars {
		return s
	}
	return s[:maxEmbeddingChars]
}

// CreateEmbedding creates a single embedding vector for the given text
func CreateEmbedding(ctx context.Context, text string) ([]float32, error) {
	if provider() == "gemini" {
		embs, err := createGeminiEmbeddingsBatch(ctx, []string{text})
		if err != nil {
			return nil, err
		}
		return embs[0], nil
	}

	client := getOpenAIClient()
	resp, err := client.CreateEmbeddings(ctx, openai.EmbeddingRequest{
		Input: []string{truncate(text)},
		Model: openai.EmbeddingModel(EmbeddingModel()),
	})
	if err != nil {
		return nil, fmt.Errorf("create embedding: %w", err)
	}
	if len(resp.Data) == 0 {
		return nil, fmt.Errorf("no embedding returned")
	}
	return resp.Data[0].Embedding, nil
}

// CreateEmbeddingsBatch creates embeddings for multiple texts.
// Ollama doesn't support multi-input batches, so we send one at a time.
// Gemini uses its native batchEmbedContents API.
func CreateEmbeddingsBatch(ctx context.Context, texts []string) ([][]float32, error) {
	switch provider() {
	case "gemini":
		return createGeminiEmbeddingsBatch(ctx, texts)
	case "ollama":
		return createEmbeddingsOneByOne(ctx, texts)
	default:
		return createEmbeddingsBatchOpenAI(ctx, texts)
	}
}

// --- Gemini native embedding API ---

type geminiEmbedContentRequest struct {
	Content geminiEmbedContent `json:"content"`
}

type geminiEmbedContent struct {
	Parts []geminiPart `json:"parts"`
}

type geminiPart struct {
	Text string `json:"text"`
}

type geminiEmbedContentResponse struct {
	Embedding geminiEmbedding `json:"embedding"`
}

type geminiEmbedding struct {
	Values []float32 `json:"values"`
}

func createGeminiEmbeddingsBatch(ctx context.Context, texts []string) ([][]float32, error) {
	out := make([][]float32, len(texts))
	for i, text := range texts {
		emb, err := createGeminiEmbedding(ctx, text)
		if err != nil {
			return nil, fmt.Errorf("gemini embedding chunk %d: %w", i, err)
		}
		out[i] = emb
	}
	return out, nil
}

func createGeminiEmbedding(ctx context.Context, text string) ([]float32, error) {
	apiKey := os.Getenv("GEMINI_API_KEY")
	model := EmbeddingModel()

	body, err := json.Marshal(geminiEmbedContentRequest{
		Content: geminiEmbedContent{Parts: []geminiPart{{Text: truncate(text)}}},
	})
	if err != nil {
		return nil, fmt.Errorf("gemini embed marshal: %w", err)
	}

	url := fmt.Sprintf(
		"https://generativelanguage.googleapis.com/v1beta/models/%s:embedContent?key=%s",
		model, apiKey,
	)

	// Retry up to 4 times on 429/503 with exponential backoff.
	backoff := 2 * time.Second
	for attempt := 0; attempt <= 4; attempt++ {
		reqCopy, _ := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
		reqCopy.Header.Set("Content-Type", "application/json")

		resp, err := http.DefaultClient.Do(reqCopy)
		if err != nil {
			return nil, fmt.Errorf("gemini embed http: %w", err)
		}

		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()

		if resp.StatusCode == http.StatusOK {
			var result geminiEmbedContentResponse
			if err := json.Unmarshal(b, &result); err != nil {
				return nil, fmt.Errorf("gemini embed decode: %w", err)
			}
			return result.Embedding.Values, nil
		}

		if (resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable) && attempt < 4 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff):
			}
			backoff *= 2
			continue
		}

		return nil, fmt.Errorf("gemini embed status %d: %s", resp.StatusCode, string(b))
	}
	return nil, fmt.Errorf("gemini embed: max retries exceeded")
}

// --- OpenAI / Ollama helpers ---

func createEmbeddingsOneByOne(ctx context.Context, texts []string) ([][]float32, error) {
	allEmbeddings := make([][]float32, len(texts))
	for i, text := range texts {
		emb, err := CreateEmbedding(ctx, text)
		if err != nil {
			return nil, fmt.Errorf("embedding chunk %d: %w", i, err)
		}
		allEmbeddings[i] = emb
	}
	return allEmbeddings, nil
}

func createEmbeddingsBatchOpenAI(ctx context.Context, texts []string) ([][]float32, error) {
	client := getOpenAIClient()
	const batchSize = 100
	var allEmbeddings [][]float32

	for i := 0; i < len(texts); i += batchSize {
		end := i + batchSize
		if end > len(texts) {
			end = len(texts)
		}

		resp, err := client.CreateEmbeddings(ctx, openai.EmbeddingRequest{
			Input: texts[i:end],
			Model: openai.EmbeddingModel(EmbeddingModel()),
		})
		if err != nil {
			return nil, fmt.Errorf("create embeddings batch %d: %w", i/batchSize, err)
		}
		for _, d := range resp.Data {
			allEmbeddings = append(allEmbeddings, d.Embedding)
		}
	}

	return allEmbeddings, nil
}
