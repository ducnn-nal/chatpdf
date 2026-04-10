package services

import (
	"chatpdf/backend/internal/database"
	"chatpdf/backend/internal/models"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/pgvector/pgvector-go"
)

type DocumentService struct{}

func NewDocumentService() *DocumentService {
	return &DocumentService{}
}

func (s *DocumentService) Create(ctx context.Context, userID, originalName, storedName, fileType string, fileSize int64, folderID string) (*models.Document, error) {
	if userID == "" {
		return nil, fmt.Errorf("userID is required (guest UUID missing from request)")
	}
	doc := &models.Document{
		ID:           uuid.New().String(),
		UserID:       userID,
		FolderID:     folderID,
		Name:         storedName,
		OriginalName: originalName,
		FileType:     fileType,
		FileSize:     fileSize,
		Status:       models.StatusProcessing,
		CreatedAt:    time.Now(),
		UpdatedAt:    time.Now(),
	}

	var folderIDVal interface{}
	if folderID != "" {
		folderIDVal = folderID
	}

	_, err := database.Pool.Exec(ctx, `
		INSERT INTO documents (id, user_id, folder_id, name, original_name, file_type, file_size, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
	`, doc.ID, doc.UserID, folderIDVal, doc.Name, doc.OriginalName, doc.FileType, doc.FileSize, doc.Status, doc.CreatedAt, doc.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("insert document: %w", err)
	}

	return doc, nil
}

func (s *DocumentService) GetByID(ctx context.Context, id string) (*models.Document, error) {
	doc := &models.Document{}
	err := database.Pool.QueryRow(ctx, `
		SELECT id, COALESCE(user_id::text, ''), COALESCE(folder_id::text, ''),
		       name, original_name, file_type, file_size, status, page_count, word_count,
		       COALESCE(error_message, ''), created_at, updated_at
		FROM documents WHERE id = $1
	`, id).Scan(
		&doc.ID, &doc.UserID, &doc.FolderID,
		&doc.Name, &doc.OriginalName, &doc.FileType, &doc.FileSize,
		&doc.Status, &doc.PageCount, &doc.WordCount, &doc.ErrorMessage,
		&doc.CreatedAt, &doc.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("get document: %w", err)
	}
	return doc, nil
}

func (s *DocumentService) List(ctx context.Context, userID string) ([]*models.Document, error) {
	if userID == "" {
		return []*models.Document{}, nil
	}
	rows, err := database.Pool.Query(ctx, `
		SELECT id, COALESCE(user_id::text, ''), COALESCE(folder_id::text, ''),
		       name, original_name, file_type, file_size, status, page_count, word_count,
		       COALESCE(error_message, ''), created_at, updated_at
		FROM documents WHERE user_id = $1 ORDER BY created_at DESC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var docs []*models.Document
	for rows.Next() {
		doc := &models.Document{}
		err := rows.Scan(
			&doc.ID, &doc.UserID, &doc.FolderID,
			&doc.Name, &doc.OriginalName, &doc.FileType, &doc.FileSize,
			&doc.Status, &doc.PageCount, &doc.WordCount, &doc.ErrorMessage,
			&doc.CreatedAt, &doc.UpdatedAt,
		)
		if err != nil {
			return nil, err
		}
		docs = append(docs, doc)
	}
	return docs, nil
}

// CountByUser returns how many documents a userID (or guest ID) owns.
func (s *DocumentService) CountByUser(ctx context.Context, userID string) (int, error) {
	var count int
	err := database.Pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM documents WHERE user_id = $1`, userID,
	).Scan(&count)
	return count, err
}

func (s *DocumentService) Delete(ctx context.Context, id string) error {
	doc, err := s.GetByID(ctx, id)
	if err != nil {
		return err
	}

	// Delete the document folder and all its contents
	uploadDir := os.Getenv("UPLOAD_DIR")
	if uploadDir == "" {
		uploadDir = "./uploads"
	}
	docDir := filepath.Dir(filepath.Join(uploadDir, doc.Name))
	os.RemoveAll(docDir) // ignore error if folder doesn't exist

	_, err = database.Pool.Exec(ctx, "DELETE FROM documents WHERE id = $1", id)
	return err
}

