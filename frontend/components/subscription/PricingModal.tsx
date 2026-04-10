'use client';

import { useState } from 'react';
import { X, Check, Zap, Star } from 'lucide-react';
import { useT } from '@/lib/I18nContext';
import { useAuth } from '@/lib/AuthContext';
import { subscriptionApi } from '@/lib/api';

interface PricingModalProps {
  onClose: () => void;
  limitMessage?: string; // error message that triggered the modal
}

export function PricingModal({ onClose, limitMessage }: PricingModalProps) {
  const { t } = useT();
  const { user, refreshUser } = useAuth();
  const p = t.pricing;
  const isPlus = user?.plan === 'plus';

  const [billing, setBilling] = useState<'monthly' | 'yearly'>('monthly');
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const price = billing === 'yearly' ? p.yearlyPrice : p.monthlyPrice;

  const handleUpgrade = async () => {
    setLoading(true);
    setError(null);
    try {
      await subscriptionApi.upgrade(billing);
      await refreshUser();
      onClose();
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Failed to upgrade');
    } finally {
      setLoading(false);
    }
  };

  const handleCancel = async () => {
    if (!confirm(p.cancelConfirm)) return;
    setLoading(true);
    setError(null);
    try {
      await subscriptionApi.cancel();
      await refreshUser();
      onClose();
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Failed to cancel');
    } finally {
      setLoading(false);
    }
  };

  const freeFeatures = [
    p.features.fileSizeFree,
    p.features.docsFree,
    p.features.questionsFree,
    p.features.dailyMsgFree,
    p.features.sessionsFree,
    p.features.modelFree,
  ];

  const plusFeatures = [
    p.features.fileSizePlus,
    p.features.docsPlus,
    p.features.questionsPlus,
    p.features.dailyMsgPlus,
    p.features.sessionsPlus,
    p.features.modelPlus,
  ];

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center p-4 bg-black/50 backdrop-blur-sm">
      <div className="bg-white rounded-2xl shadow-2xl w-full max-w-lg relative">
        {/* Limit error banner */}
        {limitMessage && (
          <div className="flex items-start gap-2.5 px-5 py-3 bg-amber-50 border-b border-amber-200 rounded-t-2xl">
            <Zap className="w-4 h-4 text-amber-500 shrink-0 mt-0.5" />
            <p className="text-sm text-amber-800 font-medium">{limitMessage}</p>
          </div>
        )}
        {/* Header */}
        <div className="flex items-center justify-between px-6 pt-6 pb-4 border-b border-gray-100">
          <div>
            <h2 className="text-lg font-bold text-gray-900">{p.title}</h2>
            <p className="text-sm text-gray-500 mt-0.5">{p.subtitle}</p>
          </div>
          <button
            onClick={onClose}
            className="p-1.5 rounded-lg text-gray-400 hover:text-gray-600 hover:bg-gray-100 transition-colors"
          >
            <X className="w-4 h-4" />
          </button>
        </div>

        <div className="px-6 py-5 space-y-5">
          {/* Billing toggle */}
          {!isPlus && (
            <div className="flex items-center justify-center">
              <div className="flex items-center rounded-lg border border-gray-200 overflow-hidden text-sm font-medium">
                <button
                  onClick={() => setBilling('monthly')}
                  className={`px-4 py-2 transition-colors ${billing === 'monthly' ? 'bg-violet-600 text-white' : 'text-gray-500 hover:bg-gray-50'}`}
                >
                  {p.monthly}
                </button>
                <button
                  onClick={() => setBilling('yearly')}
                  className={`px-4 py-2 flex items-center gap-1.5 transition-colors ${billing === 'yearly' ? 'bg-violet-600 text-white' : 'text-gray-500 hover:bg-gray-50'}`}
                >
                  {p.yearly}
                  <span className={`text-xs px-1.5 py-0.5 rounded font-semibold ${billing === 'yearly' ? 'bg-white/20 text-white' : 'bg-green-100 text-green-700'}`}>
                    {p.yearlyBadge}
                  </span>
                </button>
              </div>
            </div>
          )}

          {/* Plans comparison */}
          <div className="grid grid-cols-2 gap-3">
            {/* Free */}
            <div className="rounded-xl border border-gray-200 p-4">
              <div className="flex items-center gap-2 mb-3">
                <div className="w-7 h-7 rounded-full bg-gray-100 flex items-center justify-center">
                  <Star className="w-3.5 h-3.5 text-gray-500" />
                </div>
                <div>
                  <p className="text-sm font-semibold text-gray-800">Free</p>
                  <p className="text-xs text-gray-400">$0 / month</p>
                </div>
              </div>
              <ul className="space-y-2">
                {freeFeatures.map((f) => (
                  <li key={f} className="flex items-start gap-2 text-xs text-gray-500">
                    <Check className="w-3.5 h-3.5 text-gray-400 mt-0.5 shrink-0" />
                    {f}
                  </li>
                ))}
              </ul>
            </div>

            {/* Plus */}
            <div className="rounded-xl border-2 border-violet-500 p-4 bg-violet-50">
              <div className="flex items-center gap-2 mb-3">
                <div className="w-7 h-7 rounded-full bg-violet-600 flex items-center justify-center">
                  <Zap className="w-3.5 h-3.5 text-white" />
                </div>
                <div>
                  <p className="text-sm font-semibold text-violet-900">Plus</p>
                  <p className="text-xs text-violet-600">
                    {price} {p.perMonth}
                  </p>
                </div>
              </div>
              <ul className="space-y-2">
                {plusFeatures.map((f) => (
                  <li key={f} className="flex items-start gap-2 text-xs text-violet-800">
                    <Check className="w-3.5 h-3.5 text-violet-600 mt-0.5 shrink-0" />
                    {f}
                  </li>
                ))}
              </ul>
            </div>
          </div>

          {billing === 'yearly' && !isPlus && (
            <p className="text-center text-xs text-gray-400">{p.billedYearly}</p>
          )}

          {error && (
            <p className="text-sm text-red-600 text-center">{error}</p>
          )}

          {/* CTA */}
          {isPlus ? (
            <div className="space-y-2">
              <div className="text-center text-sm font-semibold text-violet-700 py-2">
                {p.currentPlan}: Plus
              </div>
              <button
                onClick={handleCancel}
                disabled={loading}
                className="w-full py-2 rounded-xl border border-gray-200 text-sm text-gray-500 hover:bg-gray-50 transition-colors disabled:opacity-50"
              >
                {loading ? '...' : p.cancel}
              </button>
            </div>
          ) : (
            <button
              onClick={handleUpgrade}
              disabled={loading}
              className="w-full py-3 rounded-xl bg-violet-600 hover:bg-violet-700 text-white text-sm font-semibold flex items-center justify-center gap-2 transition-colors disabled:opacity-50"
            >
              <Zap className="w-4 h-4" />
              {loading ? '...' : p.upgrade}
            </button>
          )}
        </div>
      </div>
    </div>
  );
}
