package services

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"html"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ledongthuc/pdf"
)

type PageText struct {
	PageNum int
	Text    string
}

type ExtractedContent struct {
	Pages     []PageText
	Blocks    []SemanticBlock // typed semantic blocks; nil = fall back to ChunkPages
	Text      string          // full concatenated text (for backwards compat)
	PageCount int
	WordCount int
}

// ConvertToPDF converts a non-PDF file to PDF using the appropriate tool.
// Returns the path to the resulting PDF (cached on subsequent calls).
func ConvertToPDF(filePath string) (string, error) {
	if strings.ToLower(filepath.Ext(filePath)) == ".pdf" {
		return filePath, nil
	}
	pdfPath := strings.TrimSuffix(filePath, filepath.Ext(filePath)) + ".pdf"
	if _, err := os.Stat(pdfPath); err == nil {
		return pdfPath, nil
	}
	srcPath, cleanup, err := prepareSourceForPDF(filePath)
	if err != nil {
		return "", err
	}
	if cleanup != nil {
		defer cleanup()
	}
	return convertViaSoffice(srcPath, pdfPath)
}

// prepareSourceForPDF normalises filePath into a form soffice can convert.
// For images it converts directly and returns ("", nil, nil) — caller must
// check the returned srcPath. cleanup removes any temp file created.
func prepareSourceForPDF(filePath string) (srcPath string, cleanup func(), err error) {
	ext := strings.ToLower(filepath.Ext(filePath))
	if ext == ".jpg" || ext == ".jpeg" || ext == ".png" {
		return filePath, nil, nil // images handled by ImageMagick in convertViaSoffice
	}
	if ext == ".md" {
		return markdownToTempHTML(filePath)
	}
	if isMIMEHTML(filePath) {
		tmpHTML, err := extractMIMEHTMLToFile(filePath)
		if err != nil {
			return "", nil, fmt.Errorf("extract MIME HTML: %w", err)
		}
		return tmpHTML, func() { os.Remove(tmpHTML) }, nil
	}
	return filePath, nil, nil
}

// convertViaSoffice runs LibreOffice or ImageMagick to produce pdfPath from srcPath.
func convertViaSoffice(srcPath, pdfPath string) (string, error) {
	ext := strings.ToLower(filepath.Ext(srcPath))
	if ext == ".jpg" || ext == ".jpeg" || ext == ".png" {
		out, err := exec.Command("convert", srcPath, pdfPath).CombinedOutput()
		if err != nil {
			return "", fmt.Errorf("imagemagick convert: %w: %s", err, out)
		}
		return pdfPath, nil
	}
	tmpDir, err := sofficeConvert(srcPath, "pdf")
	if err != nil {
		return "", fmt.Errorf("soffice convert: %w", err)
	}
	defer os.RemoveAll(tmpDir)
	generated := filepath.Join(tmpDir, strings.TrimSuffix(filepath.Base(srcPath), filepath.Ext(srcPath))+".pdf")
	if _, err := os.Stat(generated); err != nil {
		return "", fmt.Errorf("converted PDF not found: %s", generated)
	}
	if err := copyFile(generated, pdfPath); err != nil {
		return "", fmt.Errorf("copy PDF: %w", err)
	}
	return pdfPath, nil
}

// markdownToTempHTML converts a markdown file to a temp .html file for LibreOffice.
// Caller must invoke the returned cleanup function.
func markdownToTempHTML(filePath string) (string, func(), error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return "", nil, err
	}
	f, err := os.CreateTemp("", "md-*.html")
	if err != nil {
		return "", nil, err
	}
	f.WriteString(markdownToBasicHTML(string(data)))
	f.Close()
	return f.Name(), func() { os.Remove(f.Name()) }, nil
}

// copyFile copies src to dst, works across different filesystems.
func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	if _, err := io.Copy(out, in); err != nil {
		os.Remove(dst)
		return err
	}
	return out.Close()
}

// ConvertPDFToHTML converts a PDF file to a self-contained HTML file using
// pdftohtml (poppler-utils). All images are embedded as base64 data URIs so
// the resulting file can be served standalone.
func ConvertPDFToHTML(pdfPath, destDir, outputName string) error {
	outPath := filepath.Join(destDir, outputName)
	cmd := exec.Command(
		"pdftohtml",
		"-c",        // complex layout mode
		"-noframes", // single file, no frameset
		"-s",        // generate single HTML document
		"-enc", "UTF-8",
		pdfPath,
		outPath,
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("pdftohtml: %w: %s", err, out)
	}

	// Embed external images as base64 data URIs
	if err := embedImages(outPath, destDir); err != nil {
		return fmt.Errorf("embedImages: %w", err)
	}

	// Strip filename from internal links (e.g. "foo.html#2" → "#2")
	if err := fixInternalLinks(outPath); err != nil {
		return fmt.Errorf("fixInternalLinks: %w", err)
	}
	return nil
}

