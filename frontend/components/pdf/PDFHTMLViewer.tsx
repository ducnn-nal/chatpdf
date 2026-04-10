'use client';

import { useState, useEffect, useRef, useCallback } from 'react';
import { Sparkles, Loader2 } from 'lucide-react';
import { useT } from '@/lib/I18nContext';
import { authHeaders } from '@/lib/api';

const API_BASE = process.env.NEXT_PUBLIC_API_URL || 'http://localhost:8080';

const HIGHLIGHT_COLORS = [
  { label: 'Yellow', value: 'rgba(253, 224, 71, 0.8)' },
  { label: 'Green', value: 'rgba(74, 222, 128, 0.7)' },
  { label: 'Blue', value: 'rgba(147, 197, 253, 0.8)' },
  { label: 'Pink', value: 'rgba(249, 168, 212, 0.8)' },
];

interface PopupState {
  visible: boolean;
  x: number;
  y: number;
  text: string;
}

interface PDFHTMLViewerProps {
  documentId: string;
  onExplain?: (text: string) => void;
  scrollToPage?: { page: number; key: number };
  citationHighlight?: { page: number; text: string; key: number };
}

/** Find text in a document and wrap it in a <mark> element with the given class. */
function highlightTextInDoc(
  doc: Document,
  searchText: string,
  className: string,
): HTMLElement | null {
  const normalize = (s: string) =>
    s
      .replace(/[\s\u00A0]+/g, ' ')
      .toLowerCase()
      .trim();
  const needle = normalize(searchText.slice(0, 200));
  if (!needle) return null;

  // Collect all text nodes and their positions in a concatenated string
  const walker = doc.createTreeWalker(doc.body, NodeFilter.SHOW_TEXT);
  const nodes: { node: Text; start: number }[] = [];
  let accumulated = '';
  let node: Node | null;

  while ((node = walker.nextNode())) {
    const text = node.textContent ?? '';
    nodes.push({ node: node as Text, start: accumulated.length });
    accumulated += text;
  }

  const idx = normalize(accumulated).indexOf(needle);
  if (idx === -1) return null;
  const end = idx + needle.length;

  let startNode: Text | null = null;
  let startOffset = 0;
  let endNode: Text | null = null;
  let endOffset = 0;

  for (const { node, start } of nodes) {
    const nodeEnd = start + (node.textContent?.length ?? 0);
    if (!startNode && nodeEnd > idx) {
      startNode = node;
      startOffset = idx - start;
    }
    if (!endNode && nodeEnd >= end) {
      endNode = node;
      endOffset = end - start;
      break;
    }
  }

  if (!startNode || !endNode) return null;

  const range = doc.createRange();
  range.setStart(startNode, Math.max(0, startOffset));
  range.setEnd(endNode, Math.min(endNode.length, endOffset));

  const mark = doc.createElement('mark');
  mark.className = className;
  try {
    range.surroundContents(mark);
  } catch {
    const frag = range.extractContents();
    mark.appendChild(frag);
    range.insertNode(mark);
  }
  mark.scrollIntoView({ behavior: 'smooth', block: 'center' });
  return mark;
}

/** Remove a mark element, replacing it with its children. */
function removeMark(mark: HTMLElement) {
  if (mark.parentNode) {
    mark.replaceWith(...Array.from(mark.childNodes));
  }
}

