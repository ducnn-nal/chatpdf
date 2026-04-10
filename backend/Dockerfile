FROM golang:1.22-alpine AS builder

RUN apk add --no-cache gcc musl-dev git

WORKDIR /app

COPY . .

RUN go mod tidy && go mod download

RUN CGO_ENABLED=0 GOOS=linux go build -o server ./cmd/server

FROM alpine:3.19

RUN apk add --no-cache \
    ca-certificates \
    poppler-utils \
    libreoffice \
    font-noto \
    imagemagick \
    tesseract-ocr \
    tesseract-ocr-data-eng \
    tesseract-ocr-data-vie

WORKDIR /app
COPY --from=builder /app/server .
COPY --from=builder /app/internal/database/migrations ./internal/database/migrations

EXPOSE 8080
CMD ["./server"]
