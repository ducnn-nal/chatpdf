package services

import (
	"strings"
	"unicode/utf8"
)

// ── Block-aware chunking ───────────────────────────────────────────────────────

// BlockChunk is a chunk derived from one or more Docling blocks.
type BlockChunk struct {
	Content    string
	ChunkIndex int
	PageNumber int
	BlockID    string   // ID of the primary (first) block in this chunk
	BlockIDs   []string // IDs of ALL blocks merged into this chunk (for union bbox)
}

// standaloneTypes are block types that must never be merged with neighbors.
// table_row is NOT standalone — rows are merged together up to chunkSize so
// the heading+row context stays in the same chunk.
var standaloneTypes = map[string]bool{
	"table":   true, // whole-table fallback (when row splitting unavailable)
	"image":   true,
	"formula": true,
}

// ChunkBlocks converts Docling blocks into overlapping BlockChunks.
// Strategy:
//   - Standalone blocks (table, image, formula) always become their own chunk.
//   - Adjacent text/heading/list_item blocks are merged until chunkSize is reached.
//   - Overlap carries the tail of the previous chunk into the next one.
func ChunkBlocks(blocks []DoclingBlock, chunkSize, overlap int) []BlockChunk {
	if chunkSize <= 0 {
		chunkSize = 1000
	}
	if overlap <= 0 {
		overlap = 200
	}
	acc := &blockAccumulator{chunkSize: chunkSize, overlap: overlap}
	for _, b := range blocks {
		acc.add(b)
	}
	return acc.flush()
}

// blockAccumulator holds the mutable state for ChunkBlocks.
type blockAccumulator struct {
	chunkSize      int
	overlap        int
	chunks         []BlockChunk
	idx            int
	buf            strings.Builder
	bufLen         int
	curPage        int
	curBlockID     string
	curBlockIDs    []string // all block IDs accumulated in current buffer
	overlapTxt     string
	lastHeading    string // last heading/title seen — prepended to standalone blocks
	needPageUpdate bool   // true after flush: next appendToBuffer must refresh curPage
}

func (a *blockAccumulator) add(b DoclingBlock) {
	text := strings.TrimSpace(b.Content)
	if text == "" {
		return
	}
	// Track the latest heading so we can use it as context for following blocks
	if b.Type == "title" || b.Type == "heading" {
		a.lastHeading = text
	}
	if standaloneTypes[b.Type] {
		a.flushBuffer()
		a.appendStandalone(b, text)
		return
	}
	if a.bufLen > 0 && a.bufLen+len(text) > a.chunkSize {
		a.flushBuffer()
	}
	a.appendToBuffer(b, text)
}

func (a *blockAccumulator) appendStandalone(b DoclingBlock, text string) {
	// Prepend last heading so the standalone block has semantic context.
	content := text
	if a.lastHeading != "" && !strings.HasPrefix(text, a.lastHeading) {
		content = a.lastHeading + "\n\n" + text
	}
	a.chunks = append(a.chunks, BlockChunk{
		Content:    content,
		ChunkIndex: a.idx,
		PageNumber: b.Page,
		BlockID:    b.ID,
		BlockIDs:   []string{b.ID},
	})
	a.idx++
	a.needPageUpdate = true
}

func (a *blockAccumulator) appendToBuffer(b DoclingBlock, text string) {
	if a.bufLen == 0 || a.needPageUpdate {
		a.curPage = b.Page
		a.curBlockID = b.ID
		a.needPageUpdate = false
	}
	a.curBlockIDs = append(a.curBlockIDs, b.ID)
	a.buf.WriteString(text)
	a.buf.WriteString("\n\n")
	a.bufLen += len(text) + 2
}

func (a *blockAccumulator) flushBuffer() {
	content := strings.TrimSpace(a.buf.String())
	if len(content) < 50 {
		a.curBlockIDs = nil
		return
	}
	ids := make([]string, len(a.curBlockIDs))
	copy(ids, a.curBlockIDs)
	a.chunks = append(a.chunks, BlockChunk{
		Content:    content,
		ChunkIndex: a.idx,
		PageNumber: a.curPage,
		BlockID:    a.curBlockID,
		BlockIDs:   ids,
	})
	a.idx++
	a.curBlockIDs = nil
	a.overlapTxt = getLastNChars(content, a.overlap)
	a.buf.Reset()
	a.bufLen = 0
	if a.overlapTxt != "" {
		a.buf.WriteString(a.overlapTxt)
		a.buf.WriteString("\n\n")
		a.bufLen = len(a.overlapTxt) + 2
	}
	a.needPageUpdate = true
}

func (a *blockAccumulator) flush() []BlockChunk {
	if a.bufLen > 0 {
		a.flushBuffer()
	}
	return a.chunks
}

