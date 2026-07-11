import { createContext, useState, useCallback, ReactNode } from 'react'
import { Lang, t } from './translations'

const STORAGE_KEY = 'ssh_proxy_lang'

function getInitialLang(): Lang {
  const stored = localStorage.getItem(STORAGE_KEY)
  if (stored === 'en' || stored === 'zh') return stored
  // Detect browser language
  const nav = navigator.language.toLowerCase()
  return nav.startsWith('zh') ? 'zh' : 'en'
}

interface I18nContextValue {
  lang: Lang
  setLang: (l: Lang) => void
  tr: (key: string, vars?: Record<string, string | number>) => string
}

export const I18nContext = createContext<I18nContextValue>({
  lang: 'zh',
  setLang: () => {},
  tr: (k) => k,
})

export function I18nProvider({ children }: { children: ReactNode }) {
  const [lang, setLangState] = useState<Lang>(getInitialLang)

  const setLang = useCallback((l: Lang) => {
    setLangState(l)
    localStorage.setItem(STORAGE_KEY, l)
  }, [])

  const tr = useCallback((key: string, vars?: Record<string, string | number>) => {
    let text = t[lang][key]
    if (text === undefined) {
      // Fallback to en
      text = t.en[key]
      if (text === undefined) return key
    }
    if (vars) {
      Object.entries(vars).forEach(([k, v]) => {
        text = text.replace(`{${k}}`, String(v))
      })
    }
    return text
  }, [lang])

  return (
    <I18nContext.Provider value={{ lang, setLang, tr }}>
      {children}
    </I18nContext.Provider>
  )
}