var imgSrcRe = regexp.MustCompile(`(?i)src="([^"]+)"`)

// hrefInternalRe matches href="something.html#anchor" or href="something.html"
// produced by pdftohtml internal navigation links.
var hrefInternalRe = regexp.MustCompile(`(?i)href="[^"]*\.html(#[^"]*)?\"`)

// fixInternalLinks rewrites pdftohtml internal hrefs so they work inside a
// srcdoc iframe (no base URL). "foo.html#3" → "#3", "foo.html" → "#".
func fixInternalLinks(htmlPath string) error {
	data, err := os.ReadFile(htmlPath)
	if err != nil {
		return err
	}

	result := hrefInternalRe.ReplaceAllFunc(data, func(match []byte) []byte {
		// Extract the anchor part if present
		s := string(match)
		if idx := strings.Index(s, "#"); idx != -1 {
			anchor := s[idx : len(s)-1] // e.g. "#3"
			return []byte(`href="` + anchor + `"`)
		}
		return []byte(`href="#"`)
	})

	return os.WriteFile(htmlPath, result, 0644)
}

// embedImages reads an HTML file, replaces relative image src attributes with
// base64 data URIs, and writes the result back.
func embedImages(htmlPath, baseDir string) error {
	data, err := os.ReadFile(htmlPath)
	if err != nil {
		return err
	}

	result := imgSrcRe.ReplaceAllFunc(data, func(match []byte) []byte {
		// Extract the src value
		sub := imgSrcRe.FindSubmatch(match)
		if len(sub) < 2 {
			return match
		}
		src := string(sub[1])

		// Skip already-embedded or remote URLs
		if strings.HasPrefix(src, "data:") || strings.HasPrefix(src, "http") {
			return match
		}

		imgPath := filepath.Join(baseDir, src)
		imgData, err := os.ReadFile(imgPath)
		if err != nil {
			return match // leave as-is if file not found
		}

		ext := strings.ToLower(filepath.Ext(src))
		mimeType := mime.TypeByExtension(ext)
		if mimeType == "" {
			mimeType = "image/png"
		}

		encoded := base64.StdEncoding.EncodeToString(imgData)
		dataURI := fmt.Sprintf(`src="data:%s;base64,%s"`, mimeType, encoded)
		return []byte(dataURI)
	})

	return os.WriteFile(htmlPath, result, 0644)
}

func ExtractText(filePath string) (*ExtractedContent, error) {
	ext := strings.ToLower(filepath.Ext(filePath))
	switch ext {
	case ".pdf":
		return extractPDF(filePath)
	case ".docx":
		return extractDOCX(filePath)
	case ".doc":
		return extractDOC(filePath)
	case ".txt":
		return extractTXT(filePath)
	case ".html", ".htm":
		return extractHTMLFile(filePath)
	case ".md":
		return extractMarkdown(filePath)
	case ".jpg", ".jpeg", ".png":
		return extractImage(filePath)
	case ".ppt", ".pptx", ".odt", ".odp", ".rtf":
		return extractViaLibreOffice(filePath)
	default:
		return nil, fmt.Errorf("unsupported file type: %s", ext)
	}
}

// extractPDF tries pdftotext first (better font support), falls back to ledongthuc/pdf.
func extractPDF(filePath string) (*ExtractedContent, error) {
	if _, err := exec.LookPath("pdftotext"); err == nil {
		result, err := extractPDFWithPoppler(filePath)
		if err == nil && len(result.Pages) > 0 {
			return result, nil
		}
	}
	return extractPDFWithLib(filePath)
}

