import { Document, Folder, ChatSession, Message, QuizResponse, Source } from './types';

const API_BASE = process.env.NEXT_PUBLIC_API_URL || 'http://localhost:8080';

function getToken(): string | null {
  if (globalThis.window === undefined) return null;
  return localStorage.getItem('auth_token');
}

export function getOrCreateGuestId(): string {
  if (globalThis.window === undefined) return '';
  let id = localStorage.getItem('guest_id');
  if (!id) {
    id = crypto.randomUUID();
    localStorage.setItem('guest_id', id);
  }
  return id;
}

export function authHeaders(
  extra?: Record<string, string>,
): Record<string, string> {
  const token = getToken();
  if (token) {
    return { Authorization: `Bearer ${token}`, ...extra };
  }
  const guestId = getOrCreateGuestId();
  return { ...(guestId ? { 'X-Guest-ID': guestId } : {}), ...extra };
}

function handleUnauthorized(): never {
  localStorage.removeItem('auth_token');
  globalThis.location.href = '/login';
  throw new Error('Unauthorized');
}

async function fetchJSON<T>(url: string, options?: RequestInit): Promise<T> {
  const res = await fetch(`${API_BASE}${url}`, {
    ...options,
    headers: {
      ...authHeaders(),
      ...(options?.headers as Record<string, string> | undefined),
    },
  });
  if (res.status === 401) handleUnauthorized();
  if (!res.ok) {
    const err = await res.json().catch(() => ({ error: res.statusText }));
    throw new Error(err.error || 'Request failed');
  }
  return res.json();
}

// Documents
export const documentsApi = {
  upload: async (file: File, folderId?: string): Promise<Document> => {
    const formData = new FormData();
    formData.append('file', file);
    if (folderId) formData.append('folder_id', folderId);
    const res = await fetch(`${API_BASE}/api/documents`, {
      method: 'POST',
      headers: authHeaders(),
      body: formData,
    });
    if (res.status === 401) handleUnauthorized();
    if (!res.ok) {
      const err = await res.json().catch(() => ({ error: res.statusText }));
      throw new Error(err.error || 'Upload failed');
    }
    return res.json();
  },

  list: (): Promise<Document[]> => fetchJSON('/api/documents'),
  getById: (id: string): Promise<Document> => fetchJSON(`/api/documents/${id}`),
  delete: (id: string): Promise<void> =>
    fetchJSON(`/api/documents/${id}`, { method: 'DELETE' }),
  generateQuiz: (id: string): Promise<QuizResponse> =>
    fetchJSON(`/api/documents/${id}/quiz`, { method: 'POST' }),
  generateSummary: (
    id: string,
  ): Promise<{ summary: string; document_id: string }> =>
    fetchJSON(`/api/documents/${id}/summary`, { method: 'POST' }),
  getSessions: (id: string): Promise<ChatSession[]> =>
    fetchJSON(`/api/documents/${id}/sessions`),
};

// Folders
export const foldersApi = {
  create: (name: string): Promise<Folder> =>
    fetchJSON('/api/folders', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ name }),
    }),
  list: (): Promise<Folder[]> => fetchJSON('/api/folders'),
  getById: (id: string): Promise<Folder> => fetchJSON(`/api/folders/${id}`),
  delete: (id: string): Promise<void> =>
    fetchJSON(`/api/folders/${id}`, { method: 'DELETE' }),
  listDocuments: (id: string): Promise<Document[]> =>
    fetchJSON(`/api/folders/${id}/documents`),
  getSessions: (id: string): Promise<ChatSession[]> =>
    fetchJSON(`/api/folders/${id}/sessions`),

  streamChat: (opts: StreamFolderChatOptions): Promise<void> =>
    streamFolderChatRequest(opts),
};

// Usage
export interface DailyUsage {
  plan: string;
  messages_used: number;
  messages_limit: number;
  sessions_used: number;
  sessions_limit: number;
  resets_at: string; // ISO timestamp
}

export const usageApi = {
  daily: (): Promise<DailyUsage> => fetchJSON('/api/usage/daily'),
};