export function PDFHTMLViewer({
  documentId,
  onExplain,
  scrollToPage,
  citationHighlight,
}: PDFHTMLViewerProps) {
  const { t } = useT();
  const iframeRef = useRef<HTMLIFrameElement>(null);
  const containerRef = useRef<HTMLDivElement>(null);
  const naturalWidthRef = useRef(0);
  const [srcDoc, setSrcDoc] = useState('');
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [iframeReady, setIframeReady] = useState(false);
  const [popup, setPopup] = useState<PopupState>({
    visible: false,
    x: 0,
    y: 0,
    text: '',
  });
  const citationMarkRef = useRef<HTMLElement | null>(null);

  // Load HTML from backend
  useEffect(() => {
    setLoading(true);
    setError('');
    setIframeReady(false);
    fetch(`${API_BASE}/api/documents/${documentId}/html`, {
      headers: authHeaders(),
    })
      .then((r) => {
        if (!r.ok) throw new Error(`HTTP ${r.status}`);
        return r.text();
      })
      .then((html) => {
        setSrcDoc(html);
        setLoading(false);
      })
      .catch((e) => {
        setError(String(e));
        setLoading(false);
      });
  }, [documentId]);

  // Wire up iframe events after it loads
  const handleIframeLoad = useCallback(() => {
    const iframe = iframeRef.current;
    if (!iframe?.contentWindow || !iframe.contentDocument) return;

    const iwin = iframe.contentWindow;
    const idoc = iframe.contentDocument;

    // Inject overrides + citation highlight CSS + page divider styles
    const style = idoc.createElement('style');
    style.textContent = `
      html, body { margin: 0 !important; padding: 0 !important; background: #f3f4f6 !important; background-image: none !important; }
      * { background-image: none !important; word-wrap: break-word !important; overflow-wrap: break-word !important; white-space: normal !important; }
      body > div { overflow: visible !important; margin: 0 auto !important; }
      img { max-width: 100% !important; height: auto !important; }
      .citation-hl {
        background: rgba(251, 146, 60, 0.55) !important;
        border-radius: 2px;
        animation: cpulse 0.6s ease-out;
      }
      @keyframes cpulse {
        from { background: rgba(251, 146, 60, 0.9); }
        to   { background: rgba(251, 146, 60, 0.55); }
      }
      .pdf-page-divider {
        display: flex;
        align-items: center;
        gap: 10px;
        margin: 24px 0 8px;
        user-select: none;
        pointer-events: none;
      }
      .pdf-page-divider::before,
      .pdf-page-divider::after {
        content: '';
        flex: 1;
        height: 1px;
        background: #d1d5db;
      }
      .pdf-page-divider span {
        font-size: 11px;
        font-family: sans-serif;
        color: #9ca3af;
        white-space: nowrap;
        padding: 2px 10px;
        border: 1px solid #e5e7eb;
        border-radius: 999px;
        background: #f9fafb;
      }
    `;
    idoc.head.appendChild(style);

    // Insert visible page dividers before each <a name="N"> anchor (skip page 1)
    const anchors = Array.from(
      idoc.querySelectorAll<HTMLAnchorElement>('a[name]'),
    );
    for (const anchor of anchors) {
      const pageNum = parseInt(anchor.getAttribute('name') ?? '0', 10);
      if (isNaN(pageNum) || pageNum < 2) continue;
      const divider = idoc.createElement('div');
      divider.className = 'pdf-page-divider';
      divider.innerHTML = `<span>Page ${pageNum}</span>`;
      anchor.parentNode?.insertBefore(divider, anchor);
    }

    // Selection → popup
    const onMouseUp = () => {
      setTimeout(() => {
        const sel = iwin.getSelection();
        if (!sel || sel.isCollapsed) {
          setPopup((p) => ({ ...p, visible: false }));
          return;
        }
        const text = sel.toString().trim();
        if (text.split(/\s+/).filter(Boolean).length < 2) {
          setPopup((p) => ({ ...p, visible: false }));
          return;
        }
        const range = sel.getRangeAt(0);
        const rect = range.getBoundingClientRect();
        const iframeRect = iframe.getBoundingClientRect();
        setPopup({
          visible: true,
          x: iframeRect.left + rect.left + rect.width / 2,
          y: iframeRect.top + rect.top,
          text,
        });
      }, 10);
    };

    // Click inside iframe always closes popup (popup is in parent)
    const onMouseDown = () => setPopup((p) => ({ ...p, visible: false }));

    // Intercept anchor clicks — scroll for in-page links, open new tab for external
    const onAnchorClick = (e: MouseEvent) => {
      const a = (e.target as HTMLElement).closest('a');
      if (!a) return;
      const href = a.getAttribute('href') ?? '';
      e.preventDefault();
      if (href.startsWith('#')) {
        const anchor = href.slice(1); // e.g. "3"
        const target =
          idoc.getElementById(anchor) ?? idoc.querySelector(`[name="${anchor}"]`);
        target?.scrollIntoView({ behavior: 'smooth', block: 'start' });
      } else if (href) {
        window.open(href, '_blank', 'noopener,noreferrer');
      }
    };

    iwin.addEventListener('mouseup', onMouseUp);
    iwin.addEventListener('mousedown', onMouseDown);
    idoc.addEventListener('click', onAnchorClick);
    setIframeReady(true);
  }, []);

  // Responsive scaling: scale iframe body to fit container width on resize
  useEffect(() => {
    if (!iframeReady) return;
    const iframe = iframeRef.current;
    const container = containerRef.current;
    if (!iframe?.contentDocument || !container) return;
    const idoc = iframe.contentDocument;

    // Measure natural content width once — use first page div to avoid img overflow skewing scrollWidth
    if (!naturalWidthRef.current) {
      const firstPageDiv = idoc.body.querySelector<HTMLElement>('div');
      naturalWidthRef.current =
        (firstPageDiv
          ? Number.parseInt(firstPageDiv.style.width || '0') ||
            firstPageDiv.offsetWidth
          : 0) ||
        idoc.body.scrollWidth ||
        800;
    }
    const naturalWidth = naturalWidthRef.current;

    const applyScale = () => {
      const containerWidth = container.clientWidth;
      if (!containerWidth || !naturalWidth) return;
      const scale = containerWidth / naturalWidth;
      idoc.body.style.transformOrigin = 'top left';
      idoc.body.style.transform = `scale(${scale})`;
      idoc.body.style.width = `${naturalWidth}px`;
    };

    applyScale();
    const ro = new ResizeObserver(applyScale);
    ro.observe(container);
    return () => ro.disconnect();
  }, [iframeReady]);

  // Dismiss popup on click in parent (outside popup)
  useEffect(() => {
    const onMouseDown = (e: MouseEvent) => {
      if (!(e.target as HTMLElement).closest('[data-selection-popup]')) {
        setPopup((p) => ({ ...p, visible: false }));
      }
    };
    window.addEventListener('mousedown', onMouseDown);
    return () => window.removeEventListener('mousedown', onMouseDown);
  }, []);

  // Scroll to page — pdftohtml uses <a name="N"> anchors for each page
  useEffect(() => {
    if (!scrollToPage || !iframeReady) return;
    const idoc = iframeRef.current?.contentDocument;
    if (!idoc) return;
    const anchor =
      idoc.querySelector(`a[name="${scrollToPage.page}"]`) ??
      idoc.getElementById(`page${scrollToPage.page}`) ??
      idoc.getElementById(`pf${scrollToPage.page}`);
    anchor?.scrollIntoView({ behavior: 'smooth', block: 'start' });
  }, [scrollToPage, iframeReady]);

  // Citation highlight
  useEffect(() => {
    if (!citationHighlight || !iframeReady) return;
    const idoc = iframeRef.current?.contentDocument;
    if (!idoc) return;

    // Remove previous mark
    if (citationMarkRef.current) {
      removeMark(citationMarkRef.current);
      citationMarkRef.current = null;
    }

    // Scroll to page first
    const pageAnchor =
      idoc.querySelector(`a[name="${citationHighlight.page}"]`) ??
      idoc.getElementById(`page${citationHighlight.page}`) ??
      idoc.getElementById(`pf${citationHighlight.page}`);
    pageAnchor?.scrollIntoView({ behavior: 'smooth', block: 'start' });

    // Highlight text
    const mark = highlightTextInDoc(
      idoc,
      citationHighlight.text,
      'citation-hl',
    );
    citationMarkRef.current = mark;

    const timer = setTimeout(() => {
      if (citationMarkRef.current) {
        removeMark(citationMarkRef.current);
        citationMarkRef.current = null;
      }
    }, 3500);

    return () => {
      clearTimeout(timer);
      if (citationMarkRef.current) {
        removeMark(citationMarkRef.current);
        citationMarkRef.current = null;
      }
    };
  }, [citationHighlight, iframeReady]);

  const handleHighlight = useCallback((color: string) => {
    const iframe = iframeRef.current;
    if (!iframe?.contentWindow || !iframe.contentDocument) return;
    const sel = iframe.contentWindow.getSelection();
    if (!sel || sel.isCollapsed) return;

    const range = sel.getRangeAt(0);
    const mark = iframe.contentDocument.createElement('mark');
    mark.style.backgroundColor = color;
    mark.style.borderRadius = '2px';
    try {
      range.surroundContents(mark);
    } catch {
      const frag = range.extractContents();
      mark.appendChild(frag);
      range.insertNode(mark);
    }
    sel.removeAllRanges();
    setPopup((p) => ({ ...p, visible: false }));
  }, []);

  const handleExplain = useCallback(() => {
    if (popup.text && onExplain) {
      onExplain(t.chat.explainPrompt(popup.text));
    }
    iframeRef.current?.contentWindow?.getSelection()?.removeAllRanges();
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
    <div
      ref={containerRef}
      className='flex flex-col h-full relative overflow-hidden'
    >
      <iframe
        ref={iframeRef}
        srcDoc={srcDoc}
        onLoad={handleIframeLoad}
        className='flex-1 w-full border-0'
        sandbox='allow-same-origin allow-scripts'
        title='PDF Viewer'
      />

      {/* Selection popup — fixed in viewport */}
      {popup.visible && (
        <div
          data-selection-popup
          style={{
            position: 'fixed',
            left: popup.x,
            top: popup.y,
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