// extractPDFWithPoppler uses pdftotext to extract text per page.
// Strategy: split on form-feed characters (pdftotext page separator) — no pdfinfo needed.
func extractPDFWithPoppler(filePath string) (*ExtractedContent, error) {
	out, err := exec.Command("pdftotext", "-enc", "UTF-8", "-layout", filePath, "-").Output()
	if err != nil {
		return nil, fmt.Errorf("pdftotext: %w", err)
	}

	pages, fullBuilder := splitPagesByFormFeed(string(out))

	// If the form-feed split gave only one page, try the pdfinfo+per-page approach
	// (some PDFs don't emit form feeds).
	if len(pages) <= 1 {
		if pc := pdfPageCount(filePath); pc > 1 {
			pages, fullBuilder = extractPagesByRange(filePath, pc)
		}
	}

	if len(pages) == 0 {
		pages, fullBuilder = fullTextAsOnePage(string(out))
	}

	fullText := strings.TrimSpace(fullBuilder.String())
	return &ExtractedContent{
		Pages:     pages,
		Blocks:    ExtractSemanticBlocks(pages),
		Text:      fullText,
		PageCount: len(pages),
		WordCount: countWords(fullText),
	}, nil
}

// splitPagesByFormFeed splits pdftotext output on the \f (form feed) page separator.
// pdftotext emits \f between pages, so page N has index N-1 in the resulting slice.
func splitPagesByFormFeed(raw string) ([]PageText, strings.Builder) {
	rawPages := strings.Split(raw, "\f")
	var pages []PageText
	var b strings.Builder
	for i, rp := range rawPages {
		cleaned := cleanText(rp)
		if cleaned == "" {
			continue
		}
		pages = append(pages, PageText{PageNum: i + 1, Text: cleaned})
		b.WriteString(cleaned)
		b.WriteString("\n")
	}
	return pages, b
}

// pdfPageCount returns the page count from pdfinfo, or 0 if unavailable.
func pdfPageCount(filePath string) int {
	out, err := exec.Command("pdfinfo", filePath).Output()
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, "Pages:") {
			if n, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "Pages:"))); err == nil {
				return n
			}
		}
	}
	return 0
}

// extractPagesByRange runs pdftotext once per page — fallback when form-feed split fails.
func extractPagesByRange(filePath string, pageCount int) ([]PageText, strings.Builder) {
	var pages []PageText
	var b strings.Builder
	for i := 1; i <= pageCount; i++ {
		out, err := exec.Command(
			"pdftotext", "-enc", "UTF-8", "-layout",
			"-f", strconv.Itoa(i), "-l", strconv.Itoa(i),
			filePath, "-",
		).Output()
		if err != nil {
			continue
		}
		if cleaned := cleanText(string(out)); cleaned != "" {
			pages = append(pages, PageText{PageNum: i, Text: cleaned})
			b.WriteString(cleaned)
			b.WriteString("\n")
		}
	}
	return pages, b
}

// fullTextAsOnePage wraps the full extracted text as a single page entry.
func fullTextAsOnePage(raw string) ([]PageText, strings.Builder) {
	var b strings.Builder
	var pages []PageText
	if cleaned := cleanText(raw); cleaned != "" {
		pages = []PageText{{PageNum: 1, Text: cleaned}}
		b.WriteString(cleaned)
	}
	return pages, b
}

// extractPDFWithLib is the fallback using ledongthuc/pdf.
func extractPDFWithLib(filePath string) (*ExtractedContent, error) {
	f, r, err := pdf.Open(filePath)
	if err != nil {
		return nil, fmt.Errorf("open pdf: %w", err)
	}
	defer f.Close()

	pageCount := r.NumPage()
	var pages []PageText
	var fullBuilder strings.Builder

	for i := 1; i <= pageCount; i++ {
		page := r.Page(i)
		if page.V.IsNull() {
			continue
		}
		text, err := page.GetPlainText(nil)
		if err != nil {
			continue
		}
		cleaned := cleanText(text)
		if cleaned == "" {
			continue
		}
		pages = append(pages, PageText{PageNum: i, Text: cleaned})
		fullBuilder.WriteString(cleaned)
		fullBuilder.WriteString("\n")
	}

	fullText := strings.TrimSpace(fullBuilder.String())
	return &ExtractedContent{
		Pages:     pages,
		Blocks:    ExtractSemanticBlocks(pages),
		Text:      fullText,
		PageCount: pageCount,
		WordCount: countWords(fullText),
	}, nil
}

func extractDOCX(filePath string) (*ExtractedContent, error) {
	r, err := zip.OpenReader(filePath)
	if err != nil {
		return nil, fmt.Errorf("open docx: %w", err)
	}
	defer r.Close()

	var content string
	var blocks []SemanticBlock
	for _, f := range r.File {
		if f.Name == "word/document.xml" {
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			data, err := io.ReadAll(rc)
			rc.Close()
			if err != nil {
				return nil, err
			}
			content = parseDocxXML(data)
			blocks = ExtractDocxBlocks(data)
			break
		}
	}

	content = cleanText(content)
	return &ExtractedContent{
		Blocks:    blocks,
		Text:      content,
		PageCount: estimatePages(content),
		WordCount: countWords(content),
	}, nil
}