type TextChunk struct {
	Content    string
	ChunkIndex int
	PageNumber int
	// PageStart is the byte offset within Content where the page-specific text
	// begins (i.e. the length of the overlap prefix carried from the previous chunk).
	// Content[:PageStart] is overlap from the previous page; Content[PageStart:] is
	// new text that actually lives on PageNumber.
	PageStart int
}

type paraWithPage struct {
	text    string
	pageNum int
}

// ChunkPages splits page-aware content into overlapping chunks, preserving page numbers.
func ChunkPages(pages []PageText, chunkSize, overlap int) []TextChunk {
	if chunkSize <= 0 {
		chunkSize = 1000
	}
	if overlap <= 0 {
		overlap = 200
	}
	paras := flattenParagraphs(pages, chunkSize)
	raw := buildChunks(paras, chunkSize, overlap)
	return filterShort(raw, 50)
}

// flattenParagraphs converts pages into a flat list of sub-paragraphs, each ≤ chunkSize chars.
func flattenParagraphs(pages []PageText, chunkSize int) []paraWithPage {
	var out []paraWithPage
	for _, pg := range pages {
		for _, p := range splitParagraphs(pg.Text) {
			for _, sub := range splitLongParagraph(p, chunkSize) {
				out = append(out, paraWithPage{text: sub, pageNum: pg.PageNum})
			}
		}
	}
	return out
}

// buildChunks assembles overlapping TextChunks from a flat paragraph list.
func buildChunks(paras []paraWithPage, chunkSize, overlap int) []TextChunk {
	var chunks []TextChunk
	chunkIndex := 0
	var buf strings.Builder
	bufLen := 0
	currentPage := 0
	needPage := true
	overlapLen := 0 // length of the overlap prefix at the start of the current chunk

	flush := func() {
		if buf.Len() == 0 {
			return
		}
		chunks = append(chunks, TextChunk{
			Content:    strings.TrimSpace(buf.String()),
			ChunkIndex: chunkIndex,
			PageNumber: currentPage,
			PageStart:  overlapLen,
		})
		chunkIndex++
		tail := getLastNChars(buf.String(), overlap)
		overlapLen = len(tail) // next chunk will carry this many overlap bytes
		buf.Reset()
		buf.WriteString(tail)
		bufLen = len(tail)
		needPage = true
	}

	for _, para := range paras {
		if bufLen+len(para.text) > chunkSize && bufLen > 0 {
			flush()
		}
		if needPage {
			currentPage = para.pageNum
			needPage = false
		}
		buf.WriteString(para.text)
		buf.WriteString("\n\n")
		bufLen += len(para.text) + 2
	}
	flush()
	return chunks
}

// filterShort removes chunks shorter than minLen characters.
func filterShort(chunks []TextChunk, minLen int) []TextChunk {
	var out []TextChunk
	for _, c := range chunks {
		if len(strings.TrimSpace(c.Content)) > minLen {
			out = append(out, c)
		}
	}
	return out
}

// splitLongParagraph breaks a paragraph that exceeds maxLen into smaller pieces at word boundaries.
func splitLongParagraph(s string, maxLen int) []string {
	if len(s) <= maxLen {
		return []string{s}
	}
	var parts []string
	words := strings.Fields(s)
	var cur strings.Builder
	for _, w := range words {
		if cur.Len() > 0 && cur.Len()+1+len(w) > maxLen {
			parts = append(parts, cur.String())
			cur.Reset()
		}
		if cur.Len() > 0 {
			cur.WriteByte(' ')
		}
		cur.WriteString(w)
	}
	if cur.Len() > 0 {
		parts = append(parts, cur.String())
	}
	return parts
}

// ChunkText is kept for non-PDF files that don't have page info.
func ChunkText(text string, chunkSize, overlap int) []TextChunk {
	return ChunkPages([]PageText{{PageNum: 0, Text: text}}, chunkSize, overlap)
}

func splitParagraphs(text string) []string {
	raw := strings.Split(text, "\n")
	var paras []string
	var current strings.Builder

	for _, line := range raw {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			if current.Len() > 0 {
				paras = append(paras, current.String())
				current.Reset()
			}
		} else {
			if current.Len() > 0 {
				current.WriteString(" ")
			}
			current.WriteString(trimmed)
		}
	}

	if current.Len() > 0 {
		paras = append(paras, current.String())
	}

	return paras
}

func getLastNChars(s string, n int) string {
	if len(s) <= n {
		return s
	}
	cut := len(s) - n
	// Advance cut forward to the next valid UTF-8 rune boundary so we never
	// return a string that starts in the middle of a multi-byte sequence.
	for cut < len(s) && !utf8.RuneStart(s[cut]) {
		cut++
	}
	return s[cut:]
}
