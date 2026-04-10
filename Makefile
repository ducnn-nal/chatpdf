.PHONY: dev backend frontend docker-up docker-down setup

# Start everything with Docker
docker-up:
	OPENAI_API_KEY=$(OPENAI_API_KEY) docker compose up --build

docker-down:
	docker compose down -v

# Local development
setup:
	@echo "Setting up backend..."
	cd backend && go mod download
	@echo "Setting up frontend..."
	cd frontend && npm install

backend:
	cd backend && cp -n .env.example .env || true
	cd backend && go run ./cmd/server

frontend:
	cd frontend && npm run dev

dev:
	@echo "Start backend in one terminal: make backend"
	@echo "Start frontend in another:    make frontend"
	@echo "Or use Docker:                make docker-up OPENAI_API_KEY=sk-..."
