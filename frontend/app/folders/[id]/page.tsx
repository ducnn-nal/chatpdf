'use client';

import React, { useState, useEffect, useRef, useCallback } from 'react';
import { useParams, useRouter } from 'next/navigation';
import {
  Loader2,
  Sparkles,
  Copy,
  Check,
  ThumbsUp,
  ThumbsDown,
  CheckCircle,
  XCircle,
  Trash2,
  Upload,
} from 'lucide-react';
import ReactMarkdown from 'react-markdown';
import { Folder, Document, Message, Source } from '@/lib/types';
import { foldersApi, documentsApi, chatApi } from '@/lib/api';
import { useT } from '@/lib/I18nContext';
import { useAuth } from '@/lib/AuthContext';
import { PricingModal } from '@/components/subscription/PricingModal';
import { formatFileSize, getFileIcon } from '@/lib/utils';
import { useDropzone } from 'react-dropzone';

export default function FolderPage() {
  const { id } = useParams<{ id: string }>();
  const router = useRouter();
  const { t, lang } = useT();
  const { user } = useAuth();
  const isPlus = user?.plan === 'plus';

  const [folder, setFolder] = useState<Folder | null>(null);
  const [pricingOpen, setPricingOpen] = useState(false);
  const [selectedModel, setSelectedModel] = useState<'standard' | 'premium'>('standard');
  const [docs, setDocs] = useState<Document[]>([]);
  const [sessionId, setSessionId] = useState<string | undefined>();
  const [messages, setMessages] = useState<Message[]>([]);
  const [streamingContent, setStreamingContent] = useState('');
  const [streamingSources, setStreamingSources] = useState<Source[]>([]);
  const [isStreaming, setIsStreaming] = useState(false);
  const [input, setInput] = useState('');
  const [uploading, setUploading] = useState(false);
  const [chatWidth, setChatWidth] = useState(() =>
    typeof window !== 'undefined' ? Math.floor(window.innerWidth / 3) : 400,
  );
  const messagesEndRef = useRef<HTMLDivElement>(null);
  const textareaRef = useRef<HTMLTextAreaElement>(null);
  const dragRef = useRef<{ startX: number; startWidth: number } | null>(null);
  const [isPanelDragging, setIsPanelDragging] = useState(false);

  // Panel drag
  useEffect(() => {
    const onMove = (e: MouseEvent) => {
      if (!dragRef.current) return;
      const delta = dragRef.current.startX - e.clientX;
      const next = Math.max(280, Math.min(700, dragRef.current.startWidth + delta));
      setChatWidth(next);
    };
    const onUp = () => {
      if (!dragRef.current) return;
      dragRef.current = null;
      setIsPanelDragging(false);
      document.body.style.cursor = '';
      document.body.style.userSelect = '';
    };
    window.addEventListener('mousemove', onMove);
    window.addEventListener('mouseup', onUp);
    return () => { window.removeEventListener('mousemove', onMove); window.removeEventListener('mouseup', onUp); };
  }, []);

  useEffect(() => { messagesEndRef.current?.scrollIntoView({ behavior: 'smooth' }); }, [messages, streamingContent]);
  useEffect(() => {
    if (textareaRef.current) {
      textareaRef.current.style.height = 'auto';
      textareaRef.current.style.height = `${Math.min(textareaRef.current.scrollHeight, 160)}px`;
    }
  }, [input]);

  const loadDocs = useCallback(async () => {
    try {
      const d = await foldersApi.listDocuments(id);
      setDocs(d);
    } catch {}
  }, [id]);

  // Initial load
  useEffect(() => {
    async function init() {
      try {
        const [f, d] = await Promise.all([
          foldersApi.getById(id),
          foldersApi.listDocuments(id),
        ]);
        setFolder(f);
        setDocs(d);

        const sessions = await foldersApi.getSessions(id);
        if (sessions.length > 0) {
          const sid = sessions[0].id;
          setSessionId(sid);
          const msgs = await chatApi.getMessages(sid);
          setMessages(msgs);
        }
      } catch {
        router.push('/');
      }
    }
    init();
  }, [id, router]);

  // Poll while any doc is processing
  useEffect(() => {
    if (!docs.some((d) => d.status === 'processing')) return;
    const interval = setInterval(loadDocs, 3000);
    return () => clearInterval(interval);
  }, [docs, loadDocs]);

  // Multi-file upload
  const onDrop = useCallback(async (acceptedFiles: File[]) => {
    if (acceptedFiles.length === 0) return;
    setUploading(true);
    try {
      await Promise.all(acceptedFiles.map((f) => documentsApi.upload(f, id)));
      await loadDocs();
    } catch {
    } finally {
      setUploading(false);
    }
  }, [id, loadDocs]);

  const { getRootProps, getInputProps, isDragActive } = useDropzone({
    onDrop,
    accept: {
      'application/pdf': ['.pdf'],
      'application/msword': ['.doc'],
      'application/vnd.openxmlformats-officedocument.wordprocessingml.document': ['.docx'],
      'application/vnd.ms-powerpoint': ['.ppt'],
      'application/vnd.openxmlformats-officedocument.presentationml.presentation': ['.pptx'],
      'application/vnd.oasis.opendocument.text': ['.odt'],
      'application/vnd.oasis.opendocument.presentation': ['.odp'],
      'application/rtf': ['.rtf'],
      'text/html': ['.html', '.htm'],
      'text/markdown': ['.md'],
      'text/plain': ['.txt'],
      'image/jpeg': ['.jpg', '.jpeg'],
      'image/png': ['.png'],
    },
    maxSize: 50 * 1024 * 1024,
    disabled: uploading || docs.length > 0,
  });

  const handleDelete = async (e: React.MouseEvent, docId: string) => {
    e.stopPropagation();
    if (!confirm(t.home.deleteConfirm)) return;
    await documentsApi.delete(docId);
    setDocs((prev) => prev.filter((d) => d.id !== docId));
  };

  const hasReadyDocs = docs.some((d) => d.status === 'ready');

  const handleSend = async (message: string) => {
    const text = message.trim();
    if (!text || isStreaming || !hasReadyDocs) return;
    setInput('');

    const tempMsg: Message = {
      id: Date.now().toString(),
      session_id: sessionId || '',
      role: 'user',
      content: text,
      created_at: new Date().toISOString(),
    };
    setMessages((prev) => [...prev, tempMsg]);
    setIsStreaming(true);
    setStreamingContent('');
    setStreamingSources([]);

    try {
      let sid = sessionId;
      await foldersApi.streamChat({
        folderId: id,
        message: text,
        sessionId: sid,
        onToken: (token) => setStreamingContent((prev) => prev + token),
        onSessionId: (newSid) => { sid = newSid; setSessionId(newSid); },
        onSources: (sources) => setStreamingSources(sources),
        lang,
        model: selectedModel,
      });
      if (sid) {
        const msgs = await chatApi.getMessages(sid);
        setMessages(msgs);
      }
    } catch {
      setMessages((prev) => [...prev, {
        id: Date.now().toString(),
        session_id: sessionId || '',
        role: 'assistant',
        content: t.chat.error,
        created_at: new Date().toISOString(),
      }]);
    } finally {
      setIsStreaming(false);
      setStreamingContent('');
      setStreamingSources([]);
    }
  };

  const handleKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === 'Enter' && !e.shiftKey) { e.preventDefault(); handleSend(input); }
  };

  if (!folder) {
    return (
      <div className='flex items-center justify-center h-full bg-gray-50'>
        <Loader2 className='w-6 h-6 text-violet-600 animate-spin' />
      </div>
    );
  }

  const docsPanel = (
    <div className='flex flex-col h-full overflow-hidden bg-gray-50'>
      {/* Folder header */}
      <div className='px-5 pt-5 pb-3 border-b border-gray-100 bg-white'>
        <h1 className='text-base font-semibold text-gray-900 truncate'>{folder.name}</h1>
        <p className='text-xs text-gray-400 mt-0.5'>{docs.length} document{docs.length !== 1 ? 's' : ''}</p>
      </div>

      {/* Upload zone — only shown when folder is empty */}
      {docs.length === 0 && (
        <div className='px-4 pt-3 pb-2'>
          <div
            {...getRootProps()}
            className={`border-2 border-dashed rounded-xl px-4 py-4 text-center cursor-pointer transition-all ${
              isDragActive ? 'border-violet-500 bg-violet-50' : 'border-gray-200 hover:border-violet-300 hover:bg-gray-50'
            } ${uploading ? 'opacity-60 cursor-not-allowed' : ''}`}
          >
            <input {...getInputProps()} />
            <div className='flex items-center justify-center gap-2 text-sm text-gray-500'>
              {uploading
                ? <><Loader2 className='w-4 h-4 animate-spin text-violet-500' /><span>Uploading...</span></>
                : <><Upload className='w-4 h-4 text-violet-400' /><span>{t.folder.uploadDocs}</span></>}
            </div>
          </div>
        </div>
      )}

      {/* Document list */}
      <div className='flex-1 overflow-y-auto px-4 pb-4 space-y-2'>
        {docs.length === 0 ? (
          <p className='text-xs text-gray-400 text-center py-4'>{t.folder.noDocs}</p>
        ) : (
          docs.map((doc) => (
            <div
              key={doc.id}
              onClick={() => doc.status === 'ready' && router.push(`/documents/${doc.id}`)}
              className={`flex items-center gap-3 bg-white border border-gray-200 rounded-xl px-3 py-2.5 transition-all ${
                doc.status === 'ready' ? 'cursor-pointer hover:border-violet-300 hover:shadow-sm' : ''
              }`}
            >
              <span className='text-xl shrink-0'>{getFileIcon(doc.file_type)}</span>
              <div className='flex-1 min-w-0'>
                <p className='text-xs font-medium text-gray-800 truncate'>{doc.original_name}</p>
                <p className='text-[10px] text-gray-400 mt-0.5'>{formatFileSize(doc.file_size)}</p>
              </div>
              <div className='flex items-center gap-1.5 shrink-0'>
                {doc.status === 'processing' && <Loader2 className='w-3.5 h-3.5 animate-spin text-amber-500' />}
                {doc.status === 'ready' && <CheckCircle className='w-3.5 h-3.5 text-green-500' />}
                {doc.status === 'error' && <XCircle className='w-3.5 h-3.5 text-red-400' />}
                <button
                  onClick={(e) => handleDelete(e, doc.id)}
                  className='p-1 rounded text-gray-300 hover:text-red-400 hover:bg-red-50 transition-colors'
                >
                  <Trash2 className='w-3.5 h-3.5' />
                </button>
              </div>
            </div>
          ))
        )}
      </div>
    </div>
  );

  const chatPanel = (
    <div className='flex flex-col h-full bg-white'>
      <div className='flex-1 overflow-y-auto px-5 py-5 space-y-5'>
        {messages.length === 0 && !isStreaming && (
          <div className='text-center py-10'>
            <Sparkles className='w-8 h-8 text-violet-300 mx-auto mb-3' />
            <p className='text-sm text-gray-500'>
              {hasReadyDocs
                ? t.folder.chatPlaceholder
                : t.folder.noReadyDocs}
            </p>
          </div>
        )}

        {messages.map((msg) => (
          <FolderChatBubble key={msg.id} message={msg} />
        ))}

        {isStreaming && streamingContent && (
          <FolderChatBubble
            message={{
              id: 'streaming',
              session_id: '',
              role: 'assistant',
              content: streamingContent,
              sources: streamingSources.length > 0 ? streamingSources : undefined,
              created_at: new Date().toISOString(),
            }}
            isStreaming
          />
        )}

        {isStreaming && !streamingContent && (
          <div className='flex gap-2 items-start'>
            <AiAvatar />
            <div className='flex gap-1 mt-2.5'>
              {[0, 1, 2].map((i) => (
                <div key={i} className='w-2 h-2 bg-gray-300 rounded-full animate-bounce' style={{ animationDelay: `${i * 0.15}s` }} />
              ))}
            </div>
          </div>
        )}

        <div ref={messagesEndRef} />
      </div>

      {/* Input */}
      <div className='px-4 pb-4 pt-2 border-t border-gray-100'>
        {/* Model selector */}
        <div className='flex gap-1.5 mb-2'>
          <button
            onClick={() => setSelectedModel('standard')}
            className={`px-3 py-1 rounded-lg text-xs font-medium transition-colors ${
              selectedModel === 'standard'
                ? 'bg-violet-100 text-violet-700 border border-violet-300'
                : 'bg-gray-100 text-gray-500 border border-gray-200 hover:bg-gray-200'
            }`}
          >
            {t.chat.modelFast}
          </button>
          <button
            onClick={() => {
              if (!isPlus) { setPricingOpen(true); return; }
              setSelectedModel('premium');
            }}
            className={`px-3 py-1 rounded-lg text-xs font-medium transition-colors ${
              selectedModel === 'premium'
                ? 'bg-violet-100 text-violet-700 border border-violet-300'
                : 'bg-gray-100 text-gray-500 border border-gray-200 hover:bg-gray-200'
            }`}
          >
            {t.chat.modelQuality}
            {!isPlus && <span className='ml-1 text-amber-500'>✦</span>}
          </button>
        </div>
        <div className={`flex items-end gap-2 bg-gray-50 border rounded-2xl px-4 py-3 transition-colors ${
          hasReadyDocs ? 'border-gray-200 focus-within:border-violet-400' : 'border-gray-100 opacity-60'
        }`}>
          <textarea
            ref={textareaRef}
            value={input}
            onChange={(e) => setInput(e.target.value)}
            onKeyDown={handleKeyDown}
            placeholder={hasReadyDocs ? t.folder.chatPlaceholder : t.folder.noReadyDocs}
            rows={1}
            disabled={isStreaming || !hasReadyDocs}
            className='flex-1 resize-none bg-transparent outline-none text-sm text-gray-800 placeholder-gray-400 disabled:opacity-50 max-h-40'
          />
          <button
            onClick={() => handleSend(input)}
            disabled={!input.trim() || isStreaming || !hasReadyDocs}
            className='w-8 h-8 bg-violet-600 hover:bg-violet-700 disabled:bg-gray-200 rounded-xl flex items-center justify-center transition-colors shrink-0'
          >
            {isStreaming
              ? <Loader2 className='w-4 h-4 text-white animate-spin' />
              : <svg className='w-4 h-4 text-white' fill='none' viewBox='0 0 24 24' stroke='currentColor' strokeWidth={2}>
                  <path strokeLinecap='round' strokeLinejoin='round' d='M6 12L3.269 3.126A59.768 59.768 0 0121.485 12 59.77 59.77 0 013.27 20.876L5.999 12zm0 0h7.5' />
                </svg>
            }
          </button>
        </div>
      </div>
    </div>
  );

  return (
    <>
    {pricingOpen && <PricingModal onClose={() => setPricingOpen(false)} />}
    <div className='flex w-full h-full overflow-hidden'>
      <div className='flex-1 h-full overflow-hidden' style={{ minWidth: 280 }}>
        {docsPanel}
      </div>

      {isPanelDragging && <div className='fixed inset-0 z-50 cursor-col-resize' />}

      <div
        onMouseDown={(e) => {
          e.preventDefault();
          dragRef.current = { startX: e.clientX, startWidth: chatWidth };
          setIsPanelDragging(true);
          document.body.style.cursor = 'col-resize';
          document.body.style.userSelect = 'none';
        }}
        className='w-1 shrink-0 h-full bg-gray-200 hover:bg-violet-400 active:bg-violet-500 cursor-col-resize transition-colors'
      />

      <div className='h-full overflow-hidden shrink-0' style={{ width: chatWidth }}>
        {chatPanel}
      </div>
    </div>
    </>
  );
}

