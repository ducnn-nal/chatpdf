"use client";

import { useEffect, useRef, useState } from "react";
import type { PDFDocumentProxy } from "pdfjs-dist";

export interface HighlightRect {
  top: number;
  left: number;
  width: number;
  height: number;
}

export interface Highlight {
  id: string;
  pageNum: number;
  color: string;
  rects: HighlightRect[];
}

export interface BBox {
  l: number;
  t: number;
  r: number;
  b: number;
}

export interface SearchHighlight {
  text: string;
  key: number;
  /** Docling bounding box in PDF coordinate space (origin bottom-left, PDF points).
   *  When present, bbox is used instead of text search for precise highlighting. */
  bbox?: BBox;
}

interface PDFPageProps {
  readonly pdfDoc: PDFDocumentProxy;
  readonly pageNum: number;
  readonly scale: number;
  readonly highlights: Highlight[];
  readonly flashing?: boolean;
  readonly searchHighlight?: SearchHighlight;
}

interface MatchResult {
  rects: HighlightRect[];
  firstSpan: HTMLElement | null;
  lastSpan: HTMLElement | null;
}

/** Find text in the rendered text layer, return rects + first/last span for Selection API */
function findTextInLayer(
  textLayer: HTMLDivElement,
  pageEl: HTMLElement,
  searchText: string,
): MatchResult {
  const spans = Array.from(textLayer.querySelectorAll("span")) as HTMLElement[];
  if (!spans.length) return { rects: [], firstSpan: null, lastSpan: null };

  const parts: { el: HTMLElement; start: number; end: number }[] = [];
  let full = "";
  for (const span of spans) {
    const t = span.textContent ?? "";
    parts.push({ el: span, start: full.length, end: full.length + t.length });
    full += t;
  }

  const normalize = (s: string) => s.replace(/[\s\u00A0]+/g, " ").toLowerCase().trim();
  const normFull = normalize(full);

  let matchStart = -1;
  let matchLen = 0;
  const candidates = [200, 120, 80, 50, 30].map((n) => normalize(searchText.slice(0, n)));
  for (const needle of candidates) {
    if (!needle) continue;
    const idx = normFull.indexOf(needle);
    if (idx !== -1) {
      matchStart = idx;
      matchLen = needle.length;
      break;
    }
  }
  if (matchStart === -1) return { rects: [], firstSpan: null, lastSpan: null };

  const matchEnd = matchStart + matchLen;
  const pageRect = pageEl.getBoundingClientRect();

  const rects: HighlightRect[] = [];
  let firstSpan: HTMLElement | null = null;
  let lastSpan: HTMLElement | null = null;

  for (const { el, start, end } of parts) {
    if (end > matchStart && start < matchEnd) {
      const r = el.getBoundingClientRect();
      if (r.width > 0 && r.height > 0) {
        rects.push({
          top: r.top - pageRect.top,
          left: r.left - pageRect.left,
          width: r.width,
          height: r.height,
        });
        if (!firstSpan) firstSpan = el;
        lastSpan = el;
      }
    }
  }
  return { rects, firstSpan, lastSpan };
}

/** Select text in the browser using the Selection API across matched spans */
function selectSpans(firstSpan: HTMLElement, lastSpan: HTMLElement) {
  const sel = window.getSelection();
  if (!sel) return;
  sel.removeAllRanges();
  const range = document.createRange();
  range.setStart(firstSpan, 0);
  range.setEnd(lastSpan, lastSpan.childNodes.length || 1);
  sel.addRange(range);
}

