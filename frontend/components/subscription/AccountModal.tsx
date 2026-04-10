'use client';

import { useEffect, useState, useRef } from 'react';
import { X, Mail, Zap, Star, LogOut } from 'lucide-react';
import { useT } from '@/lib/I18nContext';
import { useAuth } from '@/lib/AuthContext';
import { usageApi, DailyUsage } from '@/lib/api';

interface AccountModalProps {
  onClose: () => void;
  onUpgrade: () => void;
}

function UsageBar({ used, limit, label }: { used: number; limit: number; label: string }) {
  const pct = Math.min((used / limit) * 100, 100);
  const remaining = Math.max(limit - used, 0);
  const danger = pct >= 80;

  return (
    <div className="space-y-1.5">
      <div className="flex items-center justify-between text-xs">
        <span className="text-gray-600 font-medium">{label}</span>
        <span className={`font-semibold ${danger ? 'text-red-500' : 'text-gray-700'}`}>
          {remaining} / {limit}
        </span>
      </div>
      <div className="h-2 bg-gray-100 rounded-full overflow-hidden">
        <div
          className={`h-full rounded-full transition-all duration-500 ${
            danger ? 'bg-red-400' : pct >= 50 ? 'bg-amber-400' : 'bg-violet-500'
          }`}
          style={{ width: `${pct}%` }}
        />
      </div>
    </div>
  );
}

function Countdown({ resetsAt }: { resetsAt: string }) {
  const calcRemaining = () => {
    const diff = new Date(resetsAt).getTime() - Date.now();
    if (diff <= 0) return { h: 0, m: 0, s: 0 };
    const h = Math.floor(diff / 3600000);
    const m = Math.floor((diff % 3600000) / 60000);
    const s = Math.floor((diff % 60000) / 1000);
    return { h, m, s };
  };

  const [time, setTime] = useState(calcRemaining);
  const ref = useRef<ReturnType<typeof setInterval> | null>(null);

  useEffect(() => {
    ref.current = setInterval(() => setTime(calcRemaining()), 1000);
    return () => { if (ref.current) clearInterval(ref.current); };
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [resetsAt]);

  const pad = (n: number) => String(n).padStart(2, '0');

  return (
    <div className="flex items-center gap-1 font-mono text-sm font-semibold text-violet-600 tabular-nums">
      <span className="bg-violet-50 px-1.5 py-0.5 rounded">{pad(time.h)}</span>
      <span className="text-gray-400">:</span>
      <span className="bg-violet-50 px-1.5 py-0.5 rounded">{pad(time.m)}</span>
      <span className="text-gray-400">:</span>
      <span className="bg-violet-50 px-1.5 py-0.5 rounded">{pad(time.s)}</span>
    </div>
  );
}

export function AccountModal({ onClose, onUpgrade }: AccountModalProps) {
  const { t } = useT();
  const { user, logout } = useAuth();
  const a = t.account;
  const isPlus = user?.plan === 'plus';

  const [usage, setUsage] = useState<DailyUsage | null>(null);

  useEffect(() => {
    if (!isPlus) {
      usageApi.daily().then(setUsage).catch(() => null);
    }
  }, [isPlus]);

  const handleLogout = () => {
    logout();
    onClose();
    globalThis.location.href = '/login';
  };

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center p-4 bg-black/50 backdrop-blur-sm">
      <div className="bg-white rounded-2xl shadow-2xl w-full max-w-sm">
        {/* Header */}
        <div className="flex items-center justify-between px-5 pt-5 pb-3 border-b border-gray-100">
          <h2 className="text-base font-bold text-gray-900">{a.title}</h2>
          <button
            onClick={onClose}
            className="p-1.5 rounded-lg text-gray-400 hover:text-gray-600 hover:bg-gray-100 transition-colors"
          >
            <X className="w-4 h-4" />
          </button>
        </div>

        <div className="px-5 py-4 space-y-4">
          {/* Email */}
          <div className="flex items-center gap-3 py-2.5 px-3 bg-gray-50 rounded-xl">
            <Mail className="w-4 h-4 text-gray-400 shrink-0" />
            <div className="min-w-0">
              <p className="text-[11px] text-gray-400 font-medium">{a.email}</p>
              <p className="text-sm font-semibold text-gray-800 truncate">{user?.email}</p>
            </div>
          </div>

          {/* Plan */}
          <div className="flex items-center gap-3 py-2.5 px-3 bg-gray-50 rounded-xl">
            {isPlus ? (
              <Zap className="w-4 h-4 text-violet-600 shrink-0" />
            ) : (
              <Star className="w-4 h-4 text-gray-400 shrink-0" />
            )}
            <div>
              <p className="text-[11px] text-gray-400 font-medium">{a.plan}</p>
              <p className={`text-sm font-semibold ${isPlus ? 'text-violet-700' : 'text-gray-800'}`}>
                {isPlus ? a.planPlus : a.planFree}
              </p>
            </div>
          </div>

          {/* Daily usage — free only */}
          {!isPlus && usage && (
            <div className="border border-gray-200 rounded-xl p-4 space-y-3">
              <div className="flex items-center justify-between">
                <p className="text-xs font-semibold text-gray-700">{a.dailyUsage}</p>
                <Countdown resetsAt={usage.resets_at} />
              </div>

              <p className="text-[11px] text-gray-400">{a.resetsAt}</p>

              <UsageBar
                used={usage.messages_used}
                limit={usage.messages_limit}
                label={`${a.messages} ${a.remaining}`}
              />
              <UsageBar
                used={usage.sessions_used}
                limit={usage.sessions_limit}
                label={`${a.conversations} ${a.remaining}`}
              />
            </div>
          )}

          {/* Upgrade button — free only */}
          {!isPlus && (
            <button
              onClick={() => { onClose(); onUpgrade(); }}
              className="w-full py-2.5 rounded-xl bg-violet-600 hover:bg-violet-700 text-white text-sm font-semibold flex items-center justify-center gap-2 transition-colors"
            >
              <Zap className="w-4 h-4" />
              {a.upgradeBtn}
            </button>
          )}

          {/* Sign out */}
          <button
            onClick={handleLogout}
            className="w-full flex items-center justify-center gap-2 py-2 rounded-xl border border-gray-200 text-sm text-red-500 hover:bg-red-50 transition-colors"
          >
            <LogOut className="w-4 h-4" />
            {a.signOut}
          </button>
        </div>
      </div>
    </div>
  );
}