// ProcessDocument runs the full RAG pipeline asynchronously.
// It tries Docling first; if unavailable it falls back to the classic pdftotext path.
func (s *DocumentService) ProcessDocument(docID, filePath string) {
	ctx := context.Background()
	log.Printf("Processing document %s: %s", docID, filePath)

	updateStatus := func(status models.DocumentStatus, errMsg string) {
		database.Pool.Exec(ctx, `
			UPDATE documents SET status = $1, error_message = $2, updated_at = NOW()
			WHERE id = $3
		`, status, errMsg, docID)
	}

	// Step 1 — convert to PDF (all non-image formats → PDF first)
	ext := strings.ToLower(filepath.Ext(filePath))
	pdfPath := filePath
	if ext != ".pdf" && !isImageExt(strings.TrimPrefix(ext, ".")) {
		converted, err := ConvertToPDF(filePath)
		if err != nil {
			log.Printf("PDF conversion failed for %s: %v", docID, err)
			updateStatus(models.StatusError, fmt.Sprintf("PDF conversion failed: %v", err))
			return
		}
		pdfPath = converted
		log.Printf("Converted to PDF: %s", pdfPath)
	}

	// Step 2 — try Docling (structured blocks path)
	if IsDoclingAvailable() {
		log.Printf("Docling available — using structured pipeline for %s", docID)
		pageCount, wordCount, chunkCount, err := processWithDocling(ctx, docID, pdfPath)
		if err != nil {
			log.Printf("Docling pipeline failed for %s: %v — falling back", docID, err)
		} else {
			database.Pool.Exec(ctx, `
				UPDATE documents SET status = $1, page_count = $2, word_count = $3, updated_at = NOW()
				WHERE id = $4
			`, models.StatusReady, pageCount, wordCount, docID)
			log.Printf("Document %s processed via Docling: %d chunks, %d pages, %d words",
				docID, chunkCount, pageCount, wordCount)
			return
		}
	}

	// Step 3 — classic pdftotext / LibreOffice fallback
	log.Printf("Using classic text extraction for %s", docID)
	extracted, err := ExtractText(pdfPath)
	if err != nil {
		log.Printf("Extract error for %s: %v", docID, err)
		updateStatus(models.StatusError, fmt.Sprintf("Text extraction failed: %v", err))
		return
	}
	if strings.TrimSpace(extracted.Text) == "" && !isImageExt(strings.TrimPrefix(ext, ".")) {
		updateStatus(models.StatusError, "No text could be extracted from the document")
		return
	}

	chunkCount, err := indexChunks(ctx, docID, extracted)
	if err != nil {
		log.Printf("Index error for %s: %v", docID, err)
		updateStatus(models.StatusError, err.Error())
		return
	}

	database.Pool.Exec(ctx, `
		UPDATE documents SET status = $1, page_count = $2, word_count = $3, updated_at = NOW()
		WHERE id = $4
	`, models.StatusReady, extracted.PageCount, extracted.WordCount, docID)

	log.Printf("Document %s processed (classic): %d chunks, %d pages, %d words",
		docID, chunkCount, extracted.PageCount, extracted.WordCount)
}

// processWithDocling runs the Docling pipeline: call service → store blocks → embed chunks.
// Returns (pageCount, wordCount, chunkCount, error).
func processWithDocling(ctx context.Context, docID, pdfPath string) (int, int, int, error) {
	result, err := CallDoclingService(pdfPath)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("docling: %w", err)
	}
	if len(result.Blocks) == 0 {
		return 0, 0, 0, fmt.Errorf("docling returned no blocks")
	}

	// Build a map of docling block ID → DoclingBlock for bbox lookup
	blockByID := make(map[string]DoclingBlock, len(result.Blocks))
	for _, b := range result.Blocks {
		blockByID[b.ID] = b
	}

	// Store blocks in DB and collect block DB-IDs keyed by Docling block ID
	blockDBIDs, err := storeDoclingBlocks(ctx, docID, result.Blocks)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("store blocks: %w", err)
	}

	// Chunk the blocks
	rawChunks := ChunkBlocks(result.Blocks, 1000, 200)
	if len(rawChunks) == 0 {
		return 0, 0, 0, fmt.Errorf("no chunks produced from blocks")
	}

	// Embed all chunk texts in one batch
	texts := make([]string, len(rawChunks))
	for i, c := range rawChunks {
		texts[i] = c.Content
	}
	embeddings, err := CreateEmbeddingsBatch(ctx, texts)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("embedding: %w", err)
	}

	// Insert chunks
	for i, chunk := range rawChunks {
		safeContent := sanitizeUTF8(chunk.Content)

		dbBlockID := blockDBIDs[chunk.BlockID]
		var blockIDVal interface{}
		if dbBlockID != "" {
			blockIDVal = dbBlockID
		}

		// Compute union bbox across all blocks in this chunk (same page only)
		var bboxVal interface{}
		if union := unionBBox(chunk.BlockIDs, blockByID); union != nil {
			if b, err2 := json.Marshal(union); err2 == nil {
				bboxVal = string(b)
			}
		}

		_, err := database.Pool.Exec(ctx, `
			INSERT INTO chunks (id, document_id, content, embedding, chunk_index, page_number, block_id, bbox, token_count)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		`, uuid.New().String(), docID, safeContent, pgvector.NewVector(embeddings[i]),
			chunk.ChunkIndex, chunk.PageNumber, blockIDVal, bboxVal,
			len(strings.Fields(safeContent)))
		if err != nil {
			return 0, 0, 0, fmt.Errorf("insert chunk: %w", err)
		}
	}

	return result.PageCount, result.WordCount, len(rawChunks), nil
}