func parseDocxXML(data []byte) string {
	var sb strings.Builder
	decoder := xml.NewDecoder(bytes.NewReader(data))

	for {
		token, err := decoder.Token()
		if err != nil {
			break
		}

		switch t := token.(type) {
		case xml.StartElement:
			if t.Name.Local == "t" {
				var text struct {
					Content string `xml:",chardata"`
				}
				if err := decoder.DecodeElement(&text, &t); err == nil {
					sb.WriteString(text.Content)
				}
			} else if t.Name.Local == "p" {
				sb.WriteString("\n")
			}
		}
	}

	return sb.String()
}

// extractDOC extracts text from legacy .doc files by converting to txt via LibreOffice.
func extractDOC(filePath string) (*ExtractedContent, error) {
	// MIME HTML disguised as .doc (e.g. Confluence export)
	if isMIMEHTML(filePath) {
		htmlContent, err := extractMIMEHTMLContent(filePath)
		if err != nil {
			return nil, fmt.Errorf("extract MIME HTML: %w", err)
		}
		text := strings.TrimSpace(sanitizeUTF8(stripHTMLTags(htmlContent)))
		return &ExtractedContent{
			Text:      text,
			Pages:     []PageText{{PageNum: 1, Text: text}},
			PageCount: 1,
			WordCount: countWords(text),
		}, nil
	}

	// True binary .doc — convert via LibreOffice
	tmpDir, err := os.MkdirTemp("", "doc-extract-*")
	if err != nil {
		return nil, fmt.Errorf("mkdtemp: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	out, err := exec.Command(
		"soffice", "--headless",
		"--convert-to", "txt:Text",
		"--outdir", tmpDir,
		filePath,
	).CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("soffice convert doc: %w: %s", err, out)
	}

	baseName := strings.TrimSuffix(filepath.Base(filePath), filepath.Ext(filePath)) + ".txt"
	data, err := os.ReadFile(filepath.Join(tmpDir, baseName))
	if err != nil {
		return nil, fmt.Errorf("read converted txt: %w", err)
	}

	text := strings.TrimSpace(sanitizeUTF8(string(data)))
	return &ExtractedContent{
		Text:      text,
		Pages:     []PageText{{PageNum: 1, Text: text}},
		PageCount: 1,
		WordCount: countWords(text),
	}, nil
}

// isMIMEHTML returns true if the file looks like a MIME-encoded HTML document
// (e.g. Confluence/Word "Save as Web Page" .doc exports).
func isMIMEHTML(filePath string) bool {
	f, err := os.Open(filePath)
	if err != nil {
		return false
	}
	defer f.Close()
	buf := make([]byte, 512)
	n, _ := f.Read(buf)
	head := string(buf[:n])
	return strings.Contains(head, "MIME-Version:") || strings.Contains(head, "Content-Type: multipart/")
}

// extractMIMEHTMLContent parses a MIME file and returns the text/html part body.
func extractMIMEHTMLContent(filePath string) (string, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return "", err
	}
	msg, err := mail.ReadMessage(bytes.NewReader(data))
	if err != nil {
		return "", fmt.Errorf("parse mail: %w", err)
	}
	mediaType, params, _ := mime.ParseMediaType(msg.Header.Get("Content-Type"))
	if strings.HasPrefix(mediaType, "multipart/") {
		mr := multipart.NewReader(msg.Body, params["boundary"])
		for {
			part, err := mr.NextPart()
			if err != nil {
				break
			}
			ct, _, _ := mime.ParseMediaType(part.Header.Get("Content-Type"))
			if ct != "text/html" {
				continue
			}
			var r io.Reader = part
			if strings.EqualFold(part.Header.Get("Content-Transfer-Encoding"), "quoted-printable") {
				r = quotedprintable.NewReader(part)
			}
			body, _ := io.ReadAll(r)
			return string(body), nil
		}
		return "", fmt.Errorf("no text/html part found in MIME file")
	}
	body, _ := io.ReadAll(msg.Body)
	return string(body), nil
}

