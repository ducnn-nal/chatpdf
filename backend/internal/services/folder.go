package services

import (
	"chatpdf/backend/internal/database"
	"chatpdf/backend/internal/models"
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
)

type FolderService struct{}

func NewFolderService() *FolderService {
	return &FolderService{}
}

func (s *FolderService) Create(ctx context.Context, userID, name string) (*models.Folder, error) {
	if userID == "" {
		return nil, fmt.Errorf("userID is required")
	}
	folder := &models.Folder{
		ID:        uuid.New().String(),
		UserID:    userID,
		Name:      name,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
	_, err := database.Pool.Exec(ctx, `
		INSERT INTO folders (id, user_id, name, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5)
	`, folder.ID, folder.UserID, folder.Name, folder.CreatedAt, folder.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("insert folder: %w", err)
	}
	return folder, nil
}

func (s *FolderService) List(ctx context.Context, userID string) ([]*models.Folder, error) {
	if userID == "" {
		return []*models.Folder{}, nil
	}
	rows, err := database.Pool.Query(ctx, `
		SELECT f.id, f.user_id, f.name, f.created_at, f.updated_at,
		       COUNT(d.id) AS doc_count
		FROM folders f
		LEFT JOIN documents d ON d.folder_id = f.id
		WHERE f.user_id = $1
		GROUP BY f.id
		ORDER BY f.created_at DESC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var folders []*models.Folder
	for rows.Next() {
		f := &models.Folder{}
		if err := rows.Scan(&f.ID, &f.UserID, &f.Name, &f.CreatedAt, &f.UpdatedAt, &f.DocCount); err != nil {
			return nil, err
		}
		folders = append(folders, f)
	}
	return folders, nil
}

func (s *FolderService) GetByID(ctx context.Context, id string) (*models.Folder, error) {
	f := &models.Folder{}
	err := database.Pool.QueryRow(ctx, `
		SELECT id, user_id, name, created_at, updated_at
		FROM folders WHERE id = $1
	`, id).Scan(&f.ID, &f.UserID, &f.Name, &f.CreatedAt, &f.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("get folder: %w", err)
	}
	return f, nil
}

func (s *FolderService) Delete(ctx context.Context, id string) error {
	_, err := database.Pool.Exec(ctx, "DELETE FROM folders WHERE id = $1", id)
	return err
}

// ListDocuments returns all documents belonging to the given folder.
func (s *FolderService) ListDocuments(ctx context.Context, folderID string) ([]*models.Document, error) {
	rows, err := database.Pool.Query(ctx, `
		SELECT id, COALESCE(user_id::text, ''), COALESCE(folder_id::text, ''),
		       name, original_name, file_type, file_size, status,
		       page_count, word_count, COALESCE(error_message, ''), created_at, updated_at
		FROM documents WHERE folder_id = $1 ORDER BY created_at DESC
	`, folderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var docs []*models.Document
	for rows.Next() {
		doc := &models.Document{}
		if err := rows.Scan(
			&doc.ID, &doc.UserID, &doc.FolderID,
			&doc.Name, &doc.OriginalName, &doc.FileType, &doc.FileSize, &doc.Status,
			&doc.PageCount, &doc.WordCount, &doc.ErrorMessage, &doc.CreatedAt, &doc.UpdatedAt,
		); err != nil {
			return nil, err
		}
		docs = append(docs, doc)
	}
	return docs, nil
}

// ReadyDocumentIDs returns IDs of documents in the folder that are ready for chat.
func (s *FolderService) ReadyDocumentIDs(ctx context.Context, folderID string) ([]string, error) {
	rows, err := database.Pool.Query(ctx, `
		SELECT id FROM documents WHERE folder_id = $1 AND status = 'ready'
	`, folderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}
