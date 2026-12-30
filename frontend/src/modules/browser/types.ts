export interface BrowserProfile {
  profileId: string
  profileName: string
  userDataDir: string
  coreId: string
  restoreLastSession?: '' | 'enabled' | 'disabled' | string
  fingerprintArgs: string[]
  proxyId: string
  proxyConfig: string
  proxyBindSourceId?: string
  proxyBindSourceUrl?: string
  proxyBindName?: string
  proxyBindUpdatedAt?: string
  memoryLimitMb: number
  launchArgs: string[]
  lastLaunchArgs?: string[]
  tags: string[]
  keywords: string[]
  groupId?: string
  runtimeState?: 'stopped' | 'starting' | 'running' | 'stopping' | 'failed' | string
  running: boolean
  debugPort: number
  debugReady: boolean
  pid: number
  runtimeWarning: string
  lastError: string
  createdAt: string
  updatedAt: string
  deletedAt?: string
  lastStartAt?: string
  lastStopAt?: string
  launchCode?: string
  windowMarkerCode?: string
}

export interface BrowserProfileInput {
  profileName: string
  userDataDir: string
  coreId: string
  restoreLastSession?: '' | 'enabled' | 'disabled' | string
  fingerprintArgs: string[]
  proxyId: string
  proxyConfig: string
  memoryLimitMb: number
  launchArgs: string[]
  tags: string[]
  keywords: string[]
  groupId?: string
}

export interface BrowserFingerprintContextInfo {
  applicable: boolean
  executed: boolean
  language: string
  languages: string[]
  timezone: string
  hardwareConcurrency: number
  platform: string
  userAgent: string
  error?: string
}

export interface BrowserFingerprintRuntimeInfo {
  worker?: BrowserFingerprintContextInfo
  iframe?: BrowserFingerprintContextInfo
  sharedWorker?: BrowserFingerprintContextInfo
  serviceWorker?: { applicable: boolean; executed: boolean; error?: string }
  availWidth: number
  availHeight: number
  language: string
  languages: string[]
  timezone: string
  hardwareConcurrency: number
  deviceMemory: number
  maxTouchPoints: number
  doNotTrack: string
  mediaDeviceCount: number
  platform: string
  userAgent: string
  userAgentData: string
  webdriver: boolean
  screenWidth: number
  screenHeight: number
  colorDepth: number
  innerWidth: number
  innerHeight: number
  outerWidth: number
  outerHeight: number
  devicePixelRatio: number
  webglVendor: string
  webglRenderer: string
  canvasHash: string
  audioHash: string
  clientRectsHash: string
  plugins: string[]
}

export interface BrowserFingerprintExpectedInfo {
  screenWidth?: string
  screenHeight?: string
  availWidth?: string
  availHeight?: string
  devicePixelRatio?: string
  language: string
  acceptLanguage: string
  timezone: string
  hardwareConcurrency: string
  deviceMemory: string
  colorDepth: string
  touchPoints: string
  windowSize: string
  brand: string
  brandVersion: string
  platform: string
  platformVersion: string
  seed: string
  disableSpoofing: string
  webrtcPolicy: string
  doNotTrack: string
  mediaDevices: string
  canvasNoise: string
  audioNoise: string
  clientRectsNoise: string
  fontList: string
  webglVendor: string
  webglRenderer: string
}

export interface BrowserFingerprintCheckResult {
  status?: 'passed_basic' | 'mismatch' | 'unverified'
  issues?: string[]
  limitations?: string[]
  profileId: string
  runtime: BrowserFingerprintRuntimeInfo
  expected: BrowserFingerprintExpectedInfo
}

export interface BrowserFingerprintCapabilityRow {
  capability: string
  status: string
  inputArg: string
  runtimeArg: string
  action: string
  note: string
}

export interface BrowserFingerprintCapabilityReport {
  fingerprintBackend?: string
  profileId: string
  coreId: string
  coreName: string
  chromeVersion: string
  chromeMajor: number
  versionStatus: string
  rawArgs: string[]
  launchArgs: string[]
  rows: BrowserFingerprintCapabilityRow[]
  warnings: string[]
}

export interface BrowserProfilePackageExportResult {
  cancelled: boolean
  zipPath: string
  profileCount: number
  fileCount: number
  portableLoginCount?: number
  warnings?: string[]
  message: string
}

export interface BrowserProfilePackageExportOptions {
  portableLogin: boolean
  migrationPassword: string
}

