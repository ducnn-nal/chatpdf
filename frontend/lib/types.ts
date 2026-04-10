export type Plan = "free" | "plus";

export interface User {
  id: string;
  email: string;
  name: string;
  avatar_url: string;
  provider: "local" | "google";
  plan: Plan;
  plan_expires_at?: string;
  created_at: string;
  updated_at: string;
}

export interface PlanLimits {
  maxFileMB: number;
  maxDocs: number | null;       // null = unlimited
  maxQuestions: number | null;  // null = unlimited
  premiumModel: boolean;
}

export interface Folder {
  id: string;
  user_id: string;
  name: string;
  doc_count?: number;
  created_at: string;
  updated_at: string;
}

export type DocumentStatus = "processing" | "ready" | "error";

export interface Document {
  id: string;
  user_id?: string;
  folder_id?: string;
  name: string;
  original_name: string;
  file_type: string;
  file_size: number;
  status: DocumentStatus;
  page_count: number;
  word_count: number;
  error_message?: string;
  created_at: string;
  updated_at: string;
}

export interface ChatSession {
  id: string;
  document_id: string;
  title: string;
  created_at: string;
  updated_at: string;
}

export interface SourceBBox {
  l: number;
  t: number;
  r: number;
  b: number;
}

export interface Source {
  chunk_id: string;
  block_id?: string;
  block_type?: string;
  document_id?: string;
  document_name?: string;
  content: string;
  page_number: number;
  page_start: number;
  /** Bounding box from Docling (PDF coordinate space, origin bottom-left). */
  bbox?: SourceBBox;
  score: number;
}

export interface Message {
  id: string;
  session_id: string;
  role: "user" | "assistant";
  content: string;
  sources?: Source[];
  feedback?: "like" | "dislike";
  created_at: string;
}

export interface QuizQuestion {
  question: string;
  options: string[];
  answer: string;
  explanation: string;
}

export interface QuizResponse {
  document_id: string;
  questions: QuizQuestion[];
}
