"use client";

import React, { createContext, useContext, useState, useEffect, useMemo } from "react";
import { Lang, LANG_META, translations, Translations } from "./i18n";

const VALID_LANGS = new Set<string>(Object.keys(LANG_META));

interface I18nContextValue {
  lang: Lang;
  setLang: (lang: Lang) => void;
  t: Translations;
}

const I18nContext = createContext<I18nContextValue | null>(null);

const STORAGE_KEY = "chatpdf_lang";

export function I18nProvider({ children }: { readonly children: React.ReactNode }) {
  const [lang, setLangState] = useState<Lang>("en");

  useEffect(() => {
    const saved = localStorage.getItem(STORAGE_KEY);
    if (saved && VALID_LANGS.has(saved)) {
      setLangState(saved as Lang);
    }
  }, []);

  const value = useMemo<I18nContextValue>(() => {
    const setLang = (l: Lang) => {
      setLangState(l);
      localStorage.setItem(STORAGE_KEY, l);
    };
    // BCP-47 codes with hyphens are stored as underscores in the translations object
    const key = lang.replaceAll("-", "_");
    const t = (translations as Record<string, Translations>)[key] ?? translations["en"];
    return { lang, setLang, t };
  }, [lang]);

  return (
    <I18nContext.Provider value={value}>
      {children}
    </I18nContext.Provider>
  );
}

export function useT() {
  const ctx = useContext(I18nContext);
  if (!ctx) throw new Error("useT must be used inside I18nProvider");
  return ctx;
}