// unionBBox computes the bounding box that covers all listed blocks on the same page.
// Blocks on different pages are ignored (a chunk should not straddle pages for bbox purposes).
func unionBBox(blockIDs []string, blockByID map[string]DoclingBlock) *DoclingBBox {
	var u *DoclingBBox
	var refPage int
	for _, id := range blockIDs {
		b, ok := blockByID[id]
		if !ok || b.BBox == nil {
			continue
		}
		if u == nil {
			u = &DoclingBBox{L: b.BBox.L, T: b.BBox.T, R: b.BBox.R, B: b.BBox.B}
			refPage = b.Page
			continue
		}
		// Only expand within the same page
		if b.Page != refPage {
			continue
		}
		if b.BBox.L < u.L {
			u.L = b.BBox.L
		}
		if b.BBox.T < u.T {
			u.T = b.BBox.T
		}
		if b.BBox.R > u.R {
			u.R = b.BBox.R
		}
		if b.BBox.B > u.B {
			u.B = b.BBox.B
		}
	}
	return u
}

// storeDoclingBlocks inserts all blocks into document_blocks and returns a map
// of doclingBlockID → database UUID.
func storeDoclingBlocks(ctx context.Context, docID string, blocks []DoclingBlock) (map[string]string, error) {
	ids := make(map[string]string, len(blocks))
	for _, b := range blocks {
		dbID := uuid.New().String()
		var bboxVal interface{}
		if b.BBox != nil {
			bboxJSON, _ := json.Marshal(b.BBox)
			bboxVal = string(bboxJSON)
		}
		_, err := database.Pool.Exec(ctx, `
			INSERT INTO document_blocks (id, document_id, block_index, block_type, content, page_number, bbox)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
		`, dbID, docID, b.Index, b.Type, sanitizeUTF8(b.Content), b.Page, bboxVal)
		if err != nil {
			return nil, fmt.Errorf("insert block %s: %w", b.ID, err)
		}
		ids[b.ID] = dbID
	}
	return ids, nil
}

func isImageExt(ext string) bool {
	return ext == "jpg" || ext == "jpeg" || ext == "png"
}

// indexChunks chunks, embeds and stores the extracted content. Returns chunk count.
// Returns (0, nil) when there is no text to index (e.g. image-only document).
func indexChunks(ctx context.Context, docID string, extracted *ExtractedContent) (int, error) {
	if strings.TrimSpace(extracted.Text) == "" {
		return 0, nil
	}

	var chunks []TextChunk
	if len(extracted.Pages) > 0 {
		chunks = ChunkPages(extracted.Pages, 1000, 200)
	} else {
		chunks = ChunkText(extracted.Text, 1000, 200)
	}
	if len(chunks) == 0 {
		return 0, fmt.Errorf("document produced no chunks")
	}

	texts := make([]string, len(chunks))
	for i, c := range chunks {
		texts[i] = c.Content
	}
	embeddings, err := CreateEmbeddingsBatch(ctx, texts)
	if err != nil {
		return 0, fmt.Errorf("embedding creation failed: %w", err)
	}

	for i, chunk := range chunks {
		safeContent := sanitizeUTF8(chunk.Content)
		_, err := database.Pool.Exec(ctx, `
			INSERT INTO chunks (id, document_id, content, embedding, chunk_index, page_number, page_start, token_count)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		`, uuid.New().String(), docID, safeContent, pgvector.NewVector(embeddings[i]),
			chunk.ChunkIndex, chunk.PageNumber, chunk.PageStart, len(strings.Fields(safeContent)))
		if err != nil {
			return 0, fmt.Errorf("failed to store document chunks")
		}
	}
	return len(chunks), nil
}

