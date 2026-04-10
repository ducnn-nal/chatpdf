'use client';

import { useEffect, useRef } from 'react';
import { X } from 'lucide-react';
import { Lang, LANG_META } from '@/lib/i18n';
import { useT } from '@/lib/I18nContext';

interface LanguagePickerProps {
  onClose: () => void;
}

const LANGS = Object.keys(LANG_META) as Lang[];

export function LanguagePicker({ onClose }: LanguagePickerProps) {
  const { lang, setLang } = useT();
  const ref = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const onDown = (e: MouseEvent) => {
      if (ref.current && !ref.current.contains(e.target as Node)) onClose();
    };
    const onKey = (e: KeyboardEvent) => { if (e.key === 'Escape') onClose(); };
    document.addEventListener('mousedown', onDown);
    document.addEventListener('keydown', onKey);
    return () => {
      document.removeEventListener('mousedown', onDown);
      document.removeEventListener('keydown', onKey);
    };
  }, [onClose]);

  const handleSelect = (l: Lang) => {
    setLang(l);
    onClose();
  };

  return (
    <div className='fixed inset-0 z-50 flex items-center justify-center bg-black/30'>
      <div
        ref={ref}
        className='bg-white rounded-2xl shadow-2xl w-[480px] max-h-[80vh] flex flex-col overflow-hidden'
      >
        {/* Header */}
        <div className='flex items-center justify-between px-5 py-4 border-b border-gray-100'>
          <span className='text-sm font-semibold text-gray-800'>Select language</span>
          <button
            onClick={onClose}
            className='p-1 rounded-lg text-gray-400 hover:text-gray-600 hover:bg-gray-100 transition-colors'
          >
            <X className='w-4 h-4' />
          </button>
        </div>

        {/* Grid */}
        <div className='overflow-y-auto p-3'>
          <div className='grid grid-cols-2 gap-0.5'>
            {LANGS.map((l) => {
              const { label, flag } = LANG_META[l];
              const active = lang === l;
              return (
                <button
                  key={l}
                  onClick={() => handleSelect(l)}
                  className={`flex items-center gap-2.5 px-4 py-2.5 rounded-xl text-sm text-left transition-colors ${
                    active
                      ? 'bg-gray-100 font-semibold text-gray-900'
                      : 'text-gray-700 hover:bg-gray-50'
                  }`}
                >
                  <span className='text-lg leading-none'>{flag}</span>
                  <span className='flex-1 truncate'>{label}</span>
                  {active && (
                    <svg className='w-4 h-4 text-gray-700 shrink-0' viewBox='0 0 16 16' fill='currentColor'>
                      <path d='M13.78 4.22a.75.75 0 0 1 0 1.06l-7.25 7.25a.75.75 0 0 1-1.06 0L2.22 9.28a.75.75 0 1 1 1.06-1.06L6 10.94l6.72-6.72a.75.75 0 0 1 1.06 0z' />
                    </svg>
                  )}
                </button>
              );
            })}
          </div>
        </div>
      </div>
    </div>
  );
}