// Subscription
export const subscriptionApi = {
  getStatus: (): Promise<{ plan: string; plan_expires_at?: string }> =>
    fetchJSON('/api/subscription'),

  upgrade: (billingPeriod: 'monthly' | 'yearly'): Promise<{ plan: string; plan_expires_at: string }> =>
    fetchJSON('/api/subscription/upgrade', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ billing_period: billingPeriod }),
    }),

  cancel: (): Promise<{ plan: string }> =>
    fetchJSON('/api/subscription/cancel', { method: 'POST' }),
};

// Chat
export const chatApi = {
  getMessages: (sessionId: string): Promise<Message[]> =>
    fetchJSON(`/api/sessions/${sessionId}/messages`),

  setFeedback: (
    messageId: string,
    feedback: 'like' | 'dislike' | null,
  ): Promise<void> =>
    fetchJSON(`/api/messages/${messageId}/feedback`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ feedback: feedback ?? '' }),
    }),

  streamChat: (opts: StreamChatOptions): Promise<void> =>
    streamChatRequest(opts),
};

// ── Internal helpers ────────────────────────────────────────────────────────

interface StreamChatOptions {
  documentId: string;
  message: string;
  sessionId?: string;
  onToken?: (token: string) => void;
  onSessionId?: (sid: string) => void;
  onSources?: (sources: Source[]) => void;
  lang?: string;
  model?: string;
}

async function streamChatRequest(opts: StreamChatOptions): Promise<void> {
  const {
    documentId,
    message,
    sessionId,
    onToken,
    onSessionId,
    onSources,
    lang,
    model,
  } = opts;

  const res = await fetch(`${API_BASE}/api/documents/${documentId}/chat`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', ...authHeaders() },
    body: JSON.stringify({
      message,
      session_id: sessionId,
      lang: lang ?? 'en',
      model: model ?? '',
    }),
  });

  if (res.status === 401) handleUnauthorized();
  if (!res.ok) {
    const err = await res.json().catch(() => ({ error: res.statusText }));
    throw new Error(err.error || 'Chat failed');
  }

  const reader = res.body?.getReader();
  if (!reader) return;

  const decoder = new TextDecoder();
  while (true) {
    const { done, value } = await reader.read();
    if (done) break;
    for (const line of decoder.decode(value).split('\n')) {
      if (processSSELine(line, onToken, onSessionId, onSources) === 'done')
        return;
    }
  }
}

interface StreamFolderChatOptions {
  folderId: string;
  message: string;
  sessionId?: string;
  onToken?: (token: string) => void;
  onSessionId?: (sid: string) => void;
  onSources?: (sources: Source[]) => void;
  lang?: string;
  model?: string;
}

async function streamFolderChatRequest(opts: StreamFolderChatOptions): Promise<void> {
  const { folderId, message, sessionId, onToken, onSessionId, onSources, lang, model } = opts;

  const res = await fetch(`${API_BASE}/api/folders/${folderId}/chat`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', ...authHeaders() },
    body: JSON.stringify({ message, session_id: sessionId, lang: lang ?? 'en', model: model ?? '' }),
  });

  if (res.status === 401) handleUnauthorized();
  if (!res.ok) {
    const err = await res.json().catch(() => ({ error: res.statusText }));
    throw new Error(err.error || 'Chat failed');
  }

  const reader = res.body?.getReader();
  if (!reader) return;

  const decoder = new TextDecoder();
  while (true) {
    const { done, value } = await reader.read();
    if (done) break;
    for (const line of decoder.decode(value).split('\n')) {
      if (processSSELine(line, onToken, onSessionId, onSources) === 'done') return;
    }
  }
}

function processSSELine(
  line: string,
  onToken?: (t: string) => void,
  onSessionId?: (sid: string) => void,
  onSources?: (s: Source[]) => void,
): 'done' | void {
  if (!line.startsWith('data: ')) return;
  const data = line.slice(6);
  if (data === '[DONE]') return 'done';

  if (data.startsWith('{')) {
    const obj = JSON.parse(data);
    if (obj.type === 'session') onSessionId?.(obj.session_id);
    else if (obj.type === 'sources') onSources?.(obj.sources);
    else if (obj.error) throw new Error(obj.error);
    return;
  }

  try {
    onToken?.(JSON.parse(`"${data}"`));
  } catch {
    if (data) onToken?.(data);
  }
}
