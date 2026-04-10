'use client';

import { useEffect, useState, useCallback, useRef } from 'react';
import { useRouter, usePathname } from 'next/navigation';
import {
  FileText,
  Plus,
  PenLine,
  ShieldCheck,
  Search,
  Monitor,
  Smartphone,
  ChevronDown,
  ChevronRight,
  Folder,
  X,
} from 'lucide-react';
import { Document, Folder as FolderType } from '@/lib/types';
import { documentsApi, foldersApi } from '@/lib/api';
import { useT } from '@/lib/I18nContext';

const TOOL_ICONS = [PenLine, ShieldCheck, Search, Search, Monitor, Smartphone];

const TEXT_THRESHOLD = 110;

export function Sidebar() {
  const router = useRouter();
  const pathname = usePathname();
  const { t } = useT();
  const asideRef = useRef<HTMLElement>(null);
  const [collapsed, setCollapsed] = useState(false);
  const [documents, setDocuments] = useState<Document[]>([]);
  const [folders, setFolders] = useState<FolderType[]>([]);
  const [foldersOpen, setFoldersOpen] = useState(true);
  const [chatsOpen, setChatsOpen] = useState(true);
  const [showNewFolder, setShowNewFolder] = useState(false);
  const [newFolderName, setNewFolderName] = useState('');
  const [creating, setCreating] = useState(false);

  useEffect(() => {
    const el = asideRef.current;
    if (!el) return;
    const ro = new ResizeObserver(([entry]) => {
      setCollapsed(entry.contentRect.width < TEXT_THRESHOLD);
    });
    ro.observe(el);
    return () => ro.disconnect();
  }, []);

  const load = useCallback(async () => {
    try {
      const [docs, fols] = await Promise.all([
        documentsApi.list(),
        foldersApi.list(),
      ]);
      setDocuments(docs.filter((d) => d.status === 'ready' && !d.folder_id));
      setFolders(fols);
    } catch {}
  }, []);

  useEffect(() => {
    load();
    const interval = setInterval(load, 5000);
    return () => clearInterval(interval);
  }, [load]);

  const activeDocId = pathname.startsWith('/documents/')
    ? pathname.split('/')[2]
    : null;
  const activeFolderId = pathname.startsWith('/folders/')
    ? pathname.split('/')[2]
    : null;

  const handleCreateFolder = async () => {
    const name = newFolderName.trim();
    if (!name) return;
    setCreating(true);
    try {
      const folder = await foldersApi.create(name);
      setFolders((prev) => [folder, ...prev]);
      setShowNewFolder(false);
      setNewFolderName('');
      router.push(`/folders/${folder.id}`);
    } catch {
    } finally {
      setCreating(false);
    }
  };

  return (
    <>
      <aside
        ref={asideRef}
        className='w-full flex flex-col bg-white border-r border-gray-200 h-full overflow-hidden'
      >
        <div className='flex-1 overflow-y-auto py-2'>
          {/* Chats section */}
          <div className='mb-1'>
            {!collapsed && (
              <button
                onClick={() => setChatsOpen(!chatsOpen)}
                className='w-full flex items-center gap-1 px-3 py-1.5 text-xs font-semibold text-gray-500 hover:text-gray-700 uppercase tracking-wide'
              >
                {chatsOpen ? (
                  <ChevronDown className='w-3 h-3' />
                ) : (
                  <ChevronRight className='w-3 h-3' />
                )}
                {t.sidebar.chats}
              </button>
            )}

            {(collapsed || chatsOpen) && (
              <div className='mt-0.5'>
                {documents.length === 0 && !collapsed ? (
                  <p className='px-4 py-1.5 text-xs text-gray-400'>
                    {t.sidebar.noDocs}
                  </p>
                ) : (
                  documents.map((doc) => (
                    <button
                      key={doc.id}
                      onClick={() => router.push(`/documents/${doc.id}`)}
                      title={doc.original_name}
                      className={`w-full flex items-center gap-2 py-2 text-left transition-colors ${collapsed ? 'justify-center px-2' : 'px-3'} ${
                        activeDocId === doc.id
                          ? 'bg-violet-50 text-violet-700'
                          : 'hover:bg-gray-50 text-gray-700'
                      }`}
                    >
                      <FileText className='w-3.5 h-3.5 shrink-0 text-gray-400' />
                      {!collapsed && (
                        <span className='text-xs truncate leading-tight'>
                          {doc.original_name}
                        </span>
                      )}
                    </button>
                  ))
                )}
              </div>
            )}
          </div>

          {/* Folders section */}
          {!collapsed && (
            <div className='mb-1'>
              <button
                onClick={() => setFoldersOpen(!foldersOpen)}
                className='w-full flex items-center gap-1 px-3 py-1.5 text-xs font-semibold text-gray-500 hover:text-gray-700 uppercase tracking-wide'
              >
                {foldersOpen ? (
                  <ChevronDown className='w-3 h-3' />
                ) : (
                  <ChevronRight className='w-3 h-3' />
                )}
                {t.sidebar.folders}
              </button>

              {foldersOpen && (
                <div className='mt-0.5'>
                  {folders.map((folder) => (
                    <button
                      key={folder.id}
                      onClick={() => router.push(`/folders/${folder.id}`)}
                      title={folder.name}
                      className={`w-full flex items-center gap-2 px-3 py-2 text-left transition-colors ${
                        activeFolderId === folder.id
                          ? 'bg-violet-50 text-violet-700'
                          : 'hover:bg-gray-50 text-gray-700'
                      }`}
                    >
                      <Folder className='w-3.5 h-3.5 shrink-0 text-amber-400' />
                      <span className='text-xs truncate leading-tight flex-1'>
                        {folder.name}
                      </span>
                      {folder.doc_count !== undefined &&
                        folder.doc_count > 0 && (
                          <span className='text-[10px] text-gray-400 shrink-0'>
                            {folder.doc_count}
                          </span>
                        )}
                    </button>
                  ))}

                  <button
                    onClick={() => setShowNewFolder(true)}
                    className='w-full flex items-center gap-2 px-3 py-1.5 text-xs text-gray-500 hover:bg-gray-50 transition-colors'
                  >
                    <Plus className='w-3 h-3' />
                    {t.sidebar.newFolder}
                  </button>
                </div>
              )}
            </div>
          )}

          {/* Divider */}
          {/* <div className='mx-3 my-2 border-t border-gray-100' /> */}

          {/* Tools section */}
          {/* <div>
            {!collapsed && (
              <p className='px-3 py-1.5 text-xs font-semibold text-gray-500 uppercase tracking-wide'>
                {t.sidebar.tools}
              </p>
            )}
            {t.sidebar.tools_list.map((label, i) => {
              const Icon = TOOL_ICONS[i];
              return (
                <button
                  key={label}
                  title={label}
                  className={`w-full flex items-center gap-2.5 py-2 text-xs text-gray-600 hover:bg-gray-50 hover:text-gray-900 transition-colors ${collapsed ? 'justify-center px-2' : 'px-3'}`}
                >
                  <Icon className='w-3.5 h-3.5 shrink-0 text-gray-400' />
                  {!collapsed && label}
                </button>
              );
            })}
          </div> */}
        </div>
      </aside>

      {/* New Folder Modal */}
      {showNewFolder && (
        <div className='fixed inset-0 z-50 flex items-center justify-center bg-black/40'>
          <div className='bg-white rounded-2xl shadow-2xl w-full max-w-sm mx-4 p-6'>
            <div className='flex items-center justify-between mb-4'>
              <h2 className='text-base font-semibold text-gray-900'>
                {t.folder.modalTitle}
              </h2>
              <button
                onClick={() => {
                  setShowNewFolder(false);
                  setNewFolderName('');
                }}
                className='p-1 rounded-lg hover:bg-gray-100 text-gray-400'
              >
                <X className='w-4 h-4' />
              </button>
            </div>

            <input
              autoFocus
              type='text'
              value={newFolderName}
              onChange={(e) => setNewFolderName(e.target.value)}
              onKeyDown={(e) => e.key === 'Enter' && handleCreateFolder()}
              placeholder={t.folder.namePlaceholder}
              className='w-full border border-gray-200 rounded-xl px-3 py-2 text-sm outline-none focus:border-violet-400 mb-4'
            />

            {/* Hint */}
            <div className='mb-4 p-3 bg-amber-50 border border-amber-100 rounded-xl text-xs text-amber-800'>
              <p className='font-medium mb-1'>{t.folder.modalHint}</p>
              <ul className='space-y-0.5 pl-3 list-disc'>
                {t.folder.modalBullets.map((b) => (
                  <li key={b}>{b}</li>
                ))}
              </ul>
            </div>

            <div className='flex gap-2'>
              <button
                onClick={() => {
                  setShowNewFolder(false);
                  setNewFolderName('');
                }}
                className='flex-1 py-2 rounded-xl border border-gray-200 text-sm text-gray-600 hover:bg-gray-50 transition-colors'
              >
                {t.folder.cancel}
              </button>
              <button
                onClick={handleCreateFolder}
                disabled={!newFolderName.trim() || creating}
                className='flex-1 py-2 rounded-xl bg-violet-600 hover:bg-violet-700 disabled:bg-gray-200 text-white text-sm font-medium transition-colors'
              >
                {t.folder.create}
              </button>
            </div>
          </div>
        </div>
      )}
    </>
  );
}
