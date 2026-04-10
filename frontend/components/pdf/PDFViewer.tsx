'use client';

import { useState, useEffect, useRef, useCallback } from 'react';
import type { PDFDocumentProxy } from 'pdfjs-dist';
import { Sparkles, Loader2, ZoomIn, ZoomOut } from 'lucide-react';
import { PDFPage, Highlight, HighlightRect, BBox } from './PDFPage';
import { useT } from '@/lib/I18nContext';

/** Get selected text in visual (top→left) order instead of DOM order.
 *  PDF text-layer spans are absolutely positioned so DOM order ≠ reading order. */
function getSelectionTextInVisualOrder(range: Range): string {
  const root = range.commonAncestorContainer;
  const rootEl =
    root.nodeType === Node.TEXT_NODE ? root.parentElement! : (root as Element);

  const walker = document.createTreeWalker(rootEl, NodeFilter.SHOW_TEXT);
  const items: { text: string; rect: DOMRect }[] = [];

  let node: Node | null;
  while ((node = walker.nextNode())) {
    if (!range.intersectsNode(node)) continue;
    const el = node.parentElement;
    if (!el) continue;
    const elRect = el.getBoundingClientRect();
    if (elRect.width === 0 && elRect.height === 0) continue;

    // Clip range to this node
    const nr = document.createRange();
    nr.selectNode(node);
    if (range.compareBoundaryPoints(Range.START_TO_START, nr) > 0) {
      nr.setStart(range.startContainer, range.startOffset);
    }
    if (range.compareBoundaryPoints(Range.END_TO_END, nr) < 0) {
      nr.setEnd(range.endContainer, range.endOffset);
    }
    const text = nr.toString();
    if (text) items.push({ text, rect: elRect });
  }

  // Sort top-to-bottom, then left-to-right (using half line-height as row tolerance)
  items.sort((a, b) => {
    const rowDiff = a.rect.top - b.rect.top;
    const tolerance = Math.max(a.rect.height, b.rect.height) * 0.5;
    if (Math.abs(rowDiff) > tolerance) return rowDiff;
    return a.rect.left - b.rect.left;
  });

  return items
    .map((i) => i.text)
    .join('')
    .trim();
}

// Worker must be set before any pdfjs call — run once on client
let workerConfigured = false;
async function getPdfjs() {
  const pdfjs = await import('pdfjs-dist');
  if (!workerConfigured) {
    pdfjs.GlobalWorkerOptions.workerSrc = '/pdf.worker.min.js';
    workerConfigured = true;
  }
  return pdfjs;
}

const HIGHLIGHT_COLORS = [
  { label: 'Yellow', value: 'rgba(253, 224, 71, 0.55)' },
  { label: 'Green', value: 'rgba(74, 222, 128, 0.5)' },
  { label: 'Blue', value: 'rgba(147, 197, 253, 0.55)' },
  { label: 'Pink', value: 'rgba(249, 168, 212, 0.55)' },
];

interface PopupState {
  visible: boolean;
  anchorX: number; // viewport x (center of selection)
  anchorY: number; // viewport y (top of selection)
  text: string;
}

interface PDFViewerProps {
  url: string;
  onExplain?: (text: string) => void;
  scrollToPage?: { page: number; key: number };
  citationHighlight?: { page: number; text: string; bbox?: BBox; key: number };
}