// extractMIMEHTMLToFile writes the HTML part of a MIME file to a temp .html file.
// Caller is responsible for deleting the file.
func extractMIMEHTMLToFile(filePath string) (string, error) {
	htmlContent, err := extractMIMEHTMLContent(filePath)
	if err != nil {
		return "", err
	}
	f, err := os.CreateTemp("", "mime-html-*.html")
	if err != nil {
		return "", err
	}
	if _, err := f.WriteString(htmlContent); err != nil {
		f.Close()
		os.Remove(f.Name())
		return "", err
	}
	f.Close()
	return f.Name(), nil
}

var htmlTagRe = regexp.MustCompile(`<[^>]+>`)

// stripHTMLTags removes HTML tags and decodes common entities.
func stripHTMLTags(s string) string {
	s = htmlTagRe.ReplaceAllString(s, " ")
	s = strings.ReplaceAll(s, "&nbsp;", " ")
	s = strings.ReplaceAll(s, "&amp;", "&")
	s = strings.ReplaceAll(s, "&lt;", "<")
	s = strings.ReplaceAll(s, "&gt;", ">")
	s = strings.ReplaceAll(s, "&quot;", "\"")
	s = strings.ReplaceAll(s, "&#39;", "'")
	return strings.Join(strings.Fields(s), " ")
}

// sofficeConvert runs LibreOffice headless conversion and returns the output dir.
// format examples: "txt:Text", "pdf". Caller must remove the returned tmpDir.
func sofficeConvert(filePath, format string) (tmpDir string, err error) {
	tmpDir, err = os.MkdirTemp("", "lo-*")
	if err != nil {
		return "", fmt.Errorf("mkdtemp: %w", err)
	}
	out, err := exec.Command("soffice", "--headless", "--convert-to", format, "--outdir", tmpDir, filePath).CombinedOutput()
	if err != nil {
		os.RemoveAll(tmpDir)
		return "", fmt.Errorf("soffice: %w: %s", err, out)
	}
	return tmpDir, nil
}

// extractViaLibreOffice converts office files (ppt, pptx, odt, odp, rtf) to txt via soffice.
func extractViaLibreOffice(filePath string) (*ExtractedContent, error) {
	tmpDir, err := sofficeConvert(filePath, "txt:Text")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpDir)

	baseName := strings.TrimSuffix(filepath.Base(filePath), filepath.Ext(filePath)) + ".txt"
	data, err := os.ReadFile(filepath.Join(tmpDir, baseName))
	if err != nil {
		return nil, fmt.Errorf("read txt: %w", err)
	}

	text := strings.TrimSpace(sanitizeUTF8(string(data)))
	return &ExtractedContent{
		Text: text, Pages: []PageText{{PageNum: 1, Text: text}},
		PageCount: 1, WordCount: countWords(text),
	}, nil
}

// extractHTMLFile reads an HTML file and strips tags for plain text.
func extractHTMLFile(filePath string) (*ExtractedContent, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("read html: %w", err)
	}
	text := strings.TrimSpace(sanitizeUTF8(stripHTMLTags(string(data))))
	return &ExtractedContent{
		Text: text, Pages: []PageText{{PageNum: 1, Text: text}},
		PageCount: 1, WordCount: countWords(text),
	}, nil
}

// extractMarkdown reads a markdown file and strips basic syntax.
func extractMarkdown(filePath string) (*ExtractedContent, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("read md: %w", err)
	}
	text := strings.TrimSpace(sanitizeUTF8(stripMarkdown(string(data))))
	return &ExtractedContent{
		Text: text, Pages: []PageText{{PageNum: 1, Text: text}},
		PageCount: 1, WordCount: countWords(text),
	}, nil
}

// extractImage uses tesseract OCR to extract text from image files.
func extractImage(filePath string) (*ExtractedContent, error) {
	out, err := exec.Command("tesseract", filePath, "stdout", "--oem", "1", "-l", "eng+vie").Output()
	if err != nil {
		return nil, fmt.Errorf("tesseract: %w", err)
	}
	text := strings.TrimSpace(sanitizeUTF8(string(out)))
	return &ExtractedContent{
		Text: text, Pages: []PageText{{PageNum: 1, Text: text}},
		PageCount: 1, WordCount: countWords(text),
	}, nil
}