// SearchSimilarChunksMulti finds the most relevant chunks across multiple documents.
func (s *DocumentService) SearchSimilarChunksMulti(ctx context.Context, documentIDs []string, query string, limit int) ([]models.Source, error) {
	if len(documentIDs) == 0 {
		return nil, nil
	}
	queryEmbedding, err := CreateEmbedding(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("create query embedding: %w", err)
	}

	vec := pgvector.NewVector(queryEmbedding)

	rows, err := database.Pool.Query(ctx, `
		SELECT c.id, c.content, COALESCE(c.page_number, 0), COALESCE(c.page_start, 0),
		       1 - (c.embedding <=> $1) AS score,
		       c.document_id, COALESCE(d.original_name, ''),
		       COALESCE(c.block_id::text, ''), COALESCE(b.block_type, ''),
		       COALESCE(c.bbox::text, '')
		FROM chunks c
		JOIN documents d ON d.id = c.document_id
		LEFT JOIN document_blocks b ON b.id = c.block_id
		WHERE c.document_id = ANY($2::uuid[])
		ORDER BY c.embedding <=> $1
		LIMIT $3
	`, vec, documentIDs, limit)
	if err != nil {
		return nil, fmt.Errorf("search chunks multi: %w", err)
	}
	defer rows.Close()

	var sources []models.Source
	for rows.Next() {
		var src models.Source
		var bboxRaw string
		if err := rows.Scan(&src.ChunkID, &src.Content, &src.PageNumber, &src.PageStart,
			&src.Score, &src.DocumentID, &src.DocumentName, &src.BlockID, &src.BlockType,
			&bboxRaw); err != nil {
			return nil, err
		}
		if bboxRaw != "" {
			var bb models.BlockBbox
			if json.Unmarshal([]byte(bboxRaw), &bb) == nil {
				src.Bbox = &bb
			}
		}
		if src.Score > 0.3 {
			sources = append(sources, src)
		}
	}
	return sources, nil
}

// SearchSimilarChunks finds the most relevant chunks for a query.
func (s *DocumentService) SearchSimilarChunks(ctx context.Context, documentID, query string, limit int) ([]models.Source, error) {
	queryEmbedding, err := CreateEmbedding(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("create query embedding: %w", err)
	}

	vec := pgvector.NewVector(queryEmbedding)

	rows, err := database.Pool.Query(ctx, `
		SELECT c.id, c.content, COALESCE(c.page_number, 0), COALESCE(c.page_start, 0),
		       1 - (c.embedding <=> $1) AS score,
		       COALESCE(c.block_id::text, ''), COALESCE(b.block_type, ''),
		       COALESCE(c.bbox::text, '')
		FROM chunks c
		LEFT JOIN document_blocks b ON b.id = c.block_id
		WHERE c.document_id = $2
		ORDER BY c.embedding <=> $1
		LIMIT $3
	`, vec, documentID, limit)
	if err != nil {
		return nil, fmt.Errorf("search chunks: %w", err)
	}
	defer rows.Close()

	var sources []models.Source
	for rows.Next() {
		var src models.Source
		var bboxRaw string
		if err := rows.Scan(&src.ChunkID, &src.Content, &src.PageNumber, &src.PageStart,
			&src.Score, &src.BlockID, &src.BlockType, &bboxRaw); err != nil {
			return nil, err
		}
		if bboxRaw != "" {
			var bb models.BlockBbox
			if json.Unmarshal([]byte(bboxRaw), &bb) == nil {
				src.Bbox = &bb
			}
		}
		if src.Score > 0.3 {
			sources = append(sources, src)
		}
	}
	return sources, nil
}

// GetDocumentBlocks returns all blocks for a document ordered by block_index.
func (s *DocumentService) GetDocumentBlocks(ctx context.Context, documentID string) ([]models.DocumentBlock, error) {
	rows, err := database.Pool.Query(ctx, `
		SELECT id, document_id, block_index, block_type, content, page_number, COALESCE(bbox::text, '')
		FROM document_blocks
		WHERE document_id = $1
		ORDER BY block_index
	`, documentID)
	if err != nil {
		return nil, fmt.Errorf("get blocks: %w", err)
	}
	defer rows.Close()

	var blocks []models.DocumentBlock
	for rows.Next() {
		var blk models.DocumentBlock
		var bboxStr string
		if err := rows.Scan(&blk.ID, &blk.DocumentID, &blk.BlockIndex,
			&blk.BlockType, &blk.Content, &blk.PageNumber, &bboxStr); err != nil {
			return nil, err
		}
		if bboxStr != "" {
			var bb models.BlockBbox
			if err := json.Unmarshal([]byte(bboxStr), &bb); err == nil {
				blk.Bbox = &bb
			}
		}
		blocks = append(blocks, blk)
	}
	return blocks, nil
}
