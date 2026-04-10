import os
import logging
from fastapi import FastAPI, HTTPException
from pydantic import BaseModel

logging.basicConfig(level=logging.INFO)
logger = logging.getLogger(__name__)

app = FastAPI(title="Docling Service")

# Lazy-load converter so startup is fast; first request takes longer.
_converter = None

def get_converter():
    global _converter
    if _converter is None:
        from docling.document_converter import DocumentConverter
        _converter = DocumentConverter()
    return _converter


# ── Request / Response models ─────────────────────────────────────────────────

class ProcessRequest(BaseModel):
    pdf_path: str


class BBox(BaseModel):
    l: float
    t: float
    r: float
    b: float


class Block(BaseModel):
    id: str
    index: int
    type: str          # title | heading | text | list_item | table | image | caption | footnote | formula | code
    content: str       # plain text for most; markdown for tables
    page: int
    bbox: BBox | None = None


class ProcessResponse(BaseModel):
    page_count: int
    word_count: int
    blocks: list[Block]


# ── Label mapping ─────────────────────────────────────────────────────────────

# Docling DocItemLabel values → our simplified type names
LABEL_MAP = {
    "title":          "title",
    "section_header": "heading",
    "text":           "text",
    "paragraph":      "text",
    "list_item":      "list_item",
    "table":          "table",
    "picture":        "image",
    "figure":         "image",
    "caption":        "caption",
    "footnote":       "footnote",
    "formula":        "formula",
    "code":           "code",
    "page_header":    "page_header",
    "page_footer":    "page_footer",
}

SKIP_TYPES = {"page_header", "page_footer"}


# ── Helpers ───────────────────────────────────────────────────────────────────

def _block_content(item) -> str:
    """Extract text content from a docling item."""
    label_str = _label_str(item)
    if label_str == "table":
        try:
            return item.export_to_markdown()
        except Exception:
            pass
    if hasattr(item, "text") and item.text:
        return item.text
    try:
        return item.export_to_markdown()
    except Exception:
        return ""


def _table_rows(item, page: int) -> "list[Block] | None":
    """Split a table item into one Block per row (header included in each).

    Returns None when row-level data is unavailable (fall back to whole-table block).
    """
    try:
        grid = item.data.grid  # list[list[TableCell]]
    except AttributeError:
        return None

    if not grid or len(grid) < 2:
        return None  # single-row table: keep as one block

    # Build header row text
    header_cells = [str(getattr(c, "text", "") or "") for c in grid[0]]
    header_md = "| " + " | ".join(header_cells) + " |"
    separator  = "| " + " | ".join(["---"] * len(header_cells)) + " |"

    # Table-level bbox as fallback when cell bboxes are missing
    table_page, table_bbox = _prov_info(item)
    used_page = page or table_page

    rows: list[Block] = []
    num_rows = len(grid)

    for row_idx, row_cells in enumerate(grid):
        cell_texts = [str(getattr(c, "text", "") or "") for c in row_cells]
        row_md = "| " + " | ".join(cell_texts) + " |"

        if row_idx == 0:
            content = header_md  # header row stands on its own
        else:
            content = header_md + "\n" + separator + "\n" + row_md

        # Try to compute row bbox from cell bboxes
        row_bbox: BBox | None = None
        for cell in row_cells:
            cb = getattr(cell, "bbox", None)
            if cb is None:
                continue
            try:
                if row_bbox is None:
                    row_bbox = BBox(l=float(cb.l), t=float(cb.t),
                                    r=float(cb.r), b=float(cb.b))
                else:
                    row_bbox = BBox(
                        l=min(row_bbox.l, float(cb.l)),
                        t=min(row_bbox.t, float(cb.t)),
                        r=max(row_bbox.r, float(cb.r)),
                        b=max(row_bbox.b, float(cb.b)),
                    )
            except Exception:
                continue

        # Approximate row bbox from table bbox if cells have no bbox
        if row_bbox is None and table_bbox is not None:
            row_height = (table_bbox.b - table_bbox.t) / num_rows
            row_bbox = BBox(
                l=table_bbox.l,
                t=table_bbox.t + row_idx * row_height,
                r=table_bbox.r,
                b=table_bbox.t + (row_idx + 1) * row_height,
            )

        rows.append(Block(
            id="",        # filled in by caller
            index=-1,     # filled in by caller
            type="table_row",
            content=content,
            page=used_page,
            bbox=row_bbox,
        ))

    return rows if rows else None


def _label_str(item) -> str:
    lbl = getattr(item, "label", None)
    if lbl is None:
        return "text"
    return lbl.value if hasattr(lbl, "value") else str(lbl).lower()


def _prov_info(item):
    """Return (page_no, BBox | None) from the first provenance entry."""
    prov_list = getattr(item, "prov", None) or []
    if not prov_list:
        return 0, None
    prov = prov_list[0]
    page = getattr(prov, "page_no", 0) or 0
    bbox_obj = getattr(prov, "bbox", None)
    if bbox_obj is not None:
        try:
            return page, BBox(
                l=float(bbox_obj.l),
                t=float(bbox_obj.t),
                r=float(bbox_obj.r),
                b=float(bbox_obj.b),
            )
        except Exception:
            pass
    return page, None


# ── Endpoints ─────────────────────────────────────────────────────────────────

@app.get("/health")
def health():
    return {"status": "ok"}


@app.post("/process", response_model=ProcessResponse)
def process_pdf(req: ProcessRequest):
    if not os.path.isfile(req.pdf_path):
        raise HTTPException(status_code=404, detail=f"File not found: {req.pdf_path}")

    logger.info("Processing: %s", req.pdf_path)
    try:
        converter = get_converter()
        result = converter.convert(req.pdf_path)
        doc = result.document
    except Exception as exc:
        logger.exception("Docling conversion failed")
        raise HTTPException(status_code=500, detail=str(exc))

    blocks: list[Block] = []
    idx = 0
    word_count = 0

    for item, _level in doc.iterate_items():
        label_str = _label_str(item)
        block_type = LABEL_MAP.get(label_str, "text")

        if block_type in SKIP_TYPES:
            continue

        page, bbox = _prov_info(item)

        # Tables: try to split into per-row blocks for precise bbox highlighting
        if block_type == "table":
            row_blocks = _table_rows(item, page)
            if row_blocks:
                for rb in row_blocks:
                    rb.id = f"b{idx}"
                    rb.index = idx
                    blocks.append(rb)
                    word_count += len(rb.content.split())
                    idx += 1
                continue  # skip whole-table fallback below

        content = _block_content(item).strip()
        if not content:
            continue

        blocks.append(Block(
            id=f"b{idx}",
            index=idx,
            type=block_type,
            content=content,
            page=page,
            bbox=bbox,
        ))
        word_count += len(content.split())
        idx += 1

    page_count = len(doc.pages) if doc.pages else 0

    logger.info("Done: %d blocks, %d pages, %d words", len(blocks), page_count, word_count)
    return ProcessResponse(page_count=page_count, word_count=word_count, blocks=blocks)
