import type { BrowserCore, BrowserCoreDetectBackendResult, BrowserCoreExtended, BrowserCoreInput, BrowserCoreValidateResult } from '../types'
import { getBindings, getMockCores, setMockCores } from './runtime'

export async function fetchBrowserCores(): Promise<BrowserCore[]> {
  const bindings: any = await getBindings()
  if (bindings?.BrowserCoreList) {
    return (await bindings.BrowserCoreList()) || []
  }
  return getMockCores()
}

export async function saveBrowserCore(input: BrowserCoreInput): Promise<boolean> {
  const bindings: any = await getBindings()
  if (bindings?.BrowserCoreSave) {
    await bindings.BrowserCoreSave(input)
    return true
  }

  const nextCores = [...getMockCores()]
  const existing = nextCores.find(core => core.coreId === input.coreId)
  const normalized: BrowserCore = { ...input, fingerprintBackend: input.fingerprintBackend === 'auto' ? existing?.fingerprintBackend || 'generic-chromium' : input.fingerprintBackend }
  const index = nextCores.findIndex((core) => core.coreId === input.coreId)
  if (index >= 0) {
    nextCores[index] = normalized
  } else {
    nextCores.push({ ...normalized, coreId: input.coreId || `core-${Date.now()}` })
  }
  setMockCores(nextCores)
  return true
}

export async function deleteBrowserCore(coreId: string): Promise<boolean> {
  const bindings: any = await getBindings()
  if (bindings?.BrowserCoreDelete) {
    await bindings.BrowserCoreDelete(coreId)
    return true
  }
  setMockCores(getMockCores().filter((core) => core.coreId !== coreId))
  return true
}

export async function setDefaultBrowserCore(coreId: string): Promise<boolean> {
  const bindings: any = await getBindings()
  if (bindings?.BrowserCoreSetDefault) {
    await bindings.BrowserCoreSetDefault(coreId)
    return true
  }
  setMockCores(getMockCores().map((core) => ({ ...core, isDefault: core.coreId === coreId })))
  return true
}

export async function validateBrowserCorePath(corePath: string): Promise<BrowserCoreValidateResult> {
  const bindings: any = await getBindings()
  if (bindings?.BrowserCoreValidate) {
    return (await bindings.BrowserCoreValidate(corePath)) || { valid: false, message: '验证失败' }
  }
  return { valid: true, message: '路径有效（模拟）' }
}

export async function fetchCoreExtendedInfo(): Promise<BrowserCoreExtended[]> {
  const bindings: any = await getBindings()
  if (bindings?.BrowserCoreExtendedInfo) {
    return (await bindings.BrowserCoreExtendedInfo()) || []
  }
  return []
}

export async function scanBrowserCores(): Promise<BrowserCore[]> {
  const bindings: any = await getBindings()
  if (bindings?.BrowserCoreScan) {
    return (await bindings.BrowserCoreScan()) || []
  }
  return getMockCores()
}

export async function importLocalBrowserCore(): Promise<BrowserCore | null> {
  const bindings: any = await getBindings()
  if (bindings?.BrowserCoreImportLocal) {
    return (await bindings.BrowserCoreImportLocal()) || null
  }
  return null
}

export async function BrowserCoreDownload(coreName: string, url: string, proxyConfig?: string): Promise<boolean> {
  const bindings: any = await getBindings()
  if (bindings?.BrowserCoreDownload) {
    await bindings.BrowserCoreDownload(coreName, url, proxyConfig || '')
    return true
  }
  return true
}

export async function redownloadBrowserCore(coreId: string, url: string, proxyConfig?: string): Promise<boolean> {
  const bindings: any = await getBindings()
  if (bindings?.BrowserCoreRedownload) {
    await bindings.BrowserCoreRedownload(coreId, url, proxyConfig || '')
    return true
  }
  return true
}

export async function openCorePath(corePath: string): Promise<boolean> {
  const bindings: any = await getBindings()
  if (bindings?.OpenCorePath) {
    await bindings.OpenCorePath(corePath)
    return true
  }
  return false
}

export async function detectBrowserCoreBackend(coreId: string): Promise<BrowserCoreDetectBackendResult> {
  const bindings: any = await getBindings()
  if (bindings?.BrowserCoreDetectBackend) {
    return await bindings.BrowserCoreDetectBackend(coreId)
  }
  return { coreId, fingerprintBackend: 'generic-chromium', provider: 'unknown', message: '当前环境不支持内核探测（模拟）' }
}

export async function detectBrowserCorePathBackend(corePath: string): Promise<BrowserCoreDetectBackendResult> {
  const bindings: any = await getBindings()
  if (bindings?.BrowserCoreDetectPathBackend) {
    return await bindings.BrowserCoreDetectPathBackend(corePath)
  }
  return { fingerprintBackend: 'generic-chromium', provider: 'unknown', message: '当前环境不支持内核探测（模拟）' }
}

export async function importFingerprintProfile(): Promise<{filePath: string} | null> {
  const bindings = await getBindings()
  if (!bindings?.BrowserFingerprintProfileImport) throw new Error('请在桌面应用中导入 Profile JSON')
  return await bindings.BrowserFingerprintProfileImport()
}