export interface BrowserProfilePackageImportResult {
  cancelled: boolean
  importedCount: number
  createdCount?: number
  overwrittenCount?: number
  renamedCount?: number
  profileMappings: Record<string, string>
  warnings?: string[]
  message: string
}

export type BrowserProfilePackageImportActionMode = 'new' | 'overwrite' | 'rename'

export interface BrowserProfilePackageImportAction {
  sourceProfileId: string
  sourceIndex: number
  mode: BrowserProfilePackageImportActionMode
  profileName?: string
}

export interface BrowserProfilePackageImportConflict {
  sourceProfileId: string
  sourceProfileName: string
  targetProfileId: string
  targetProfileName: string
  matchType: 'profileId' | 'profileName' | string
  targetRunning: boolean
  targetDeleted: boolean
  ambiguous: boolean
  targetMatches: number
  sourceTargetCollision: boolean
  sourceNameCollision: boolean
}

export interface BrowserProfilePackageImportPreviewProfile {
  sourceIndex: number
  sourceProfileId: string
  sourceProfileName: string
  targetProfileId: string
  targetProfileName: string
  matchType: 'profileId' | 'profileName' | string
  targetRunning: boolean
  targetDeleted: boolean
  ambiguous: boolean
  targetMatches: number
  sourceTargetCollision: boolean
  sourceNameCollision: boolean
  suggestedAction: BrowserProfilePackageImportActionMode
  suggestedProfileName: string
  canOverwrite: boolean
}

export interface BrowserProfilePackageImportPreview {
  cancelled: boolean
  zipPath: string
  profileCount: number
  conflictCount: number
  canOverwrite: boolean
  profiles: BrowserProfilePackageImportPreviewProfile[]
  conflicts: BrowserProfilePackageImportConflict[]
  portableLogin?: boolean
  portableLoginCount?: number
  requiresMigrationPassword?: boolean
  message: string
}

export type BrowserProfileCopyMode = 'auto_fingerprint' | 'regular'

export type BrowserProfileAutomationTarget =
  | 'seed'
  | 'identity'
  | 'locale'
  | 'screen'
  | 'hardware'
  | 'render'
  | 'fonts'
  | 'network'
  | 'devices'

export interface BrowserProfileCopyOptions {
  mode: BrowserProfileCopyMode
  automationTargets: BrowserProfileAutomationTarget[]
}

export interface BrowserTab {
  tabId: string
  title: string
  url: string
  active: boolean
}

export type BrowserDiagnosticsMode = 'off' | 'light' | 'full'

export interface BrowserSettings {
  userDataRoot: string
  defaultFingerprintArgs: string[]
  defaultLaunchArgs: string[]
  defaultStartUrls: string[]
  lightStartEnabled: boolean
  restoreLastSession: boolean
  startReadyTimeoutMs: number
  startStableWindowMs: number
  // xray 表示 Xray + sing-box 组合连接栈；mihomo 表示独立 Mihomo 连接栈。
  defaultConnectorType: 'xray' | 'mihomo' | string
  diagnosticsMode?: BrowserDiagnosticsMode | string
}

export interface ProxyCheckTarget {
  id: string
  name: string
  type: string
  url: string
  parser?: string
  timeoutMs?: number
  expectedStatus?: number[]
}

export interface ProxyCheckSettings {
  bridgeStartTimeoutMs: number
  speedTargetId: string
  ipHealthTargetId: string
  targets: ProxyCheckTarget[]
}

export interface BrowserCore {
  fingerprintBackend?: 'fingerprint-chromium' | 'clearcote' | 'generic-chromium' | ''
  coreId: string
  coreName: string
  corePath: string
  isDefault: boolean
}

export interface BrowserCoreInput {
  fingerprintBackend?: 'fingerprint-chromium' | 'clearcote' | 'generic-chromium' | '' | 'auto'
  coreId: string
  coreName: string
  corePath: string
  isDefault: boolean
}

export interface BrowserCoreValidateResult {
  valid: boolean
  message: string
}

export interface BrowserCoreDetectBackendResult {
  coreId?: string
  fingerprintBackend: 'fingerprint-chromium' | 'clearcote' | 'generic-chromium' | ''
  provider: string
  message: string
}

