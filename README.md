# ChatPDF

Chat with your documents using AI. Upload PDF, DOCX, PPTX, TXT and more — ask questions, get summaries, generate quizzes, with precise citation highlighting backed by semantic search.

![ChatPDF Layout](layout.png)

## Features

- **Multi-format support** — PDF, DOCX, PPTX, ODT, RTF, HTML, Markdown, TXT, JPG, PNG
- **Semantic RAG** — Docling-powered block extraction (headings, paragraphs, tables, images) with vector search via pgvector
- **Precise citations** — Bounding-box highlights on exact PDF regions, including union bbox across multi-block chunks
- **Streaming chat** — Server-Sent Events for real-time responses
- **Folder chat** — Chat across multiple documents in a folder at once
- **Quiz & summary generation**
- **Multi-LLM** — OpenAI, Gemini, or local Ollama (no API key needed)
- **Auth** — Email/password + Google OAuth, Free/Plus plans

## Tech Stack

| Layer | Technology |
|---|---|
| Frontend | Next.js 15, TypeScript, Tailwind CSS, PDF.js |
| Backend | Go 1.22, Gin, pgvector |
| Document parsing | [Docling](https://github.com/DS4SD/docling) (IBM Research) via FastAPI sidecar |
| Database | PostgreSQL 16 + pgvector |
| Embeddings | OpenAI `text-embedding-3-small` / Gemini / Ollama `nomic-embed-text` |
| LLM | OpenAI GPT-4o-mini / Gemini Flash / Ollama Llama3 |

## Architecture

```
Upload document
      ↓
Docling service (ML layout detection)
  → typed blocks: heading / paragraph / list / table-row / image
  → bounding boxes per block
      ↓
Block-aware chunker (Go)
  → merge adjacent text blocks up to 1000 chars with 200-char overlap
  → standalone blocks (table, image, formula) get their own chunk
  → union bbox computed across all blocks in each chunk
      ↓
Embed chunks → pgvector (PostgreSQL)
      ↓
User query → cosine similarity search → top-8 chunks
      ↓
LLM generates answer with source citations
      ↓
Frontend highlights exact PDF region via bounding box
```

## Quick Start

### Docker (recommended)

```bash
# Copy and fill in environment variables
cp backend/.env.example .env

# Start everything
docker compose up --build

# Open http://localhost:3000
```

Required variables in `.env` at project root (or as shell env):

```env
POSTGRES_PASSWORD=your-db-password
JWT_SECRET=a-long-random-secret

# Pick one LLM provider:
OPENAI_API_KEY=sk-...          # Option A: OpenAI
# GEMINI_API_KEY=...           # Option B: Gemini
# (or use Ollama profile below — no key needed)
```

### Ollama (fully local, no API key)

```bash
# Start with Ollama sidecar
docker compose --profile ollama up --build

# Pull models (first time only)
docker exec chatpdf_ollama ollama pull nomic-embed-text
docker exec chatpdf_ollama ollama pull llama3.2

# Set in backend/.env
OLLAMA_BASE_URL=http://localhost:11434/v1
EMBEDDING_MODEL=nomic-embed-text
CHAT_MODEL=llama3.2
EMBEDDING_DIMS=768
```

### Local Development

```bash
# Backend (Go)
cd backend
cp .env.example .env       # edit and set API keys
docker compose up postgres docling -d
go run ./cmd/server        # http://localhost:8080

# Frontend (Next.js) — separate terminal
cd frontend
npm install
npm run dev                # http://localhost:3000
```

## Environment Variables

| Variable | Required | Default | Description |
|---|---|---|---|
| `POSTGRES_PASSWORD` | yes | — | PostgreSQL password |
| `JWT_SECRET` | yes | — | JWT signing secret |
| `OPENAI_API_KEY` | one of A/B/C | — | OpenAI API key |
| `GEMINI_API_KEY` | one of A/B/C | — | Google Gemini API key |
| `OLLAMA_BASE_URL` | one of A/B/C | — | Ollama base URL |
| `EMBEDDING_MODEL` | no | provider default | Embedding model name |
| `CHAT_MODEL` | no | provider default | Chat model name |
| `PREMIUM_CHAT_MODEL` | no | provider default | Plus-tier chat model |
| `EMBEDDING_DIMS` | no | provider default | Embedding dimensions |
| `DOCLING_URL` | no | `http://docling:5555` | Docling service URL |
| `GOOGLE_CLIENT_ID` | no | — | Google OAuth client ID |
| `GOOGLE_CLIENT_SECRET` | no | — | Google OAuth client secret |
| `GOOGLE_REDIRECT_URI` | no | `http://localhost:8080/...` | OAuth redirect URI |
| `FRONTEND_URL` | no | `http://localhost:3000` | Frontend origin (CORS) |

## API Endpoints

| Method | Path | Description |
|---|---|---|
| `POST` | `/api/documents` | Upload document |
| `GET` | `/api/documents` | List documents |
| `GET` | `/api/documents/:id` | Get document |
| `DELETE` | `/api/documents/:id` | Delete document |
| `GET` | `/api/documents/:id/file` | Serve original file |
| `GET` | `/api/documents/:id/html` | Serve HTML render |
| `POST` | `/api/documents/:id/chat` | Stream chat (SSE) |
| `POST` | `/api/documents/:id/quiz` | Generate quiz |
| `POST` | `/api/documents/:id/summary` | Generate summary |
| `GET` | `/api/documents/:id/sessions` | List chat sessions |
| `GET` | `/api/sessions/:id/messages` | Get messages |
| `POST` | `/api/folders` | Create folder |
| `GET` | `/api/folders` | List folders |
| `POST` | `/api/folders/:id/chat` | Chat across folder |
| `POST` | `/api/auth/register` | Register |
| `POST` | `/api/auth/login` | Login |
| `GET` | `/api/auth/google` | Google OAuth |

## Project Structure

```
.
├── backend/                  # Go API server
│   ├── cmd/server/           # Entry point
│   ├── internal/
│   │   ├── api/handlers/     # HTTP handlers
│   │   ├── database/         # DB pool + migrations
│   │   ├── models/           # Data models
│   │   └── services/         # Business logic (RAG, chunking, embedding)
│   └── .env.example
├── docling-service/          # Python FastAPI — wraps Docling ML parser
│   ├── main.py
│   └── requirements.txt
├── frontend/                 # Next.js app
│   ├── app/                  # Pages
│   ├── components/           # UI components (PDF viewer, chat, upload)
│   └── lib/                  # API client, types, i18n
├── docker-compose.yml
└── Makefile
```

## License

MIT
