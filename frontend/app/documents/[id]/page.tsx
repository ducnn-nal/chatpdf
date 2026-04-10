'use client';

import React, { useState, useEffect, useRef } from 'react';
import { useParams, useRouter } from 'next/navigation';
import {
  Loader2,
  HelpCircle,
  AlignLeft,
  BookOpen,
  Sparkles,
  Copy,
  Check,
  ThumbsUp,
  ThumbsDown,
} from 'lucide-react';
import ReactMarkdown from 'react-markdown';
import { Document, Message, Source } from '@/lib/types';
import { documentsApi, chatApi, getOrCreateGuestId } from '@/lib/api';
import { useT } from '@/lib/I18nContext';
import { useAuth } from '@/lib/AuthContext';
import { QuizView } from '@/components/chat/QuizView';
import { QuizQuestion } from '@/lib/types';
import { PricingModal } from '@/components/subscription/PricingModal';
import dynamic from 'next/dynamic';
import type { BBox } from '@/components/pdf/PDFPage';
const PDFViewer = dynamic(
  () => import('@/components/pdf/PDFViewer').then((m) => m.PDFViewer),
  { ssr: false },
);

export default function DocumentChatPage() {
  const { id } = useParams<{ id: string }>();
  const router = useRouter();
  const { t, lang } = useT();
  const { user } = useAuth();
  const isPlus = user?.plan === 'plus';

  const [doc, setDoc] = useState<Document | null>(null);
  const [sessionId, setSessionId] = useState<string | undefined>();
  const [messages, setMessages] = useState<Message[]>([]);
  const [pricingOpen, setPricingOpen] = useState(false);
  const [limitMsg, setLimitMsg] = useState<string | undefined>();
  const [selectedModel, setSelectedModel] = useState<'standard' | 'premium'>(
    'standard',
  );

  const openPricing = (msg?: string) => {
    setLimitMsg(msg);
    setPricingOpen(true);
  };
  const [streamingContent, setStreamingContent] = useState('');
  const [streamingSources, setStreamingSources] = useState<Source[]>([]);
  const [isStreaming, setIsStreaming] = useState(false);
  const [input, setInput] = useState('');
  const [view, setView] = useState<'chat' | 'quiz'>('chat');
  const [quizQuestions, setQuizQuestions] = useState<QuizQuestion[]>([]);
  const [loadingAction, setLoadingAction] = useState<string | null>(null);
  const [chatWidth, setChatWidth] = useState(() =>
    typeof window !== 'undefined' ? Math.floor(window.innerWidth / 3) : 400,
  );
  const [scrollToPage, setScrollToPage] = useState<
    { page: number; key: number } | undefined
  >();
  const [citationHighlight, setCitationHighlight] = useState<
    { page: number; text: string; bbox?: BBox; key: number } | undefined
  >();
  const scrollKeyRef = useRef(0);
  const goToPageWithText = (page: number, text: string, bbox?: BBox) => {
    scrollKeyRef.current += 1;
    setScrollToPage({ page, key: scrollKeyRef.current });
    setCitationHighlight({ page, text, bbox, key: scrollKeyRef.current });
  };

  const messagesEndRef = useRef<HTMLDivElement>(null);
  const textareaRef = useRef<HTMLTextAreaElement>(null);
  const dragRef = useRef<{ startX: number; startWidth: number } | null>(null);
  const [isPanelDragging, setIsPanelDragging] = useState(false);
  const [imageBlobURL, setImageBlobURL] = useState<string | null>(null);

  useEffect(() => {
    const onMove = (e: MouseEvent) => {
      if (!dragRef.current) return;
      const delta = dragRef.current.startX - e.clientX;
      const next = Math.max(
        280,
        Math.min(700, dragRef.current.startWidth + delta),
      );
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
    return () => {
      window.removeEventListener('mousemove', onMove);
      window.removeEventListener('mouseup', onUp);
    };
  }, []);

  useEffect(() => {
    messagesEndRef.current?.scrollIntoView({ behavior: 'smooth' });
  }, [messages, streamingContent]);

  useEffect(() => {
    if (textareaRef.current) {
      textareaRef.current.style.height = 'auto';
      textareaRef.current.style.height = `${Math.min(textareaRef.current.scrollHeight, 160)}px`;
    }
  }, [input]);

  const API_BASE = process.env.NEXT_PUBLIC_API_URL || 'http://localhost:8080';
  // Fetch the file as an authenticated blob URL (used for both images and PDFs).
  useEffect(() => {
    if (!doc) return;
    const token = localStorage.getItem('auth_token');
    const headers: Record<string, string> = token
      ? { Authorization: `Bearer ${token}` }
      : { 'X-Guest-ID': getOrCreateGuestId() };
    let blobURL: string;
    fetch(`${API_BASE}/api/documents/${id}/file`, { headers })
      .then((r) => r.blob())
      .then((blob) => {
        blobURL = URL.createObjectURL(blob);
        setImageBlobURL(blobURL);
      });
    return () => {
      if (blobURL) URL.revokeObjectURL(blobURL);
    };
  }, [doc?.id, id, API_BASE]);

  // Load document + its single session + messages
  useEffect(() => {
    async function init() {
      try {
        const doc = await documentsApi.getById(id);
        setDoc(doc);

        // Get the single session for this document
        const sessions = await documentsApi.getSessions(id);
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

  const handleSend = async (message: string) => {
    const text = message.trim();
    if (!text || isStreaming) return;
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

      await chatApi.streamChat({
        documentId: id,
        message: text,
        sessionId: sid,
        onToken: (token) => setStreamingContent((prev) => prev + token),
        onSessionId: (newSid) => {
          sid = newSid;
          setSessionId(newSid);
        },
        onSources: (sources) => setStreamingSources(sources),
        lang,
        model: selectedModel,
      });

      if (sid) {
        const msgs = await chatApi.getMessages(sid);
        setMessages(msgs);
      }
    } catch (err) {
      const msg = err instanceof Error ? err.message : '';
      if (
        msg.includes('limit') ||
        msg.includes('Upgrade') ||
        msg.includes('giới hạn')
      ) {
        setMessages((prev) => prev.filter((m) => m.id !== tempMsg.id));
        openPricing(msg);
      } else {
        setMessages((prev) => [
          ...prev,
          {
            id: Date.now().toString(),
            session_id: sessionId || '',
            role: 'assistant',
            content: t.chat.error,
            created_at: new Date().toISOString(),
          },
        ]);
      }
    } finally {
      setIsStreaming(false);
      setStreamingContent('');
      setStreamingSources([]);
    }
  };

  const handleQuiz = async () => {
    setLoadingAction('quiz');
    try {
      const quiz = await documentsApi.generateQuiz(id);
      setQuizQuestions(quiz.questions);
      setView('quiz');
    } catch {
      alert(t.chat.quizFailed);
    } finally {
      setLoadingAction(null);
    }
  };

  const handleKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === 'Enter' && !e.shiftKey) {
      e.preventDefault();
      handleSend(input);
    }
  };

  if (!doc) {
    return (
      <div className='flex items-center justify-center h-full bg-gray-50'>
        <Loader2 className='w-6 h-6 text-violet-600 animate-spin' />
      </div>
    );
  }

  const isImage = ['jpg', 'jpeg', 'png'].includes(doc.file_type ?? '');

  const pdfPanel = (
    <div className='flex flex-col h-full overflow-auto bg-gray-700'>
      {isImage ? (
        <div className='flex items-center justify-center min-h-full p-6'>
          {/* eslint-disable-next-line @next/next/no-img-element */}
          {imageBlobURL && (
            <img
              src={imageBlobURL}
              alt={doc.original_name}
              className='max-w-full max-h-full object-contain rounded shadow-lg'
            />
          )}
        </div>
      ) : (
        imageBlobURL ? (
          <PDFViewer
            url={imageBlobURL}
            onExplain={handleSend}
            scrollToPage={scrollToPage}
            citationHighlight={citationHighlight}
          />
        ) : (
          <div className='flex items-center justify-center h-full'>
            <Loader2 className='w-6 h-6 text-violet-300 animate-spin' />
          </div>
        )
      )}
    </div>
  );

  const chatPanel = (
    <div className='flex flex-col h-full bg-white'>
      {view === 'quiz' ? (
        <QuizView questions={quizQuestions} onClose={() => setView('chat')} />
      ) : (
        <>
          {/* Messages */}
          <div className='flex-1 overflow-y-auto px-5 py-5 space-y-5'>
            <WelcomeState
              document={doc}
              onSuggestion={handleSend}
              onQuiz={handleQuiz}
              loadingAction={loadingAction}
            />

            {messages.map((msg) => (
              <ChatBubble
                key={msg.id}
                message={msg}
                onPageClick={goToPageWithText}
              />
            ))}

            {isStreaming && streamingContent && (
              <ChatBubble
                message={{
                  id: 'streaming',
                  session_id: '',
                  role: 'assistant',
                  content: streamingContent,
                  sources:
                    streamingSources.length > 0 ? streamingSources : undefined,
                  created_at: new Date().toISOString(),
                }}
                isStreaming
                onPageClick={goToPageWithText}
              />
            )}

            {isStreaming && !streamingContent && (
              <div className='flex gap-2 items-start'>
                <AiAvatar />
                <div className='flex gap-1 mt-2.5'>
                  {[0, 1, 2].map((i) => (
                    <div
                      key={i}
                      className='w-2 h-2 bg-gray-300 rounded-full animate-bounce'
                      style={{ animationDelay: `${i * 0.15}s` }}
                    />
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
                  if (!isPlus) {
                    openPricing(t.chat.modelQualityTooltip);
                    return;
                  }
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
            <div className='flex items-end gap-2 bg-gray-50 border border-gray-200 rounded-2xl px-4 py-3 focus-within:border-violet-400 transition-colors'>
              <textarea
                ref={textareaRef}
                value={input}
                onChange={(e) => setInput(e.target.value)}
                onKeyDown={handleKeyDown}
                placeholder={t.chat.placeholder}
                rows={1}
                disabled={isStreaming}
                className='flex-1 resize-none bg-transparent outline-none text-sm text-gray-800 placeholder-gray-400 disabled:opacity-50 max-h-40'
              />
              <button
                onClick={() => handleSend(input)}
                disabled={!input.trim() || isStreaming}
                className='w-8 h-8 bg-violet-600 hover:bg-violet-700 disabled:bg-gray-200 rounded-xl flex items-center justify-center transition-colors shrink-0'
              >
                {isStreaming ? (
                  <Loader2 className='w-4 h-4 text-white animate-spin' />
                ) : (
                  <svg
                    className='w-4 h-4 text-white'
                    fill='none'
                    viewBox='0 0 24 24'
                    stroke='currentColor'
                    strokeWidth={2}
                  >
                    <path
                      strokeLinecap='round'
                      strokeLinejoin='round'
                      d='M6 12L3.269 3.126A59.768 59.768 0 0121.485 12 59.77 59.77 0 013.27 20.876L5.999 12zm0 0h7.5'
                    />
                  </svg>
                )}
              </button>
            </div>
          </div>
        </>
      )}
    </div>
  );

  return (
    <>
      {pricingOpen && (
        <PricingModal
          onClose={() => setPricingOpen(false)}
          limitMessage={limitMsg}
        />
      )}
      <div className='flex w-full h-full overflow-hidden'>
        {/* PDF panel — takes all remaining space */}
        <div
          className='flex-1 h-full overflow-hidden'
          style={{ minWidth: 300 }}
        >
          {pdfPanel}
        </div>

        {/* Transparent overlay during drag — prevents iframe from stealing mouse events */}
        {isPanelDragging && (
          <div className='fixed inset-0 z-50 cursor-col-resize' />
        )}

        {/* Drag handle */}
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

        {/* Chat panel — fixed width, resizable by drag */}
        <div
          className='h-full overflow-hidden shrink-0'
          style={{ width: chatWidth }}
        >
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

function WelcomeState({
  document,
  onSuggestion,
  onQuiz,
  loadingAction,
}: {
  document: Document;
  onSuggestion: (s: string) => void;
  onQuiz: () => void;
  loadingAction: string | null;
}) {
  const { t } = useT();
  return (
    <div className='space-y-5'>
      <div>
        <p className='text-xs text-gray-400 mb-1'>{t.chat.greeting}</p>
        <p className='text-sm text-gray-700 leading-relaxed'>
          {t.chat.greetingSub(document.page_count)}
        </p>
      </div>

      {/* Suggestion chips */}
      <div className='space-y-2'>
        {t.chat.suggestions.map((s) => (
          <button
            key={s}
            onClick={() => onSuggestion(s)}
            className='w-full text-left text-sm px-4 py-2.5 rounded-xl border border-gray-200 hover:border-violet-400 hover:bg-violet-50 text-gray-700 hover:text-violet-700 transition-all'
          >
            {s}
          </button>
        ))}
      </div>

      {/* Create row */}
      <div>
        <p className='text-xs text-gray-400 font-medium mb-2'>
          {t.chat.create}
        </p>
        <div className='flex gap-2'>
          <button
            onClick={() => onSuggestion(t.chat.summaryPrompt)}
            className='flex items-center gap-1.5 px-3 py-2 rounded-lg border border-gray-200 text-xs text-gray-600 hover:border-violet-400 hover:bg-violet-50 hover:text-violet-700 transition-all'
          >
            <AlignLeft className='w-3.5 h-3.5' /> {t.chat.summary}
          </button>
          <button
            onClick={onQuiz}
            disabled={loadingAction === 'quiz'}
            className='flex items-center gap-1.5 px-3 py-2 rounded-lg border border-gray-200 text-xs text-gray-600 hover:border-violet-400 hover:bg-violet-50 hover:text-violet-700 transition-all disabled:opacity-50'
          >
            {loadingAction === 'quiz' ? (
              <Loader2 className='w-3.5 h-3.5 animate-spin' />
            ) : (
              <HelpCircle className='w-3.5 h-3.5' />
            )}
            {t.chat.quiz}
          </button>
        </div>
      </div>
    </div>
  );
}

/** Replace [1], [2], ... in text with clickable violet badges */
function CitationText({
  content,
  sources,
  onPageClick,
}: {
  content: string;
  sources: Source[];
  onPageClick?: (page: number, text: string, bbox?: BBox) => void;
}) {
  // Split on [N] patterns
  const parts = content.split(/(\[\d+\])/g);
  return (
    <>
      {parts.map((part, i) => {
        const match = part.match(/^\[(\d+)\]$/);
        if (match) {
          const idx = parseInt(match[1], 10) - 1;
          const src = sources[idx];
          if (src && src.page_number > 0) {
            const searchText = src.content.slice(src.page_start ?? 0);
            return (
              <button
                key={i}
                onClick={() => onPageClick?.(src.page_number, searchText, src.bbox)}
                title={`Page ${src.page_number} · ${searchText.slice(0, 100)}`}
                className='inline-flex items-center gap-0.5 mx-0.5 px-1.5 py-0 rounded-full bg-violet-100 border border-violet-300 text-violet-700 text-[10px] font-semibold hover:bg-violet-200 transition-colors align-middle cursor-pointer'
              >
                <BookOpen className='w-2 h-2' />
                p.{src.page_number}
              </button>
            );
          }
          // source exists but no page — show as plain superscript
          return (
            <sup key={i} className='text-violet-400 text-[10px]'>
              {part}
            </sup>
          );
        }
        return <span key={i}>{part}</span>;
      })}
    </>
  );
}

type Feedback = 'like' | 'dislike' | null;

function ChatBubble({
  message,
  isStreaming,
  onPageClick,
}: {
  message: Message;
  isStreaming?: boolean;
  onPageClick?: (page: number, text: string, bbox?: BBox) => void;
}) {
  const isUser = message.role === 'user';
  const [hovered, setHovered] = useState(false);
  const [copied, setCopied] = useState(false);
  const [feedback, setFeedback] = useState<Feedback>(
    (message.feedback as Feedback) ?? null,
  );

  const handleCopy = () => {
    navigator.clipboard.writeText(message.content).then(() => {
      setCopied(true);
      setTimeout(() => setCopied(false), 1500);
    });
  };

  const handleFeedback = (val: 'like' | 'dislike') => {
    const next: Feedback = feedback === val ? null : val;
    setFeedback(next);
    chatApi.setFeedback(message.id, next).catch(() => {
      // revert on error
      setFeedback(feedback);
    });
  };

  if (isUser) {
    return (
      <div
        className='flex justify-end'
        onMouseEnter={() => setHovered(true)}
        onMouseLeave={() => setHovered(false)}
      >
        <div className='flex flex-col items-end gap-1'>
          <div className='max-w-[80%] bg-gray-100 rounded-2xl rounded-tr-sm px-4 py-3'>
            <p className='text-sm text-gray-800 whitespace-pre-wrap'>
              {message.content}
            </p>
          </div>
          {hovered && (
            <button
              onClick={handleCopy}
              title='Copy'
              className='p-1 rounded hover:bg-gray-100 text-gray-400 hover:text-gray-600 transition-colors'
            >
              {copied ? (
                <Check className='w-3.5 h-3.5 text-green-500' />
              ) : (
                <Copy className='w-3.5 h-3.5' />
              )}
            </button>
          )}
        </div>
      </div>
    );
  }

  const sources = message.sources ?? [];
  const hasSources = sources.length > 0;

  return (
    <div
      className='flex gap-2 items-start'
      onMouseEnter={() => setHovered(true)}
      onMouseLeave={() => setHovered(false)}
    >
      <AiAvatar />
      <div className='flex-1 min-w-0'>
        <div className='prose text-sm text-gray-800'>
          <ReactMarkdown
            components={{
              p: ({ children }) => (
                <p>
                  {hasSources
                    ? renderWithCitations(children, sources, onPageClick)
                    : children}
                </p>
              ),
              li: ({ children }) => (
                <li>
                  {hasSources
                    ? renderWithCitations(children, sources, onPageClick)
                    : children}
                </li>
              ),
            }}
          >
            {hasSources
              ? message.content.replace(/\[(\d+)\]/g, '\\[$1\\]')
              : message.content}
          </ReactMarkdown>
          {isStreaming && (
            <span className='inline-block w-1.5 h-4 bg-violet-400 animate-pulse ml-0.5 align-middle' />
          )}
        </div>

        {!isStreaming && (hovered || feedback) && (
          <div className='flex items-center gap-1 mt-1.5'>
            <button
              onClick={handleCopy}
              title='Copy'
              className='p-1 rounded hover:bg-gray-100 text-gray-400 hover:text-gray-600 transition-colors'
            >
              {copied ? (
                <Check className='w-3.5 h-3.5 text-green-500' />
              ) : (
                <Copy className='w-3.5 h-3.5' />
              )}
            </button>
            <button
              onClick={() => handleFeedback('like')}
              title='Like'
              className={`p-1 rounded hover:bg-gray-100 transition-colors ${feedback === 'like' ? 'text-violet-600' : 'text-gray-400 hover:text-gray-600'}`}
            >
              <ThumbsUp className='w-3.5 h-3.5' />
            </button>
            <button
              onClick={() => handleFeedback('dislike')}
              title='Dislike'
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

/**
 * Walk React children and replace any string containing [N] with citation badges.
 */
function renderWithCitations(
  children: React.ReactNode,
  sources: Source[],
  onPageClick?: (page: number, text: string, bbox?: BBox) => void,
): React.ReactNode {
  return React.Children.map(children, (child) => {
    if (typeof child === 'string') {
      return (
        <CitationText
          content={child}
          sources={sources}
          onPageClick={onPageClick}
        />
      );
    }
    return child;
  });
}
