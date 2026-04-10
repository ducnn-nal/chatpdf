# ChatPDF Setup Guide

## Prerequisites
- Docker & Docker Compose
- Go 1.22+  (for local backend dev)
- Node.js 22+ (for local frontend dev)
- OpenAI API key

---

## Option 1: Docker (Recommended)

```bash
# 1. Set your API key
export OPENAI_API_KEY=sk-your-key-here

# 2. Start everything
make docker-up
# or: docker compose up --build

# 3. Open http://localhost:3000
```

---

## Option 2: Local Development

### Backend (Go)
```bash
cd backend
cp .env.example .env
# Edit .env and set OPENAI_API_KEY

# Start PostgreSQL with Docker (only the DB)
docker compose up postgres -d

# Run Go backend
go mod download
go run ./cmd/server
# Runs on http://localhost:8080
```

### Frontend (Next.js)
```bash
cd frontend
npm install
# .env.local already has NEXT_PUBLIC_API_URL=http://localhost:8080
npm run dev
# Runs on http://localhost:3000
```

---

## Architecture

```
Upload PDF/DOCX/TXT
        ↓
  Extract text (Go)
   PDF: ledongthuc/pdf
   DOCX: parse XML from ZIP
   TXT: plain read
        ↓
  Chunk text (1000 chars, 200 overlap)
        ↓
  Create embeddings (OpenAI text-embedding-3-small)
        ↓
  Store in pgvector (PostgreSQL)
        ↓
User chat query
        ↓
  Embed query → cosine similarity search
        ↓
  Retrieve top-5 relevant chunks
        ↓
  LLM (gpt-4o-mini) generates answer
        ↓
  Stream response via SSE
```

## API Endpoints

| Method | Path | Description |
|--------|------|-------------|
| POST | /api/documents | Upload document |
| GET | /api/documents | List all documents |
| GET | /api/documents/:id | Get document info |
| DELETE | /api/documents/:id | Delete document |
| POST | /api/documents/:id/chat | Stream chat (SSE) |
| POST | /api/documents/:id/quiz | Generate quiz |
| POST | /api/documents/:id/summary | Generate summary |
| GET | /api/documents/:id/sessions | List chat sessions |
| GET | /api/sessions/:sessionId/messages | Get messages |
