'use client';

import { createContext, useContext, useEffect, useState, useCallback } from 'react';
import { User } from './types';

const API_BASE = process.env.NEXT_PUBLIC_API_URL || 'http://localhost:8080';

interface AuthContextValue {
  user: User | null;
  token: string | null;
  loading: boolean;
  login: (email: string, password: string) => Promise<void>;
  register: (email: string, password: string, name: string) => Promise<void>;
  logout: () => void;
  googleLoginURL: string;
  setTokenFromCallback: (token: string) => Promise<void>;
  refreshUser: () => Promise<void>;
}

const AuthContext = createContext<AuthContextValue | null>(null);

export function AuthProvider({ children }: { children: React.ReactNode }) {
  const [user, setUser] = useState<User | null>(null);
  const [token, setToken] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);

  const applyToken = useCallback(async (t: string) => {
    localStorage.setItem('auth_token', t);
    setToken(t);
    const res = await fetch(`${API_BASE}/api/auth/me`, {
      headers: { Authorization: `Bearer ${t}` },
    });
    if (!res.ok) throw new Error('Invalid token');
    const u: User = await res.json();
    setUser(u);
  }, []);

  // Restore session on mount
  useEffect(() => {
    const saved = localStorage.getItem('auth_token');
    if (saved) {
      applyToken(saved).catch(() => {
        localStorage.removeItem('auth_token');
        setUser(null);
        setToken(null);
      }).finally(() => setLoading(false));
    } else {
      setLoading(false);
    }
  }, [applyToken]);

  const login = async (email: string, password: string) => {
    const res = await fetch(`${API_BASE}/api/auth/login`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ email, password }),
    });
    const data = await res.json();
    if (!res.ok) throw new Error(data.error || 'Login failed');
    await applyToken(data.token);
  };

  const register = async (email: string, password: string, name: string) => {
    const res = await fetch(`${API_BASE}/api/auth/register`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ email, password, name }),
    });
    const data = await res.json();
    if (!res.ok) throw new Error(data.error || 'Registration failed');
    await applyToken(data.token);
  };

  const logout = () => {
    localStorage.removeItem('auth_token');
    setToken(null);
    setUser(null);
  };

  const setTokenFromCallback = async (t: string) => {
    await applyToken(t);
  };

  const refreshUser = useCallback(async () => {
    const saved = localStorage.getItem('auth_token');
    if (!saved) return;
    const res = await fetch(`${API_BASE}/api/auth/me`, {
      headers: { Authorization: `Bearer ${saved}` },
    });
    if (res.ok) setUser(await res.json());
  }, []);

  const googleLoginURL = `${API_BASE}/api/auth/google`;

  return (
    <AuthContext.Provider value={{ user, token, loading, login, register, logout, googleLoginURL, setTokenFromCallback, refreshUser }}>
      {children}
    </AuthContext.Provider>
  );
}

export function useAuth() {
  const ctx = useContext(AuthContext);
  if (!ctx) throw new Error('useAuth must be used inside AuthProvider');
  return ctx;
}