export function PDFPage({
  pdfDoc,
  pageNum,
  scale,
  highlights,
  flashing,
  searchHighlight,
}: PDFPageProps) {
  const canvasRef = useRef<HTMLCanvasElement>(null);
  const textLayerRef = useRef<HTMLDivElement>(null);
  const renderTaskRef = useRef<{ cancel: () => void } | null>(null);
  // Store the latest viewport so the bbox-highlight effect can use it
  const viewportRef = useRef<import('pdfjs-dist').PageViewport | null>(null);
  const [textLayerVersion, setTextLayerVersion] = useState(0);
  const [searchRects, setSearchRects] = useState<HighlightRect[]>([]);

  // Render canvas + text layer
  useEffect(() => {
    let cancelled = false;

    async function render() {
      const page = await pdfDoc.getPage(pageNum);
      if (cancelled) return;

      const viewport = page.getViewport({ scale });
      viewportRef.current = viewport;
      const canvas = canvasRef.current;
      const textLayer = textLayerRef.current;
      if (!canvas || !textLayer) return;

      canvas.width = viewport.width;
      canvas.height = viewport.height;

      const ctx = canvas.getContext("2d");
      if (!ctx) return;

      const renderTask = page.render({ canvasContext: ctx, viewport });
      renderTaskRef.current = renderTask;
      try {
        await renderTask.promise;
      } catch {
        return;
      }
      if (cancelled) return;

      textLayer.innerHTML = "";
      textLayer.style.width = `${viewport.width}px`;
      textLayer.style.height = `${viewport.height}px`;

      const textContent = await page.getTextContent();
      if (cancelled) return;

      const pdfjs = await import("pdfjs-dist");
      if (cancelled) return;

      const textRenderTask = pdfjs.renderTextLayer({
        textContentSource: textContent,
        container: textLayer,
        viewport,
        textDivs: [],
      });
      try {
        await textRenderTask.promise;
      } catch {
        // ignore cancel
      }

      if (!cancelled) {
        setTextLayerVersion((v) => v + 1);
      }
    }

    render();

    return () => {
      cancelled = true;
      if (renderTaskRef.current) {
        try { renderTaskRef.current.cancel(); } catch { /* ignore */ }
      }
    };
  }, [pdfDoc, pageNum, scale]);

  // Highlight whenever searchHighlight or the text layer changes.
  // Priority: use bbox (exact PDF coordinates) when available; fall back to text search.
  useEffect(() => {
    if (!searchHighlight) {
      setSearchRects([]);
      return;
    }

    // ── bbox path ─────────────────────────────────────────────────────────────
    if (searchHighlight.bbox) {
      const vp = viewportRef.current;
      if (!vp) return;

      const { l, t, r, b } = searchHighlight.bbox;
      // convertToViewportRectangle: input is [x1, y1, x2, y2] in PDF user-space
      // (origin bottom-left). Returns [vx1, vy1, vx2, vy2] in viewport space.
      const [vx1, vy1, vx2, vy2] = vp.convertToViewportRectangle([l, b, r, t]);
      const rect: HighlightRect = {
        top:    Math.min(vy1, vy2),
        left:   Math.min(vx1, vx2),
        width:  Math.abs(vx2 - vx1),
        height: Math.abs(vy2 - vy1),
      };
      setSearchRects([rect]);

      const timer = setTimeout(() => setSearchRects([]), 3500);
      return () => clearTimeout(timer);
    }

    // ── text search path ───────────────────────────────────────────────────────
    if (!searchHighlight.text || !textLayerRef.current || !canvasRef.current?.parentElement) {
      setSearchRects([]);
      return;
    }
    const { rects, firstSpan, lastSpan } = findTextInLayer(
      textLayerRef.current,
      canvasRef.current.parentElement,
      searchHighlight.text,
    );
    setSearchRects(rects);

    if (firstSpan && lastSpan) {
      selectSpans(firstSpan, lastSpan);
    }

    const t = setTimeout(() => {
      setSearchRects([]);
      window.getSelection()?.removeAllRanges();
    }, 3500);
    return () => {
      clearTimeout(t);
      window.getSelection()?.removeAllRanges();
    };
  }, [searchHighlight, textLayerVersion]);

  return (
    <div
      id={`pdf-page-${pageNum}`}
      className="relative shadow-lg bg-white mx-auto"
      style={{
        display: "inline-block",
        outline: flashing ? "3px solid #7c3aed" : "none",
        outlineOffset: 2,
        transition: "outline 0.3s ease",
      }}
    >
      <canvas ref={canvasRef} className="block" />

      {/* Manual highlight layer */}
      <div className="absolute inset-0 pointer-events-none" style={{ zIndex: 10 }}>
        {highlights.map((h) =>
          h.rects.map((r, ri) => (
            <div
              key={`${h.id}-${ri}`}
              style={{
                position: "absolute",
                top: r.top,
                left: r.left,
                width: r.width,
                height: r.height,
                backgroundColor: h.color,
              }}
            />
          ))
        )}
      </div>

      {/* Citation search highlight layer — animated orange glow */}
      <div className="absolute inset-0 pointer-events-none" style={{ zIndex: 11 }}>
        {searchRects.map((r, i) => (
          <div
            key={i}
            style={{
              position: "absolute",
              top: r.top - 2,
              left: r.left - 1,
              width: r.width + 2,
              height: r.height + 4,
              backgroundColor: "rgba(251, 146, 60, 0.45)",
              borderRadius: 2,
              boxShadow: "0 0 0 2px rgba(251, 146, 60, 0.7)",
              animation: "citation-pulse 0.6s ease-out",
            }}
          />
        ))}
      </div>

      {/* Text layer — topmost, transparent for selection */}
      <div ref={textLayerRef} className="pdfTextLayer" />
    </div>
  );
}
