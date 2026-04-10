"use client";

import { useState, useEffect, useCallback } from "react";
import { BookOpen, FileText, GraduationCap, Scale, Building2, CheckCircle, XCircle, Loader2, Trash2 } from "lucide-react";
import { DropZone } from "@/components/upload/DropZone";
import { Document } from "@/lib/types";
import { documentsApi } from "@/lib/api";
import { formatFileSize, formatDate, getFileIcon } from "@/lib/utils";
import { useRouter } from "next/navigation";
import { useT } from "@/lib/I18nContext";
import { PricingModal } from "@/components/subscription/PricingModal";

const DOC_TYPE_ICONS = [BookOpen, FileText, Scale, GraduationCap, Building2];
const DOC_TYPE_COLORS = [
  "text-blue-500 bg-blue-50",
  "text-violet-500 bg-violet-50",
  "text-green-500 bg-green-50",
  "text-amber-500 bg-amber-50",
  "text-rose-500 bg-rose-50",
];

export default function HomePage() {
  const router = useRouter();
  const { t } = useT();
  const [documents, setDocuments] = useState<Document[]>([]);
  const [loading, setLoading] = useState(true);
  const [pricingOpen, setPricingOpen] = useState(false);
  const [limitMsg, setLimitMsg] = useState<string | undefined>();

  const openPricing = (msg?: string) => { setLimitMsg(msg); setPricingOpen(true); };

  const loadDocuments = useCallback(async () => {
    try {
      const docs = await documentsApi.list();
      setDocuments(docs);
    } catch {
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    loadDocuments();
  }, [loadDocuments]);

  useEffect(() => {
    const hasProcessing = documents.some((d) => d.status === "processing");
    if (!hasProcessing) return;
    const interval = setInterval(loadDocuments, 3000);
    return () => clearInterval(interval);
  }, [documents, loadDocuments]);

  const handleUploadSuccess = (doc: Document) => {
    setDocuments((prev) => [doc, ...prev]);
  };

  const handleUploadError = (err: string) => {
    if (err.includes('limit') || err.includes('Upgrade') || err.includes('giới hạn')) {
      openPricing(err);
    }
  };

  const handleDelete = async (e: React.MouseEvent, id: string) => {
    e.stopPropagation();
    if (!confirm(t.home.deleteConfirm)) return;
    await documentsApi.delete(id);
    setDocuments((prev) => prev.filter((d) => d.id !== id));
  };

  return (
    <>
    {pricingOpen && <PricingModal onClose={() => setPricingOpen(false)} limitMessage={limitMsg} />}
    <div className="h-full overflow-y-auto bg-gray-50">
      <div className="max-w-4xl mx-auto px-8 py-10">
        {/* Hero */}
        <div className="text-center mb-8">
          <h1 className="text-3xl font-bold text-gray-900 mb-2">{t.home.hero}</h1>
          <p className="text-gray-500 text-sm">{t.home.heroSub}</p>
          <div className="flex flex-wrap justify-center gap-2 mt-4">
            {t.home.docTypes.map((label, i) => {
              const Icon = DOC_TYPE_ICONS[i];
              return (
                <span key={label} className={`flex items-center gap-1.5 px-3 py-1 rounded-full text-xs font-medium ${DOC_TYPE_COLORS[i]}`}>
                  <Icon className="w-3.5 h-3.5" />{label}
                </span>
              );
            })}
          </div>
        </div>

        {/* Upload */}
        <DropZone onUploadSuccess={handleUploadSuccess} onUploadError={handleUploadError} />

        {/* Documents */}
        <div className="mt-8">
          <h2 className="text-sm font-semibold text-gray-700 mb-3">
            {t.home.yourDocs}{" "}
            {documents.length > 0 && (
              <span className="text-gray-400 font-normal">({documents.length})</span>
            )}
          </h2>

          {loading ? (
            <div className="flex items-center justify-center py-12 text-gray-400">
              <Loader2 className="w-5 h-5 animate-spin" />
            </div>
          ) : documents.length === 0 ? (
            <div className="text-center py-12 text-gray-400">
              <FileText className="w-10 h-10 mx-auto mb-2 opacity-30" />
              <p className="text-sm">{t.home.noDocs}</p>
            </div>
          ) : (
            <div className="space-y-2">
              {documents.map((doc) => (
                <div
                  key={doc.id}
                  onClick={() => doc.status === "ready" && router.push(`/documents/${doc.id}`)}
                  className={`flex items-center gap-4 bg-white border border-gray-200 rounded-xl px-4 py-3 transition-all ${
                    doc.status === "ready" ? "cursor-pointer hover:border-violet-300 hover:shadow-sm" : ""
                  }`}
                >
                  <span className="text-2xl shrink-0">{getFileIcon(doc.file_type)}</span>

                  <div className="flex-1 min-w-0">
                    <p className="text-sm font-medium text-gray-800 truncate">{doc.original_name}</p>
                    <div className="flex items-center gap-3 mt-0.5 text-xs text-gray-400">
                      <span>{formatFileSize(doc.file_size)}</span>
                      {doc.page_count > 0 && <span>{doc.page_count} {t.home.pages}</span>}
                      <span>{formatDate(doc.created_at)}</span>
                    </div>
                  </div>

                  <div className="flex items-center gap-2 shrink-0">
                    {doc.status === "processing" && (
                      <span className="flex items-center gap-1 text-xs text-amber-600">
                        <Loader2 className="w-3.5 h-3.5 animate-spin" /> {t.home.processing}
                      </span>
                    )}
                    {doc.status === "ready" && (
                      <span className="flex items-center gap-1 text-xs text-green-600">
                        <CheckCircle className="w-3.5 h-3.5" /> {t.home.ready}
                      </span>
                    )}
                    {doc.status === "error" && (
                      <span className="flex items-center gap-1 text-xs text-red-500">
                        <XCircle className="w-3.5 h-3.5" /> {t.home.error}
                      </span>
                    )}
                    <button
                      onClick={(e) => handleDelete(e, doc.id)}
                      className="p-1.5 rounded-lg text-gray-300 hover:text-red-400 hover:bg-red-50 transition-colors"
                    >
                      <Trash2 className="w-4 h-4" />
                    </button>
                  </div>
                </div>
              ))}
            </div>
          )}
        </div>
      </div>
    </div>
    </>
  );
}
