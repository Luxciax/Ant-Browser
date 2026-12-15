import { getBindings } from './runtime'

export type FingerprintPreset =
  | 'legacy_passthrough'
  | 'registration_stealth'
  | 'balanced'
  | 'high_isolation'

export interface ProxyGeoSyncConfig {
  timezone: boolean
  language: boolean
  geolocation: boolean
  webrtc_ip: boolean
}

export interface FingerprintTemplateRecord {
  templateId: string
  sourceProduct: string
  format: string
  pool: string
  osFamily: string
  osVersion: string
  browserBrand: string
  browserMajor: number
  cpuCores: number
  deviceMemory: number
  screenWidth: number
  screenHeight: number
  scaleFactor: number
  gpuVendor: string
  gpuRenderer: string
  gpuVendorFamily: string
  fontsCount: number
  coreSignature: string
  excludeReason: string
  compiledProfilePath: string
  importedAt: string
  updatedAt: string
  assignedCount: number
}

export interface FingerprintTemplateFilter {
  pool?: string
  sourceProduct?: string
  osFamily?: string
  browserBrand?: string
  gpuVendorFamily?: string
  search?: string
  deduplicate?: boolean
  onlyUnused?: boolean
  limit?: number
  offset?: number
}

export interface FingerprintTemplateListResult {
  items: FingerprintTemplateRecord[]
  total: number
  hostGpuVendor: string
  hostGpuNames?: string[]
}

export interface FingerprintTemplateStats {
  total: number
  p0Count: number
  p1Count: number
  excludedCount: number
  uniqueP0Count: number
  bySource: Record<string, number>
  byGpuVendor: Record<string, number>
}

export interface FingerprintTemplateImportSummary {
  directory: string
  totalScanned: number
  p0Imported: number
  p1Imported: number
  excludedCount: number
  uniqueP0Count: number
  appleFontsRemoved: number
  fontsSynthesized: number
  hostScreensRemapped: number
  versionsAligned: number
  issues?: Array<{
    path: string
    template_id?: string
    message: string
  }>
}

export interface ProfilePersonaBindingView {
  profileId: string
  isLegacy: boolean
  templateId?: string
  preset: FingerprintPreset
  compiledProfilePath?: string
  proxyGeoSync: ProxyGeoSyncConfig
  lockTemplateVersion: boolean
  preserveHostGpu: boolean
  updatedAt?: string
}

export interface ApplyFingerprintTemplateRequest {
  profileId: string
  templateId: string
  preset: FingerprintPreset
  proxyGeoSync: ProxyGeoSyncConfig
  lockTemplateVersion?: boolean
  preserveHostGpu?: boolean
  forceTemplateGpu?: boolean
  forceSpoofScreen?: boolean
}

export interface AssignRandomTemplateRequest {
  profileId: string
  pool?: string
  osFamily?: string
  preset: FingerprintPreset
  proxyGeoSync: ProxyGeoSyncConfig
  lockTemplateVersion?: boolean
  preserveHostGpu?: boolean
}

export interface ApplyFingerprintTemplateResult {
  profile?: {
    fingerprintArgs?: string[]
  }
  binding: ProfilePersonaBindingView
  backend: string
  encodedLen?: number
  appliedFields?: string[]
  degradedFields?: string[]
  warnings?: string[]
}

type FingerprintRpcMap = {
  BrowserFingerprintTemplatePickAndImportDir: (
  ) => Promise<FingerprintTemplateImportSummary | null>

  BrowserFingerprintTemplateImportDir: (
    dirPath: string
  ) => Promise<FingerprintTemplateImportSummary>

  BrowserFingerprintTemplateList: (
    filter: FingerprintTemplateFilter
  ) => Promise<FingerprintTemplateListResult>

  BrowserFingerprintTemplateStats: () => Promise<FingerprintTemplateStats>

  BrowserFingerprintTemplateDelete: (
    templateId: string
  ) => Promise<void>

  BrowserFingerprintTemplateClearAll: () => Promise<void>

  BrowserProfileGetPersonaBinding: (
    profileId: string
  ) => Promise<ProfilePersonaBindingView>

  BrowserProfileApplyFingerprintTemplate: (
    req: ApplyFingerprintTemplateRequest
  ) => Promise<ApplyFingerprintTemplateResult>

  BrowserProfileAssignRandomTemplate: (
    req: AssignRandomTemplateRequest
  ) => Promise<ApplyFingerprintTemplateResult>

  BrowserProfileClearPersonaBinding: (
    profileId: string
  ) => Promise<void>
}

async function getFingerprintRpc<K extends keyof FingerprintRpcMap>(
  methodName: K
): Promise<FingerprintRpcMap[K]> {
  const bindings = await getBindings()

  if (!bindings) {
    throw new Error(
      `设备模板库服务不可用：未检测到 Wails 运行环境，无法调用 ${methodName}。请在桌面客户端中使用此功能。`
    )
  }

  const rpcBindings = bindings as unknown as Partial<FingerprintRpcMap>
  const method = rpcBindings[methodName]

  if (typeof method !== 'function') {
    throw new Error(
      `设备模板库接口不存在：${methodName}。请确认后端已注册该方法，并更新 Wails 绑定。`
    )
  }

  return method.bind(bindings) as FingerprintRpcMap[K]
}

export async function pickAndImportFingerprintTemplateDir(): Promise<
  FingerprintTemplateImportSummary | null
> {
  return (await getFingerprintRpc(
    'BrowserFingerprintTemplatePickAndImportDir'
  ))()
}

export async function importFingerprintTemplateDir(
  dirPath: string
): Promise<FingerprintTemplateImportSummary> {
  const directory = dirPath.trim()

  if (!directory) {
    throw new Error('请输入有效的本地模板目录路径。')
  }

  return (await getFingerprintRpc(
    'BrowserFingerprintTemplateImportDir'
  ))(directory)
}

export async function fetchFingerprintTemplates(
  filter: FingerprintTemplateFilter
): Promise<FingerprintTemplateListResult> {
  return (await getFingerprintRpc('BrowserFingerprintTemplateList'))(filter)
}

export async function fetchFingerprintTemplateStats(): Promise<FingerprintTemplateStats> {
  return (await getFingerprintRpc('BrowserFingerprintTemplateStats'))()
}

export async function deleteFingerprintTemplate(
  templateId: string
): Promise<void> {
  await (await getFingerprintRpc('BrowserFingerprintTemplateDelete'))(templateId)
}

export async function clearFingerprintTemplates(): Promise<void> {
  await (await getFingerprintRpc('BrowserFingerprintTemplateClearAll'))()
}

export async function fetchProfilePersonaBinding(
  profileId: string
): Promise<ProfilePersonaBindingView> {
  return (await getFingerprintRpc('BrowserProfileGetPersonaBinding'))(profileId)
}

export async function applyFingerprintTemplate(
  req: ApplyFingerprintTemplateRequest
): Promise<ApplyFingerprintTemplateResult> {
  return (await getFingerprintRpc('BrowserProfileApplyFingerprintTemplate'))(req)
}

export async function assignRandomFingerprintTemplate(
  req: AssignRandomTemplateRequest
): Promise<ApplyFingerprintTemplateResult> {
  return (await getFingerprintRpc('BrowserProfileAssignRandomTemplate'))(req)
}

export async function clearProfilePersonaBinding(
  profileId: string
): Promise<void> {
  await (await getFingerprintRpc('BrowserProfileClearPersonaBinding'))(profileId)
}
