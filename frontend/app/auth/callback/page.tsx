'use client';

import { Suspense, useEffect, useRef } from 'react';
import { useRouter, useSearchParams } from 'next/navigation';
import { useAuth } from '@/lib/AuthContext';
import { Loader2 } from 'lucide-react';

function CallbackHandler() {
  const { setTokenFromCallback } = useAuth();
  const router = useRouter();
  const params = useSearchParams();
  const handled = useRef(false);

  useEffect(() => {
    if (handled.current) return;
    handled.current = true;

    const token = params.get('token');
    if (!token) {
      router.replace('/login');
      return;
    }
    setTokenFromCallback(token)
      .then(() => router.replace('/'))
      .catch(() => router.replace('/login'));
  }, [params, router, setTokenFromCallback]);

  return (
    <div className='min-h-full flex items-center justify-center'>
      <Loader2 className='w-6 h-6 text-violet-600 animate-spin' />
    </div>
  );
}

export default function AuthCallbackPage() {
  return (
    <Suspense fallback={
      <div className='min-h-full flex items-center justify-center'>
        <Loader2 className='w-6 h-6 text-violet-600 animate-spin' />
      </div>
    }>
      <CallbackHandler />
    </Suspense>
  );
}
