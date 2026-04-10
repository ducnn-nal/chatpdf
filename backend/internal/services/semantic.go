package services

import (
	"bytes"
	"encoding/xml"
	"regexp"
	"strings"
	"unicode"
)

// BlockType classifies the role of a text block in the document.
type BlockType string

const (
	BlockHeading   BlockType = "heading"
	BlockParagraph BlockType = "paragraph"
	BlockList      BlockType = "list"
	BlockTable     BlockType = "table"
)

// SemanticBlock is a coherent unit of meaning extracted from a document.
type SemanticBlock struct {
	Type    BlockType
	Content string
	PageNum int
}

// ── compiled regexes ──────────────────────────────────────────────────────────

var (
	// Common list prefixes: -, •, *, ○, numbers, letters
	listPrefixRe = regexp.MustCompile(`^\s*(?:[-•*○◦‣]|\d+[.)\]]|[a-zA-Z][.)\]])\s`)

	// Two or more runs of 3+ spaces/tabs → probable table columns
	multiSpaceRe = regexp.MustCompile(`[ \t]{3,}`)

	// Section numbering: "1.2.3 Title" or "Chapter / Mục / Phần / Điều …"
	sectionNumRe = regexp.MustCompile(`(?i)^\d+(?:\.\d+)*\s+\S|^(?:chapter|section|appendix|article|chương|mục|phần|điều|khoản)\s`)

	// All-uppercase heading (supports Vietnamese diacritics)
	allCapsRe = regexp.MustCompile(`^[A-ZĐÀÁÂÃÈÉÊÌÍÒÓÔÕÙÚÝĂƠƯ\s\d.,:()\-–—/]+$`)

	// Multiple consecutive blank lines → one blank line
	multiBlankRe = regexp.MustCompile(`\n[ \t]*\n`)
)

// ── Public API ────────────────────────────────────────────────────────────────

// ExtractSemanticBlocks converts page-aware plain text into typed semantic blocks.
// Works for any []PageText (PDF, TXT, etc.) using heuristics only — no external tools.
func ExtractSemanticBlocks(pages []PageText) []SemanticBlock {
	var out []SemanticBlock
	for _, pg := range pages {
		out = append(out, pageToBlocks(pg.Text, pg.PageNum)...)
	}
	return out
}

// ExtractDocxBlocks parses a DOCX word/document.xml byte slice and returns
// semantic blocks derived from paragraph styles (w:pStyle) and list markers (w:numPr).
func ExtractDocxBlocks(xmlData []byte) []SemanticBlock {
	paras := parseDocxParas(xmlData)
	var out []SemanticBlock
	for _, p := range paras {
		content := strings.TrimSpace(p.text)
		if content == "" {
			continue
		}
		out = append(out, SemanticBlock{
			Type:    docxStyleToBlock(p.style, p.isList),
			Content: content,
			PageNum: 1, // DOCX has no reliable page info without rendering
		})
	}
	return out
}

// ── PDF / plain-text heuristic extraction ────────────────────────────────────

func pageToBlocks(text string, pageNum int) []SemanticBlock {
	// Collapse 2+ blank lines into one separator
	norm := multiBlankRe.ReplaceAllString(text, "\n\n")
	groups := strings.Split(norm, "\n\n")

	var out []SemanticBlock
	for _, g := range groups {
		g = strings.TrimSpace(g)
		if g == "" {
			continue
		}
		lines := nonEmptyLines(g)
		if len(lines) == 0 {
			continue
		}
		out = append(out, SemanticBlock{
			Type:    classifyBlock(lines),
			Content: g,
			PageNum: pageNum,
		})
	}
	return out
}

func nonEmptyLines(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if strings.TrimSpace(l) != "" {
			out = append(out, l)
		}
	}
	return out
}

// classifyBlock determines the semantic type of a block (group of non-empty lines).
func classifyBlock(lines []string) BlockType {
	// ── List ──────────────────────────────────────────────────────────────────
	listHits := 0
	for _, l := range lines {
		if listPrefixRe.MatchString(l) {
			listHits++
		}
	}
	// Majority rule: more than half the lines look like list items
	if listHits >= 1 && listHits*2 >= len(lines) {
		return BlockList
	}

	// ── Table ─────────────────────────────────────────────────────────────────
	if len(lines) >= 2 {
		tableHits := 0
		for _, l := range lines {
			if len(multiSpaceRe.FindAllString(l, -1)) >= 2 {
				tableHits++
			}
		}
		if tableHits >= 2 && tableHits*2 >= len(lines) {
			return BlockTable
		}
	}

	// ── Heading ───────────────────────────────────────────────────────────────
	// Only consider single-line or two-line groups as potential headings
	if len(lines) <= 2 {
		joined := strings.TrimSpace(strings.Join(lines, " "))
		words := strings.Fields(joined)
		n := len(words)
		if n == 0 {
			return BlockParagraph
		}
		// Sentence-ending punctuation rules out a heading
		endsWithStop := strings.HasSuffix(joined, ".") ||
			strings.HasSuffix(joined, ",") ||
			strings.HasSuffix(joined, ";")

		// Numbered section: "1.2 Introduction" or "Chapter 3 …"
		if !endsWithStop && n <= 20 && sectionNumRe.MatchString(joined) {
			return BlockHeading
		}
		// ALL-CAPS with at least 2 words (common in PDF headings)
		if !endsWithStop && n >= 2 && n <= 15 && allCapsRe.MatchString(joined) {
			return BlockHeading
		}
		// Short + Title-case + no sentence stop
		if !endsWithStop && n <= 10 && len(joined) <= 80 && startsUpper(joined) {
			return BlockHeading
		}
	}

	return BlockParagraph
}

func startsUpper(s string) bool {
	for _, r := range s {
		return unicode.IsUpper(r) || unicode.IsDigit(r)
	}
	return false
}

// ── DOCX XML extraction ───────────────────────────────────────────────────────

type docxPara struct {
	style  string // w:pStyle val, e.g. "Heading1", "Normal", "ListParagraph"
	isList bool   // true if w:numPr present (numbered/bulleted list)
	text   string
}

func docxStyleToBlock(style string, isList bool) BlockType {
	sl := strings.ToLower(style)
	if isList || strings.Contains(sl, "list") {
		return BlockList
	}
	if strings.Contains(sl, "heading") || strings.Contains(sl, "title") {
		return BlockHeading
	}
	if strings.Contains(sl, "table") {
		return BlockTable
	}
	return BlockParagraph
}

// parseDocxParas streams the DOCX XML and collects paragraphs with their styles.
// Uses streaming decode (same approach as the existing parseDocxXML) to handle
// the w: namespace gracefully by matching on Name.Local only.
func parseDocxParas(data []byte) []docxPara {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var out []docxPara
	var cur *docxPara
	inRun := false

	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "p": // w:p — paragraph start
				cur = &docxPara{}
			case "pStyle": // w:pStyle
				if cur != nil {
					for _, a := range t.Attr {
						if a.Name.Local == "val" {
							cur.style = a.Value
						}
					}
				}
			case "numPr": // w:numPr — list numbering definition
				if cur != nil {
					cur.isList = true
				}
			case "r": // w:r — text run
				inRun = true
			case "t": // w:t — actual text
				if cur != nil && inRun {
					var inner struct {
						V string `xml:",chardata"`
					}
					_ = dec.DecodeElement(&inner, &t)
					cur.text += inner.V
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "p":
				if cur != nil {
					out = append(out, *cur)
					cur = nil
				}
			case "r":
				inRun = false
			}
		}
	}
	return out
}
