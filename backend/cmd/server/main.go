package main

import (
	"chatpdf/backend/internal/api"
	"chatpdf/backend/internal/database"
	"chatpdf/backend/internal/services"
	"log"
	"os"

	"github.com/joho/godotenv"
)

func main() {
	// Load .env if present
	godotenv.Load()

	// Connect to database
	if err := database.Connect(); err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	defer database.Pool.Close()

	// Run migrations (pass embedding dims so vector column is sized correctly)
	if err := database.Migrate(services.EmbeddingDims()); err != nil {
		log.Fatalf("Failed to run migrations: %v", err)
	}
	log.Println("Database migrations completed")

	// Ensure uploads directory exists
	uploadDir := os.Getenv("UPLOAD_DIR")
	if uploadDir == "" {
		uploadDir = "./uploads"
	}
	os.MkdirAll(uploadDir, 0755)

	// Start server
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	router := api.SetupRouter()
	log.Printf("Server starting on port %s", port)

	if err := router.Run(":" + port); err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}
