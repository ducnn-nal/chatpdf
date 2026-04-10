CREATE EXTENSION IF NOT EXISTS "uuid-ossp";
CREATE EXTENSION IF NOT EXISTS vector;

-- Users
CREATE TABLE IF NOT EXISTS users (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    email VARCHAR(255) NOT NULL UNIQUE,
    name VARCHAR(255) NOT NULL DEFAULT '',
    avatar_url TEXT NOT NULL DEFAULT '',
    password_hash TEXT NOT NULL DEFAULT '',   -- empty for OAuth-only accounts
    provider VARCHAR(50) NOT NULL DEFAULT 'local', -- 'local' | 'google'
    provider_id TEXT NOT NULL DEFAULT '',          -- Google sub / empty for local
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS users_email_idx ON users(email);
CREATE INDEX IF NOT EXISTS users_provider_idx ON users(provider, provider_id);

CREATE TABLE IF NOT EXISTS documents (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    user_id UUID,                -- NULL = legacy; set for all new docs (logged-in or guest)
    name VARCHAR(500) NOT NULL,
    original_name VARCHAR(500) NOT NULL,
    file_type VARCHAR(50) NOT NULL,
    file_size BIGINT NOT NULL,
    status VARCHAR(50) NOT NULL DEFAULT 'processing',
    page_count INTEGER DEFAULT 0,
    word_count INTEGER DEFAULT 0,
    error_message TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- embedding_dims is passed in at runtime via Go (see db.go)
CREATE TABLE IF NOT EXISTS chunks (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    document_id UUID NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
    content TEXT NOT NULL,
    embedding vector(EMBEDDING_DIMS_PLACEHOLDER),
    chunk_index INTEGER NOT NULL,
    page_number INTEGER,
    token_count INTEGER,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS chunks_document_id_idx ON chunks(document_id);

CREATE TABLE IF NOT EXISTS chat_sessions (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    document_id UUID NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
    title VARCHAR(500),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS messages (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    session_id UUID NOT NULL REFERENCES chat_sessions(id) ON DELETE CASCADE,
    role VARCHAR(20) NOT NULL CHECK (role IN ('user', 'assistant')),
    content TEXT NOT NULL,
    sources JSONB,
    feedback VARCHAR(10) CHECK (feedback IN ('like', 'dislike')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Idempotent migrations
DO $$ BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_name='messages' AND column_name='feedback'
  ) THEN
    ALTER TABLE messages ADD COLUMN feedback VARCHAR(10) CHECK (feedback IN ('like', 'dislike'));
  END IF;
END $$;

CREATE INDEX IF NOT EXISTS messages_session_id_idx ON messages(session_id);
CREATE INDEX IF NOT EXISTS documents_user_id_idx ON documents(user_id);

-- Idempotent: add user_id column if missing (existing DB without it)
DO $$ BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_name='documents' AND column_name='user_id'
  ) THEN
    ALTER TABLE documents ADD COLUMN user_id UUID;
    EXECUTE 'CREATE INDEX IF NOT EXISTS documents_user_id_idx ON documents(user_id)';
  END IF;
END $$;

-- Idempotent: drop FK constraint on user_id if it exists (we allow guest UUIDs not in users table)
DO $$ DECLARE
  con_name TEXT;
BEGIN
  SELECT tc.constraint_name INTO con_name
  FROM information_schema.table_constraints tc
  JOIN information_schema.key_column_usage kcu
    ON tc.constraint_name = kcu.constraint_name
  WHERE tc.table_name = 'documents'
    AND tc.constraint_type = 'FOREIGN KEY'
    AND kcu.column_name = 'user_id'
  LIMIT 1;
  IF con_name IS NOT NULL THEN
    EXECUTE 'ALTER TABLE documents DROP CONSTRAINT ' || quote_ident(con_name);
  END IF;
END $$;

-- Idempotent: ensure user_id is nullable
DO $$ BEGIN
  IF EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_name='documents' AND column_name='user_id' AND is_nullable='NO'
  ) THEN
    ALTER TABLE documents ALTER COLUMN user_id DROP NOT NULL;
  END IF;
END $$;

-- Idempotent: add plan column to users
DO $$ BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_name='users' AND column_name='plan'
  ) THEN
    ALTER TABLE users ADD COLUMN plan VARCHAR(20) NOT NULL DEFAULT 'free';
    ALTER TABLE users ADD COLUMN plan_expires_at TIMESTAMPTZ;
  END IF;
END $$;

-- Folders
CREATE TABLE IF NOT EXISTS folders (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    user_id TEXT NOT NULL,
    name VARCHAR(255) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS folders_user_id_idx ON folders(user_id);

-- Idempotent: add folder_id to documents
DO $$ BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_name='documents' AND column_name='folder_id'
  ) THEN
    ALTER TABLE documents ADD COLUMN folder_id UUID REFERENCES folders(id) ON DELETE SET NULL;
    CREATE INDEX IF NOT EXISTS documents_folder_id_idx ON documents(folder_id);
  END IF;
END $$;

-- Idempotent: add page_start to chunks (byte offset where page-specific text begins)
DO $$ BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_name='chunks' AND column_name='page_start'
  ) THEN
    ALTER TABLE chunks ADD COLUMN page_start INTEGER NOT NULL DEFAULT 0;
  END IF;
END $$;

-- Idempotent: add folder_id to chat_sessions (for folder-level chat)
DO $$ BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_name='chat_sessions' AND column_name='folder_id'
  ) THEN
    ALTER TABLE chat_sessions ADD COLUMN folder_id UUID REFERENCES folders(id) ON DELETE CASCADE;
  END IF;
END $$;

-- Idempotent: make chat_sessions.document_id nullable (folder sessions have no document)
DO $$ BEGIN
  IF EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_name='chat_sessions' AND column_name='document_id' AND is_nullable='NO'
  ) THEN
    ALTER TABLE chat_sessions ALTER COLUMN document_id DROP NOT NULL;
  END IF;
END $$;

-- Document blocks produced by Docling (one row per semantic block in a PDF)
CREATE TABLE IF NOT EXISTS document_blocks (
    id          UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    document_id UUID NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
    block_index INTEGER NOT NULL,
    block_type  VARCHAR(50) NOT NULL,   -- title | heading | text | list_item | table | image | caption | footnote | formula | code
    content     TEXT NOT NULL,
    page_number INTEGER NOT NULL DEFAULT 0,
    bbox        JSONB                   -- {l, t, r, b} in PDF points; nullable
);
CREATE INDEX IF NOT EXISTS document_blocks_document_id_idx ON document_blocks(document_id);

-- Idempotent: add block_id to chunks (links each chunk to its primary source block)
DO $$ BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_name='chunks' AND column_name='block_id'
  ) THEN
    ALTER TABLE chunks ADD COLUMN block_id UUID REFERENCES document_blocks(id) ON DELETE SET NULL;
  END IF;
END $$;

-- Idempotent: add bbox to chunks (union of all blocks merged into this chunk)
DO $$ BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_name='chunks' AND column_name='bbox'
  ) THEN
    ALTER TABLE chunks ADD COLUMN bbox JSONB;
  END IF;
END $$;