export interface BrowserProxy {
  proxyId: string
  proxyName: string
  proxyConfig: string
  preferredKernel?: 'auto' | 'xray' | 'sing-box' | 'mihomo' | string
  dnsServers?: string
  groupName?: string
  sourceId?: string
  sourceUrl?: string
  sourceNamePrefix?: string
  sourceAutoRefresh?: boolean
  sourceRefreshIntervalM?: number
  sourceLastRefreshAt?: string
  lastLatencyMs?: number
  lastTestOk?: boolean
  lastTestedAt?: string
  lastIPHealthJson?: string
}

export interface ProxyIPHealthResult {
  proxyId: string
  ok: boolean
  source: string
  error: string
  ip: string
  fraudScore: number
  isResidential: boolean
  isBroadcast: boolean
  country: string
  region: string
  city: string
  asOrganization: string
  rawData: Record<string, any>
  updatedAt: string
}


export interface ProxyCoreDownloadProgress {
  core: string
  goos: string
  goarch: string
  phase: string
  progress: number
  message: string
}

export interface ProxyCoreStatusResult {
  core: string
  goos: string
  goarch: string
  installed: boolean
  configured: boolean
  active: boolean
  binaryPath: string
  source: string
  message: string
}

export interface ProxyCoreDownloadInfoResult {
  core: string
  goos: string
  goarch: string
  version: string
  repo: string
  releaseUrl: string
  downloadUrl: string
  assetName: string
  installDir: string
  binaryName: string
  message: string
}

export interface ProxyBridgeWarmupResult {
  proxyId: string
  ok: boolean
  engine: string
  socksUrl: string
  latencyMs: number
  error: string
}

export interface ProxySpeedTestResult {
  proxyId: string
  ok: boolean
  latencyMs: number
  engine?: string
  error: string
}


export interface ProxyLocationOption {
  label: string
  timezone: string
  lang: string
}

export interface ProxyLocationResolveResult {
  proxyId: string
  ok: boolean
  auto: boolean
  source: string
  error: string
  ip: string
  country: string
  region: string
  city: string
  timezone: string
  lang: string
  health?: ProxyIPHealthResult
  alternates?: ProxyLocationOption[]
  resolvedAt: string
}

export interface BrowserCoreExtended {
  coreId: string
  chromeVersion: string
  instanceCount: number
}

export interface BrowserExtension {
  extensionId: string
  name: string
  version: string
  description: string
  iconDataUrl: string
  manifestJson: string
  sourceUrl: string
  installDir: string
  installMode: string
  packagePath: string
  packageHash: string
  enabled: boolean
  defaultInstall: boolean
  installedAt: string
  updatedAt: string
}

export interface BrowserExtensionLookupResult {
  extensionId: string
  name: string
  version: string
  description: string
  storeUrl: string
  installable: boolean
  message: string
}

export interface BrowserExtensionSearchResult {
  extensionId: string
  name: string
  storeUrl: string
  iconUrl: string
}

export interface BrowserProfileExtensionSettings {
  profileId: string
  configured: boolean
  extensionIds: string[]
  updatedAt: string
}

export interface CookieInfo {
  name: string
  value: string
  domain: string
  path: string
  expires: number
  httpOnly: boolean
  secure: boolean
  sameSite: string
}

export interface SnapshotInfo {
  snapshotId: string
  profileId: string
  name: string
  sizeMB: number
  createdAt: string
}

export interface BrowserBookmark {
  name: string
  url: string
  openOnStart?: boolean
}

export interface BookmarkSyncResult {
  total: number
  synced: number
  skipped: number
  failed: number
  skippedList: string[]
  failedList: string[]
}


// 分组相关类型
export interface BrowserGroup {
  groupId: string
  groupName: string
  parentId: string
  sortOrder: number
  createdAt: string
  updatedAt: string
}

export interface BrowserGroupInput {
  groupName: string
  parentId: string
  sortOrder: number
}

export interface BrowserGroupWithCount extends BrowserGroup {
  instanceCount: number
}


export interface BrowserNetworkPolicyV2 {
  profileId: string
  failClosed: boolean
  dnsMode: 'inherit' | 'proxy' | string
  webrtcMode: 'restricted' | 'native' | string
  localeLinkMode: 'manual' | 'recommend' | string
  updatedAt: string
}

export interface BrowserEnvironmentTemplateV2 {
  schemaVersion: number
  id: string
  revision: string
  name: string
  description: string
  targetOS?: string
  deviceClass?: string
  kernelFamily?: string
  supportLevel?: string
  requiredCapabilities?: string[]
  restoreLastSession: string
  memoryLimitMb: number
  rules: Array<{ key: string; enforcement: 'hard' | 'soft' | string; description: string }>
}

