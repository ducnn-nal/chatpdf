package services

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"time"
)

// DoclingBBox holds the bounding box of a block in PDF points.
type DoclingBBox struct {
	L float64 `json:"l"`
	T float64 `json:"t"`
	R float64 `json:"r"`
	B float64 `json:"b"`
}

// DoclingBlock is a single semantic block returned by the Docling service.
type DoclingBlock struct {
	ID      string       `json:"id"`
	Index   int          `json:"index"`
	Type    string       `json:"type"`    // title | heading | text | list_item | table | image | caption | footnote | formula | code
	Content string       `json:"content"` // plain text; markdown for tables
	Page    int          `json:"page"`
	BBox    *DoclingBBox `json:"bbox,omitempty"`
}

// DoclingResult is the full response from the Docling service.
type DoclingResult struct {
	PageCount int            `json:"page_count"`
	WordCount int            `json:"word_count"`
	Blocks    []DoclingBlock `json:"blocks"`
}

// doclingClient is a singleton HTTP client with a generous timeout (large PDFs are slow).
var doclingClient = &http.Client{Timeout: 10 * time.Minute}

// DoclingURL returns the base URL of the Docling microservice.
func DoclingURL() string {
	if u := os.Getenv("DOCLING_URL"); u != "" {
		return u
	}
	return "http://docling:5555"
}

// IsDoclingAvailable performs a lightweight health-check against the Docling service.
func IsDoclingAvailable() bool {
	resp, err := doclingClient.Get(DoclingURL() + "/health")
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

// CallDoclingService sends a PDF path to the Docling service and returns structured blocks.
func CallDoclingService(pdfPath string) (*DoclingResult, error) {
	body, _ := json.Marshal(map[string]string{"pdf_path": pdfPath})

	resp, err := doclingClient.Post(DoclingURL()+"/process", "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("docling request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		var detail struct {
			Detail string `json:"detail"`
		}
		json.NewDecoder(resp.Body).Decode(&detail)
		return nil, fmt.Errorf("docling service error %d: %s", resp.StatusCode, detail.Detail)
	}

	var result DoclingResult
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode docling response: %w", err)
	}
	return &result, nil
}