export function PDFViewer({
  url,
  onExplain,
  scrollToPage,
  citationHighlight,
}: PDFViewerProps) {
  const { t } = useT();
  const [pdfDoc, setPdfDoc] = useState<PDFDocumentProxy | null>(null);
  const [numPages, setNumPages] = useState(0);
  const [scale, setScale] = useState(1.4);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [highlights, setHighlights] = useState<Highlight[]>([]);
  const [flashPage, setFlashPage] = useState<number | null>(null);
  const scrollContainerRef = useRef<HTMLDivElement>(null);

  // Scroll to page when scrollToPage prop changes (key ensures same page re-triggers)
  useEffect(() => {
    if (!scrollToPage || loading) return;
    const el = document.getElementById(`pdf-page-${scrollToPage.page}`);
    if (el) {
      el.scrollIntoView({ behavior: 'smooth', block: 'start' });
      setFlashPage(scrollToPage.page);
      const t = setTimeout(() => setFlashPage(null), 1800);
      return () => clearTimeout(t);
    }
  }, [scrollToPage, loading]);
  const [popup, setPopup] = useState<PopupState>({
    visible: false,
    anchorX: 0,
    anchorY: 0,
    text: '',
  });

  // Load PDF
  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    setError('');

    getPdfjs()
      .then((pdfjs) => {
        return pdfjs.getDocument(url).promise;
      })
      .then((doc) => {
        if (cancelled) return;
        setPdfDoc(doc);
        setNumPages(doc.numPages);
        setLoading(false);
      })
      .catch((e) => {
        if (cancelled) return;
        setError(String(e));
        setLoading(false);
      });

    return () => {
      cancelled = true;
    };
  }, [url]);

  // Detect text selection → show popup
  useEffect(() => {
    const onMouseUp = () => {
      // Small delay so selection is settled
      setTimeout(() => {
        const sel = window.getSelection();
        if (!sel || sel.isCollapsed) {
          setPopup((p) => ({ ...p, visible: false }));
          return;
        }
        const range = sel.getRangeAt(0);
        // Get text in visual order (PDF spans may be out of DOM order)
        const text = getSelectionTextInVisualOrder(range);
        console.log('text', text);
        // Require at least 2 words before showing the popup
        if (text.split(/\s+/).filter(Boolean).length < 2) {
          setPopup((p) => ({ ...p, visible: false }));
          return;
        }
        const rect = range.getBoundingClientRect();
        setPopup({
          visible: true,
          anchorX: rect.left + rect.width / 2,
          anchorY: rect.top,
          text,
        });
      }, 10);
    };

    window.addEventListener('mouseup', onMouseUp);
    return () => window.removeEventListener('mouseup', onMouseUp);
  }, []);

  // Dismiss popup on click outside
  useEffect(() => {
    const onMouseDown = (e: MouseEvent) => {
      const target = e.target as HTMLElement;
      if (!target.closest('[data-selection-popup]')) {
        setPopup((p) => ({ ...p, visible: false }));
      }
    };
    window.addEventListener('mousedown', onMouseDown);
    return () => window.removeEventListener('mousedown', onMouseDown);
  }, []);

  const handleHighlight = useCallback(
    (color: string) => {
      const sel = window.getSelection();
      if (!sel || sel.isCollapsed) return;

      const range = sel.getRangeAt(0);
      const clientRects = Array.from(range.getClientRects()).filter(
        (r) => r.width > 0 && r.height > 0,
      );

      // Group rects by which pdf-page element they fall inside
      const byPage = new Map<number, HighlightRect[]>();

      for (const rect of clientRects) {
        // Find page element containing this rect
        let found = false;
        for (let p = 1; p <= numPages; p++) {
          const pageEl = document.getElementById(`pdf-page-${p}`);
          if (!pageEl) continue;
          const pageRect = pageEl.getBoundingClientRect();
          if (
            rect.top >= pageRect.top - 2 &&
            rect.bottom <= pageRect.bottom + 2
          ) {
            if (!byPage.has(p)) byPage.set(p, []);
            byPage.get(p)!.push({
              top: rect.top - pageRect.top,
              left: rect.left - pageRect.left,
              width: rect.width,
              height: rect.height,
            });
            found = true;
            break;
          }
          // rect straddles pages — assign to nearest
          if (
            !found &&
            rect.top < pageRect.bottom &&
            rect.bottom > pageRect.top
          ) {
            if (!byPage.has(p)) byPage.set(p, []);
            byPage.get(p)!.push({
              top: Math.max(0, rect.top - pageRect.top),
              left: rect.left - pageRect.left,
              width: rect.width,
              height: rect.height,
            });
            found = true;
            break;
          }
        }
      }

      const newHighlights: Highlight[] = [];
      for (const [pageNum, rects] of byPage) {
        newHighlights.push({
          id: `hl-${Date.now()}-${pageNum}`,
          pageNum,
          color,
          rects,
        });
      }

      setHighlights((prev) => [...prev, ...newHighlights]);
      sel.removeAllRanges();
      setPopup((p) => ({ ...p, visible: false }));
    },
    [numPages],
  );

  const handleExplain = useCallback(() => {
    if (popup.text && onExplain) {
      onExplain(t.chat.explainPrompt(popup.text));
    }
    window.getSelection()?.removeAllRanges();
    setPopup((p) => ({ ...p, visible: false }));
  }, [popup.text, onExplain, t]);

  if (loading) {
    return (
      <div className='flex items-center justify-center h-full bg-gray-700 text-white'>
        <div className='text-center'>
          <Loader2 className='w-8 h-8 animate-spin mx-auto mb-2 text-violet-300' />
          <p className='text-sm text-gray-300'>{t.pdf.loading}</p>
        </div>
      </div>
    );
  }

  if (error) {
    return (
      <div className='flex items-center justify-center h-full bg-gray-700 text-white'>
        <p className='text-sm text-red-300'>
          {t.pdf.loadFailed}: {error}
        </p>
      </div>
    );
  }

  return (
    <div className='flex flex-col h-full'>
      {/* Toolbar */}
      <div className='flex items-center justify-between px-3 py-1.5 bg-gray-800 border-b border-gray-700 shrink-0'>
        <span className='text-xs text-gray-400'>{t.pdf.pages(numPages)}</span>
        <div className='flex items-center gap-2'>
          <button
            onClick={() =>
              setScale((s) => Math.max(0.6, +(s - 0.2).toFixed(1)))
            }
            className='p-1 rounded text-gray-400 hover:text-white hover:bg-gray-700 transition-colors'
          >
            <ZoomOut className='w-4 h-4' />
          </button>
          <span className='text-xs text-gray-400 w-10 text-center'>
            {Math.round(scale * 100)}%
          </span>
          <button
            onClick={() => setScale((s) => Math.min(3, +(s + 0.2).toFixed(1)))}
            className='p-1 rounded text-gray-400 hover:text-white hover:bg-gray-700 transition-colors'
          >
            <ZoomIn className='w-4 h-4' />
          </button>
        </div>
      </div>

      {/* Pages scroll area */}
      <div
        ref={scrollContainerRef}
        className='flex-1 overflow-y-auto bg-gray-600 py-4'
      >
        <div className='flex flex-col items-center gap-4'>
          {pdfDoc &&
            Array.from({ length: numPages }, (_, i) => i + 1).map((pageNum) => (
              <PDFPage
                key={pageNum}
                pdfDoc={pdfDoc}
                pageNum={pageNum}
                scale={scale}
                highlights={highlights.filter((h) => h.pageNum === pageNum)}
                flashing={flashPage === pageNum}
                searchHighlight={
                  citationHighlight?.page === pageNum
                    ? {
                        text: citationHighlight.text,
                        bbox: citationHighlight.bbox,
                        key: citationHighlight.key,
                      }
                    : undefined
                }
              />
            ))}
        </div>
      </div>

      {/* Selection popup — fixed in viewport */}
      {popup.visible && (
        <div
          data-selection-popup
          style={{
            position: 'fixed',
            left: popup.anchorX,
            top: popup.anchorY,
            transform: 'translate(-50%, calc(-100% - 10px))',
            zIndex: 9999,
          }}
        >
          {/* Arrow */}
          <div
            style={{
              position: 'absolute',
              bottom: -4,
              left: '50%',
              transform: 'translateX(-50%) rotate(45deg)',
              width: 8,
              height: 8,
              background: '#1e1b4b',
            }}
          />
          <div className='bg-indigo-950 text-white rounded-xl shadow-2xl px-3 py-2 flex items-center gap-3 border border-indigo-700/50'>
            {/* Color options */}
            <div className='flex items-center gap-1.5'>
              {HIGHLIGHT_COLORS.map((c) => (
                <button
                  key={c.label}
                  title={c.label}
                  onClick={() => handleHighlight(c.value)}
                  className='w-5 h-5 rounded-full border-2 border-white/20 hover:scale-125 hover:border-white/60 transition-all'
                  style={{ backgroundColor: c.value }}
                />
              ))}
            </div>

            <div className='w-px h-4 bg-white/20 shrink-0' />

            {/* Explain button */}
            <button
              onClick={handleExplain}
              className='flex items-center gap-1.5 text-xs font-medium text-violet-300 hover:text-white transition-colors whitespace-nowrap'
            >
              <Sparkles className='w-3.5 h-3.5' />
              {t.chat.explain}
            </button>
          </div>
        </div>
      )}
    </div>
  );
}