export interface BrowserEnvironmentViewV2 {
  schemaVersion: 2
  contract: Record<string, any>
  launchState: { profileId: string; environmentId: string; environmentRevision: string; state: 'configured' | 'effective' | 'pending-next-launch' | string }
  launchReceipt?: Record<string, any>
  capabilities: Record<string, any>
  runtimeEvidence?: Record<string, any>
  templates: BrowserEnvironmentTemplateV2[]
  templateCompatibility?: {
    schemaVersion: number
    bound: boolean
    templateId?: string
    revision?: string
    targetOS?: string
    deviceClass?: string
    kernelFamily?: string
    supportLevel?: string
    eligible: boolean
    verified: boolean
    status: string
    reasons?: string[]
    requirements?: Array<{ capability: string; status: string; verified: boolean; note?: string }>
  }
}

export interface BrowserBatchItemResult {
  index: number
  clientKey?: string
  profileId?: string
  profileName?: string
  completed: boolean
  ok: boolean
  error?: string
  runtime?: BrowserProfile
}

export interface BrowserBatchOperation {
  operationId: string
  kind: 'create' | 'start' | 'stop' | string
  status: 'running' | 'completed' | 'partial' | 'failed' | 'interrupted' | string
  concurrency: number
  total: number
  succeeded: number
  failed: number
  startedAt: string
  finishedAt?: string
  results: BrowserBatchItemResult[]
}

export interface BrowserWorkflowRetryPolicy { maxAttempts?: number; delayMs?: number; allowSideEffects?: boolean }
export interface BrowserWorkflowCondition { variable: string; operator: string; value?: any }
export interface BrowserWorkflowStep {
  id: string
  type: 'action' | 'set' | 'if' | 'loop' | 'sleep' | string
  action?: string
  args?: Record<string, any>
  saveAs?: string
  value?: any
  condition?: BrowserWorkflowCondition
  steps?: BrowserWorkflowStep[]
  elseSteps?: BrowserWorkflowStep[]
  maxIterations?: number
  retry?: BrowserWorkflowRetryPolicy
  timeoutMs?: number
  breakpoint?: boolean
}
export interface BrowserWorkflow {
  schemaVersion: number
  id: string
  name: string
  description?: string
  enabled: boolean
  selector: Record<string, any>
  variables?: Record<string, any>
  steps: BrowserWorkflowStep[]
  schedule: { enabled: boolean; everyMinutes?: number; dailyTime?: string; allowOverlap?: boolean }
  createdAt: string
  updatedAt: string
  lastRunAt?: string
}
export interface BrowserWorkflowRun {
  schemaVersion: number
  id: string
  workflowId: string
  workflowName: string
  status: 'running' | 'paused' | 'interrupted' | 'failed' | 'success' | string
  variables: Record<string, any>
  nextStep: number
  lastStepId?: string
  resumeRequiresForce?: boolean
  error?: string
  startedAt: string
  finishedAt?: string
  updatedAt: string
}

export interface BrowserTrashItem {
  profileId: string
  profileName: string
  coreId: string
  proxyId: string
  tags: string[]
  keywords: string[]
  groupId?: string
  deletedAt: string
  createdAt: string
  updatedAt: string
}
export interface BrowserSyncStatusV1 {
  schemaVersion: 1
  mode: 'backup-channel' | string
  continuous: boolean
  bidirectional: boolean
  conflictPolicy: string
  localDirectory?: string
  schedule: Record<string, any>
  limitations: string[]
}
export interface BrowserSystemIntegrationStatus {
  schemaVersion: 1
  supported: boolean
  protocol: string
  registered: boolean
  executable?: string
  actions: string[]
  message?: string
}

export interface BrowserNetworkObservation {
  schemaVersion: 1
  id: string
  profileId?: string
  source: 'host' | string
  url: string
  startedAt: string
  finishedAt: string
  totalMs: number
  ok: boolean
  statusCode?: number
  httpProtocol?: string
  dns: Record<string, any>
  connection: Record<string, any>
  tls: Record<string, any>
  http3: { status: string; reason?: string }
  quic: { status: string; reason?: string }
  ja3: { status: string; reason?: string }
  ja4: { status: string; reason?: string }
  browserRoute: { status: string; reason?: string }
  serverSeen: { status: string; reason?: string }
  error?: string
}
