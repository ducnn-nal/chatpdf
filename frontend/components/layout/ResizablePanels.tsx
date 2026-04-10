"use client";

import { Fragment, useRef, useState, useEffect } from "react";

export interface PanelConfig {
  id: string;
  children: React.ReactNode;
  defaultWidth: number;
  minWidth: number;
}

export function ResizablePanels({ panels }: { readonly panels: PanelConfig[] }) {
  const [widths, setWidths] = useState(panels.map((p) => p.defaultWidth));
  const [isDragging, setIsDragging] = useState(false);
  const dragRef = useRef<{ index: number; startX: number; startWidths: number[] } | null>(null);

  useEffect(() => {
    const onMove = (e: MouseEvent) => {
      if (dragRef.current === null) return;
      const { index, startX, startWidths } = dragRef.current;
      const delta = e.clientX - startX;
      const newLeft = startWidths[index] + delta;
      if (newLeft < panels[index].minWidth) return;
      const rightIsLast = index + 1 === panels.length - 1;
      if (rightIsLast) {
        setWidths((prev) => { const n = [...prev]; n[index] = newLeft; return n; });
      } else {
        const newRight = startWidths[index + 1] - delta;
        if (newRight < panels[index + 1].minWidth) return;
        setWidths((prev) => { const n = [...prev]; n[index] = newLeft; n[index + 1] = newRight; return n; });
      }
    };
    const onUp = () => {
      if (dragRef.current === null) return;
      dragRef.current = null;
      setIsDragging(false);
      document.body.style.cursor = "";
      document.body.style.userSelect = "";
    };
    globalThis.addEventListener("mousemove", onMove);
    globalThis.addEventListener("mouseup", onUp);
    return () => {
      globalThis.removeEventListener("mousemove", onMove);
      globalThis.removeEventListener("mouseup", onUp);
    };
  }, [panels]);

  return (
    <div className="flex w-full h-full overflow-hidden relative">
      {/* Transparent overlay during drag — prevents iframes from stealing mouse events */}
      {isDragging && (
        <div className="fixed inset-0 z-50 cursor-col-resize" />
      )}

      {panels.map((panel, i) => {
        const isLast = i === panels.length - 1;
        return (
          <Fragment key={panel.id}>
            <div
              className="h-full overflow-hidden"
              style={
                isLast
                  ? { flex: 1, minWidth: panel.minWidth }
                  : { width: widths[i], minWidth: panel.minWidth, flexShrink: 0 }
              }
            >
              {panel.children}
            </div>

            {isLast ? null : (
              <button
                type="button"
                aria-label="Resize panel"
                onMouseDown={(e) => {
                  e.preventDefault();
                  dragRef.current = { index: i, startX: e.clientX, startWidths: [...widths] };
                  setIsDragging(true);
                  document.body.style.cursor = "col-resize";
                  document.body.style.userSelect = "none";
                }}
                className="w-1 shrink-0 h-full bg-gray-200 hover:bg-violet-400 active:bg-violet-500 cursor-col-resize transition-colors p-0 border-0 outline-none"
              />
            )}
          </Fragment>
        );
      })}
    </div>
  );
}
