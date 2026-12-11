export type AMapNamespace = any

declare global {
  interface Window {
    AMap?: AMapNamespace
    _AMapSecurityConfig?: {
      securityJsCode?: string
    }
  }
}

let loader: Promise<AMapNamespace> | null = null

export function loadAMap(key: string, securityCode?: string): Promise<AMapNamespace> {
  if (window.AMap) {
    return Promise.resolve(window.AMap)
  }
  if (loader) {
    return loader
  }

  if (securityCode) {
    window._AMapSecurityConfig = { securityJsCode: securityCode }
  }

  loader = new Promise((resolve, reject) => {
    const script = document.createElement('script')
    script.id = 'xtesla-amap-script'
    script.async = true
    script.src = `https://webapi.amap.com/maps?v=2.0&key=${encodeURIComponent(key)}`
    script.onload = () => {
      if (window.AMap) {
        resolve(window.AMap)
        return
      }
      loader = null
      reject(new Error(t('error.amapMissing')))
    }
    script.onerror = () => {
      loader = null
      reject(new Error(t('error.amapFailed')))
    }
    document.head.appendChild(script)
  })

  return loader
}
import { t } from './i18n'
