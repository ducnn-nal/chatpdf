'use client';

import { useState, useRef, useEffect } from 'react';
import { useRouter } from 'next/navigation';
import { Plus, Bell, Settings, Zap, User, LogOut, Globe } from 'lucide-react';
import { useT } from '@/lib/I18nContext';
import { useAuth } from '@/lib/AuthContext';
import { LANG_META } from '@/lib/i18n';
import { PricingModal } from '@/components/subscription/PricingModal';
import { AccountModal } from '@/components/subscription/AccountModal';
import { LanguagePicker } from '@/components/layout/LanguagePicker';

interface HeaderProps {
  docTitle?: string;
}

export function Header({ docTitle }: HeaderProps) {
  const router = useRouter();
  const { t, lang } = useT();
  const { user, logout } = useAuth();
  const [menuOpen, setMenuOpen] = useState(false);
  const [pricingOpen, setPricingOpen] = useState(false);
  const [accountOpen, setAccountOpen] = useState(false);
  const [langOpen, setLangOpen] = useState(false);
  const menuRef = useRef<HTMLDivElement>(null);

  // Close menu on outside click
  useEffect(() => {
    const onDown = (e: MouseEvent) => {
      if (menuRef.current && !menuRef.current.contains(e.target as Node)) {
        setMenuOpen(false);
      }
    };
    document.addEventListener('mousedown', onDown);
    return () => document.removeEventListener('mousedown', onDown);
  }, []);

  const handleLogout = () => {
    logout();
    router.replace('/login');
  };

  return (
    <>
      {pricingOpen && <PricingModal onClose={() => setPricingOpen(false)} />}
      {accountOpen && (
        <AccountModal
          onClose={() => setAccountOpen(false)}
          onUpgrade={() => setPricingOpen(true)}
        />
      )}
      {langOpen && <LanguagePicker onClose={() => setLangOpen(false)} />}
      <header className='h-11 shrink-0 flex items-center justify-between px-3 bg-white border-b border-gray-200 z-10'>
        {/* Left: logo + new */}
        <div className='flex items-center gap-2'>
          <button
            onClick={() => router.push('/')}
            className='flex items-center gap-1.5 font-bold text-gray-900 text-sm hover:text-violet-700 transition-colors'
          >
            <svg
              width='24'
              height='24'
              viewBox='0 0 32 32'
              fill='none'
              xmlns='http://www.w3.org/2000/svg'
            >
              <rect
                x='4'
                y='2'
                width='18'
                height='24'
                rx='2.5'
                fill='#7c3aed'
              />
              <path d='M18 2 L22 6 L18 6 Z' fill='#5b21b6' />
              <rect
                x='7'
                y='10'
                width='9'
                height='1.5'
                rx='0.75'
                fill='white'
                opacity='0.7'
              />
              <rect
                x='7'
                y='13.5'
                width='12'
                height='1.5'
                rx='0.75'
                fill='white'
                opacity='0.7'
              />
              <rect
                x='7'
                y='17'
                width='7'
                height='1.5'
                rx='0.75'
                fill='white'
                opacity='0.7'
              />
              <rect
                x='14'
                y='17'
                width='14'
                height='11'
                rx='3'
                fill='#a855f7'
              />
              <path d='M16 28 L14 31 L19 28 Z' fill='#a855f7' />
              <circle cx='18' cy='22.5' r='1.2' fill='white' />
              <circle cx='21' cy='22.5' r='1.2' fill='white' />
              <circle cx='24' cy='22.5' r='1.2' fill='white' />
            </svg>
            ChatPDF
          </button>

          <div className='w-px h-4 bg-gray-200 mx-1' />

          <button
            onClick={() => router.push('/')}
            className='flex items-center gap-1 px-2 py-1 text-xs rounded-lg border border-gray-200 hover:bg-gray-50 hover:border-violet-400 text-gray-600 transition-all font-medium'
          >
            <Plus className='w-3 h-3' />
            {t.header.new}
          </button>
        </div>

        {/* Center: doc title */}
        {docTitle && (
          <div className='flex-1 flex justify-center px-8 min-w-0'>
            <span className='text-xs text-gray-500 truncate max-w-md'>
              {docTitle}
            </span>
          </div>
        )}

        {/* Right: actions */}
        <div className='flex items-center gap-1'>
          {/* <button className='p-1.5 rounded-lg text-gray-400 hover:text-gray-600 hover:bg-gray-100 transition-colors'>
            <Bell className='w-4 h-4' />
          </button>
          <button className='p-1.5 rounded-lg text-gray-400 hover:text-gray-600 hover:bg-gray-100 transition-colors'>
            <Settings className='w-4 h-4' />
          </button> */}

          {/* Language picker button */}
          <button
            onClick={() => setLangOpen(true)}
            title={LANG_META[lang].label}
            className='flex items-center gap-1 p-1.5 rounded-lg text-gray-400 hover:text-gray-600 hover:bg-gray-100 transition-colors'
          >
            <Globe className='w-4 h-4' />
            <span className='text-xs font-medium hidden sm:block'>
              {LANG_META[lang].flag}
            </span>
          </button>

          {user ? (
            <>
              {user.plan !== 'plus' && (
                <button
                  onClick={() => setPricingOpen(true)}
                  className='flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-violet-600 hover:bg-violet-700 text-white text-xs font-semibold transition-colors ml-1'
                >
                  <Zap className='w-3.5 h-3.5' />
                  {t.header.upgrade}
                </button>
              )}
              {user.plan === 'plus' && (
                <button
                  onClick={() => setPricingOpen(true)}
                  className='flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-violet-100 hover:bg-violet-200 text-violet-700 text-xs font-semibold transition-colors ml-1'
                >
                  <Zap className='w-3.5 h-3.5' />
                  Plus
                </button>
              )}

              {/* User avatar + dropdown */}
              <div className='relative ml-1' ref={menuRef}>
                <button
                  onClick={() => setMenuOpen((o) => !o)}
                  className='w-7 h-7 rounded-full bg-violet-100 hover:bg-violet-200 flex items-center justify-center transition-colors overflow-hidden'
                  title={user.email}
                >
                  {user.avatar_url ? (
                    /* eslint-disable-next-line @next/next/no-img-element */
                    <img
                      src={user.avatar_url}
                      alt={user.name}
                      className='w-full h-full object-cover'
                    />
                  ) : (
                    <User className='w-4 h-4 text-violet-600' />
                  )}
                </button>

                {menuOpen && (
                  <div className='absolute right-0 top-9 w-52 bg-white rounded-xl shadow-lg border border-gray-200 py-1 z-50'>
                    <div className='px-3 py-2 border-b border-gray-100'>
                      <p className='text-xs font-semibold text-gray-800 truncate'>
                        {user.name || user.email}
                      </p>
                      <p className='text-xs text-gray-400 truncate'>
                        {user.email}
                      </p>
                    </div>
                    <button
                      onClick={() => {
                        setAccountOpen(true);
                        setMenuOpen(false);
                      }}
                      className='w-full flex items-center gap-2 px-3 py-2 text-xs text-gray-600 hover:bg-gray-50 transition-colors'
                    >
                      <User className='w-3.5 h-3.5' />
                      {t.header.accountInfo}
                    </button>
                    <button
                      onClick={handleLogout}
                      className='w-full flex items-center gap-2 px-3 py-2 text-xs text-red-500 hover:bg-red-50 transition-colors border-t border-gray-100'
                    >
                      <LogOut className='w-3.5 h-3.5' />
                      Sign out
                    </button>
                  </div>
                )}
              </div>
            </>
          ) : (
            <div className='flex items-center gap-1.5 ml-1'>
              <button
                onClick={() => router.push('/login')}
                className='px-3 py-1.5 rounded-lg border border-gray-200 text-xs font-medium text-gray-600 hover:bg-gray-50 transition-colors'
              >
                Sign in
              </button>
              <button
                onClick={() => router.push('/login?mode=register')}
                className='px-3 py-1.5 rounded-lg bg-violet-600 hover:bg-violet-700 text-white text-xs font-semibold transition-colors'
              >
                Sign up
              </button>
            </div>
          )}
        </div>
      </header>
    </>
  );
}
