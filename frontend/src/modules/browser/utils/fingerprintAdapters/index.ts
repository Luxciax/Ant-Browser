import * as legacy from './fingerprintChromium'
import { FINGERPRINT_CAPABILITIES } from '../fingerprintCapabilities'
import { clearcoteAdapter } from './clearcote'
import { CLEARCOTE_CONFIG_ARG, type FingerprintAdapter, type FingerprintBackend } from './types'

export * from './types'
export const fingerprintChromiumAdapter: FingerprintAdapter = {
  id: 'fingerprint-chromium', serialize: legacy.serialize, deserialize: legacy.deserialize,
  capabilities: FINGERPRINT_CAPABILITIES,
  validate: config => legacy.validateFingerprintArgs(legacy.serialize(config).filter(arg => !arg.startsWith('--ant-'))),
}
const genericFlags = new Set(['--lang', '--accept-lang', '--window-size', '--disable-non-proxied-udp', '--webrtc-ip-handling-policy'])
export const genericChromiumAdapter: FingerprintAdapter = {
  id: 'generic-chromium', deserialize: legacy.deserialize,
  serialize: config => legacy.serialize(config).filter(arg => genericFlags.has(arg.split('=')[0])),
  capabilities: [], validate: () => ({ valid: true, issues: [] }),
}
export function getFingerprintAdapter(backend: FingerprintBackend = 'fingerprint-chromium'): FingerprintAdapter {
  if (backend === 'clearcote') return clearcoteAdapter
  return backend === 'generic-chromium' ? genericChromiumAdapter : fingerprintChromiumAdapter
}
export function resolveFingerprintBackend(cores: { coreId: string; isDefault: boolean; fingerprintBackend?: string }[], coreId: string): FingerprintBackend {
  const core = cores.find(item => item.coreId === coreId) || cores.find(item => item.isDefault) || cores[0]
  return core?.fingerprintBackend === 'clearcote' || core?.fingerprintBackend === 'generic-chromium' ? core.fingerprintBackend : 'fingerprint-chromium'
}
// A read-only preview may fall back to raw flags. Editing must never replace
// damaged or ambiguous metadata with a newly serialized default profile.
export function storedProfileIssue(args: string[]): string {
  const entries = args.filter(arg => arg.startsWith(CLEARCOTE_CONFIG_ARG))
  if (!entries.length) return ''
  if (entries.length > 1) return '检测到多份设备配置，已暂停编辑以保留原始数据。'
  try {
    const data = JSON.parse(entries[0].slice(CLEARCOTE_CONFIG_ARG.length))
    if (!data || typeof data !== 'object' || Array.isArray(data)) throw new Error()
    if (data.mode && !['auto', 'manual', 'profile'].includes(data.mode)) throw new Error()
    const ref = data.fingerprintProfile
    if (ref != null && (ref.source !== 'file' || typeof ref.filePath !== 'string' || !ref.filePath.trim())) throw new Error()
    return ''
  } catch {
    return '已保存的设备配置无法解析，已暂停编辑。请从备份恢复原配置。'
  }
}

export function storeFingerprintConfig(adapter: FingerprintAdapter, config: legacy.FingerprintConfig): string[] {
  const args = adapter.serialize(config)
  if (adapter.id === 'generic-chromium') return legacy.serialize(config)
  if (adapter.id !== 'clearcote') return args
  const { unknownArgs: _unknownArgs, ...stored } = config
  return [...args, CLEARCOTE_CONFIG_ARG + JSON.stringify(stored)]
}