function AiAvatar() {
  return (
    <div className='w-7 h-7 rounded-full bg-violet-100 flex items-center justify-center shrink-0 mt-0.5'>
      <Sparkles className='w-3.5 h-3.5 text-violet-600' />
    </div>
  );
}

function FolderChatBubble({ message, isStreaming }: { message: Message; isStreaming?: boolean }) {
  const isUser = message.role === 'user';
  const [hovered, setHovered] = useState(false);
  const [copied, setCopied] = useState(false);
  const [feedback, setFeedback] = useState<'like' | 'dislike' | null>(
    (message.feedback as 'like' | 'dislike' | null) ?? null,
  );

  const handleCopy = () => {
    navigator.clipboard.writeText(message.content).then(() => {
      setCopied(true);
      setTimeout(() => setCopied(false), 1500);
    });
  };

  const handleFeedback = (val: 'like' | 'dislike') => {
    const next = feedback === val ? null : val;
    setFeedback(next);
    chatApi.setFeedback(message.id, next).catch(() => setFeedback(feedback));
  };

  if (isUser) {
    return (
      <div className='flex justify-end' onMouseEnter={() => setHovered(true)} onMouseLeave={() => setHovered(false)}>
        <div className='flex flex-col items-end gap-1'>
          <div className='max-w-[80%] bg-gray-100 rounded-2xl rounded-tr-sm px-4 py-3'>
            <p className='text-sm text-gray-800 whitespace-pre-wrap'>{message.content}</p>
          </div>
          {hovered && (
            <button onClick={handleCopy} className='p-1 rounded hover:bg-gray-100 text-gray-400 hover:text-gray-600 transition-colors'>
              {copied ? <Check className='w-3.5 h-3.5 text-green-500' /> : <Copy className='w-3.5 h-3.5' />}
            </button>
          )}
        </div>
      </div>
    );
  }

  const sources = message.sources ?? [];

  return (
    <div className='flex gap-2 items-start' onMouseEnter={() => setHovered(true)} onMouseLeave={() => setHovered(false)}>
      <AiAvatar />
      <div className='flex-1 min-w-0'>
        <div className='prose text-sm text-gray-800'>
          <ReactMarkdown>{message.content}</ReactMarkdown>
          {isStreaming && <span className='inline-block w-1.5 h-4 bg-violet-400 animate-pulse ml-0.5 align-middle' />}
        </div>

        {/* Show source document names */}
        {!isStreaming && sources.length > 0 && (
          <div className='mt-2 flex flex-wrap gap-1'>
            {Array.from(new Set(sources.map((s) => s.document_name).filter(Boolean))).map((name) => (
              <span key={name} className='text-[10px] px-2 py-0.5 rounded-full bg-violet-50 text-violet-600 border border-violet-200'>
                {name}
              </span>
            ))}
          </div>
        )}

        {!isStreaming && (hovered || feedback) && (
          <div className='flex items-center gap-1 mt-1.5'>
            <button onClick={handleCopy} className='p-1 rounded hover:bg-gray-100 text-gray-400 hover:text-gray-600 transition-colors'>
              {copied ? <Check className='w-3.5 h-3.5 text-green-500' /> : <Copy className='w-3.5 h-3.5' />}
            </button>
            <button
              onClick={() => handleFeedback('like')}
              className={`p-1 rounded hover:bg-gray-100 transition-colors ${feedback === 'like' ? 'text-violet-600' : 'text-gray-400 hover:text-gray-600'}`}
            >
              <ThumbsUp className='w-3.5 h-3.5' />
            </button>
            <button
              onClick={() => handleFeedback('dislike')}
              className={`p-1 rounded hover:bg-gray-100 transition-colors ${feedback === 'dislike' ? 'text-red-500' : 'text-gray-400 hover:text-gray-600'}`}
            >
              <ThumbsDown className='w-3.5 h-3.5' />
            </button>
          </div>
        )}
      </div>
    </div>
  );
}