var mdHeaderRe = regexp.MustCompile(`(?m)^#{1,6}\s+`)
var mdEmphRe = regexp.MustCompile(`\*{1,3}([^*\n]+)\*{1,3}`)
var mdUnderRe = regexp.MustCompile(`_{1,3}([^_\n]+)_{1,3}`)
var mdLinkRe = regexp.MustCompile(`\[([^\]]+)\]\([^)]+\)`)
var mdCodeBlockRe = regexp.MustCompile("(?s)```[^`]*```")
var mdInlineCodeRe = regexp.MustCompile("`([^`]+)`")

// stripMarkdown removes common markdown syntax, leaving plain text.
func stripMarkdown(s string) string {
	s = mdCodeBlockRe.ReplaceAllString(s, " ")
	s = mdHeaderRe.ReplaceAllString(s, "")
	s = mdEmphRe.ReplaceAllString(s, "$1")
	s = mdUnderRe.ReplaceAllString(s, "$1")
	s = mdLinkRe.ReplaceAllString(s, "$1")
	s = mdInlineCodeRe.ReplaceAllString(s, "$1")
	return strings.Join(strings.Fields(s), " ")
}

// markdownToBasicHTML converts markdown to minimal HTML for LibreOffice PDF conversion.
func markdownToBasicHTML(md string) string {
	var sb strings.Builder
	sb.WriteString("<html><body style='font-family:sans-serif;max-width:800px;margin:2em auto;line-height:1.6'>")
	for _, line := range strings.Split(md, "\n") {
		esc := html.EscapeString(line)
		switch {
		case strings.HasPrefix(line, "### "):
			sb.WriteString("<h3>" + esc[4:] + "</h3>")
		case strings.HasPrefix(line, "## "):
			sb.WriteString("<h2>" + esc[3:] + "</h2>")
		case strings.HasPrefix(line, "# "):
			sb.WriteString("<h1>" + esc[2:] + "</h1>")
		case strings.TrimSpace(line) == "":
			sb.WriteString("<br>")
		default:
			sb.WriteString("<p>" + esc + "</p>")
		}
	}
	sb.WriteString("</body></html>")
	return sb.String()
}

func extractTXT(filePath string) (*ExtractedContent, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("read txt: %w", err)
	}

	content := cleanText(string(data))
	return &ExtractedContent{
		Text:      content,
		PageCount: estimatePages(content),
		WordCount: countWords(content),
	}, nil
}

// sanitizeUTF8 fixes encoding issues common in PDFs:
// - If the string is already valid UTF-8, only strips null bytes / bad control chars.
// - If it contains invalid UTF-8 sequences (e.g. Windows-1252 / Latin-1 bytes from
//   the PDF reader), each invalid byte is re-interpreted as its Unicode code point
//   (Latin-1 superset), which correctly handles Vietnamese characters encoded in
//   Windows-1252 or ISO-8859-1.
func sanitizeUTF8(s string) string {
	// Fast path: already valid UTF-8 — just strip PostgreSQL-illegal chars.
	if utf8.ValidString(s) {
		return stripIllegal(s)
	}

	// Slow path: re-decode treating each invalid byte as Latin-1.
	var buf bytes.Buffer
	buf.Grow(len(s))
	for len(s) > 0 {
		r, size := utf8.DecodeRuneInString(s)
		if r == utf8.RuneError && size == 1 {
			// Invalid byte — treat as Latin-1 (Windows-1252 superset)
			r = rune(s[0])
			size = 1
		}
		s = s[size:]
		if r == 0 || (r < 32 && r != '\n' && r != '\t') {
			continue
		}
		buf.WriteRune(r)
	}
	return buf.String()
}

// stripIllegal removes null bytes and control chars PostgreSQL rejects from
// an already-valid UTF-8 string.
func stripIllegal(s string) string {
	var buf bytes.Buffer
	buf.Grow(len(s))
	for _, r := range s {
		if r == 0 || (r < 32 && r != '\n' && r != '\t') {
			continue
		}
		buf.WriteRune(r)
	}
	return buf.String()
}

func cleanText(s string) string {
	s = sanitizeUTF8(s)

	var sb strings.Builder
	prevSpace := false
	for _, r := range s {
		if unicode.IsSpace(r) && r != '\n' {
			if !prevSpace {
				sb.WriteRune(' ')
			}
			prevSpace = true
		} else {
			sb.WriteRune(r)
			prevSpace = false
		}
	}
	return strings.TrimSpace(sb.String())
}

func countWords(s string) int {
	return len(strings.Fields(s))
}

func estimatePages(text string) int {
	words := countWords(text)
	pages := words / 500
	if pages == 0 {
		return 1
	}
	return pages
}

