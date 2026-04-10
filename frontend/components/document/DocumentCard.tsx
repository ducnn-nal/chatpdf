"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { Trash2, MessageSquare, Clock, CheckCircle, XCircle, Loader2 } from "lucide-react";
import { Document } from "@/lib/types";
import { documentsApi } from "@/lib/api";
import { formatFileSize, formatDate, getFileIcon } from "@/lib/utils";

interface DocumentCardProps {
  doc: Document;
  onDelete: (id: string) => void;
}

export function DocumentCard({ doc, onDelete }: DocumentCardProps) {
  const router = useRouter();
  const [deleting, setDeleting] = useState(false);

  const handleDelete = async (e: React.MouseEvent) => {
    e.stopPropagation();
    if (!confirm("Delete this document?")) return;
    setDeleting(true);
    try {
      await documentsApi.delete(doc.id);
      onDelete(doc.id);
    } catch {
      setDeleting(false);
    }
  };

  const handleOpen = () => {
    if (doc.status === "ready") {
      router.push(`/documents/${doc.id}`);
    }
  };

  const statusIcon = {
    processing: <Loader2 className="w-4 h-4 text-amber-500 animate-spin" />,
    ready: <CheckCircle className="w-4 h-4 text-green-500" />,
    error: <XCircle className="w-4 h-4 text-red-500" />,
  }[doc.status];

  const statusText = {
    processing: "Processing...",
    ready: "Ready",
    error: "Error",
  }[doc.status];

  return (
    <div
      onClick={handleOpen}
      className={`
        bg-white rounded-2xl border border-gray-100 p-5 transition-all duration-200
        ${doc.status === "ready" ? "cursor-pointer hover:shadow-md hover:border-violet-200 hover:-translate-y-0.5" : ""}
        ${deleting ? "opacity-50" : ""}
      `}
    >
      <div className="flex items-start gap-4">
        <div className="w-12 h-12 bg-violet-50 rounded-xl flex items-center justify-center text-2xl shrink-0">
          {getFileIcon(doc.file_type)}
        </div>

        <div className="flex-1 min-w-0">
          <h3 className="font-semibold text-gray-900 truncate text-sm">
            {doc.original_name}
          </h3>
          <div className="flex items-center gap-3 mt-1 text-xs text-gray-500">
            <span>{formatFileSize(doc.file_size)}</span>
            {doc.page_count > 0 && <span>{doc.page_count} pages</span>}
            {doc.word_count > 0 && <span>{doc.word_count.toLocaleString()} words</span>}
          </div>
          <div className="flex items-center gap-1 mt-2">
            {statusIcon}
            <span className={`text-xs font-medium ${
              doc.status === "ready" ? "text-green-600" :
              doc.status === "error" ? "text-red-600" : "text-amber-600"
            }`}>{statusText}</span>
          </div>
          {doc.status === "error" && doc.error_message && (
            <p className="text-xs text-red-500 mt-1 truncate">{doc.error_message}</p>
          )}
        </div>

        <div className="flex items-center gap-2 shrink-0">
          {doc.status === "ready" && (
            <button
              onClick={handleOpen}
              className="p-2 rounded-lg hover:bg-violet-50 text-gray-400 hover:text-violet-600 transition-colors"
              title="Open chat"
            >
              <MessageSquare className="w-4 h-4" />
            </button>
          )}
          <button
            onClick={handleDelete}
            disabled={deleting}
            className="p-2 rounded-lg hover:bg-red-50 text-gray-400 hover:text-red-500 transition-colors disabled:opacity-50"
            title="Delete"
          >
            {deleting ? <Loader2 className="w-4 h-4 animate-spin" /> : <Trash2 className="w-4 h-4" />}
          </button>
        </div>
      </div>

      <div className="flex items-center gap-1 mt-3 text-xs text-gray-400 border-t border-gray-50 pt-3">
        <Clock className="w-3 h-3" />
        <span>{formatDate(doc.created_at)}</span>
      </div>
    </div>
  );
}
