import {
  useCallback,
  useEffect,
  useRef,
  useState,
} from 'react'
import {
  Alert,
  Badge,
  Button,
  ConfirmModal,
  FormItem,
  Input,
  Modal,
  Select,
  Switch,
} from '../../../shared/components'
import {
  FolderOpen,
  Layers,
  RefreshCw,
  Search,
  ShieldAlert,
  Shuffle,
  Sparkles,
} from 'lucide-react'
import type { FingerprintBackend } from '../utils/fingerprintAdapters'
import {
  applyFingerprintTemplate,
  assignRandomFingerprintTemplate,
  clearProfilePersonaBinding,
  fetchFingerprintTemplates,
  fetchFingerprintTemplateStats,
  fetchProfilePersonaBinding,
  importFingerprintTemplateDir,
  pickAndImportFingerprintTemplateDir,
} from '../api/fingerprintTemplates'
import type {
  ApplyFingerprintTemplateRequest,
  ApplyFingerprintTemplateResult,
  AssignRandomTemplateRequest,
  FingerprintPreset,
  FingerprintTemplateFilter,
  FingerprintTemplateImportSummary,
  FingerprintTemplateListResult,
  FingerprintTemplateRecord,
  FingerprintTemplateStats,
  ProfilePersonaBindingView,
  ProxyGeoSyncConfig,
} from '../api/fingerprintTemplates'

export interface FingerprintTemplateLibrarySectionProps {
  profileId?: string
  backend: FingerprintBackend
  onApplied?: (result: ApplyFingerprintTemplateResult) => void
  onSwitchToClearcote?: () => void
}

type SelectablePreset = Exclude<FingerprintPreset, 'legacy_passthrough'>

type OperationType =
  | 'apply'
  | 'random'
  | 'import'
  | 'clear'
  | null

type PendingAction =
  | {
      type: 'apply'
      request: ApplyFingerprintTemplateRequest
    }
  | {
      type: 'random'
      request: AssignRandomTemplateRequest
    }

interface LibraryFilters {
  pool: string
  sourceProduct: string
  gpuVendorFamily: string
  search: string
  deduplicate: boolean
  onlyUnused: boolean
}

interface SyncSwitchProps {
  label: string
  description?: string
  checked: boolean
  disabled?: boolean
  onChange: (checked: boolean) => void
}

const PAGE_SIZE = 20

const P0_POOL = 'p0_windows_chromium'
const P1_POOL = 'p1_cross_os_chromium'

const DEFAULT_PRESET: SelectablePreset = 'registration_stealth'

const DEFAULT_PROXY_GEO_SYNC: ProxyGeoSyncConfig = {
  timezone: true,
  language: true,
  geolocation: false,
  webrtc_ip: true,
}

const DEFAULT_FILTERS: LibraryFilters = {
  pool: P0_POOL,
  sourceProduct: '',
  gpuVendorFamily: '',
  search: '',
  deduplicate: true,
  onlyUnused: false,
}

const PRESET_OPTIONS = [
  {
    value: 'registration_stealth',
    label:
      '高保真对齐模式（推荐 · 内核版本对齐 / 同厂或保真GPU / 禁用干扰噪声）',
  },
  {
    value: 'balanced',
    label: '均衡模式（完整设备档案 / 同厂GPU优先 / 稳定兼容）',
  },
  {
    value: 'high_isolation',
    label: '强隔离模式（完整设备档案 / 独立屏显 / 每站独立种子）',
  },
]

const PRESET_LABELS: Record<FingerprintPreset, string> = {
  legacy_passthrough: '历史配置保护',
  registration_stealth: '高保真对齐模式',
  balanced: '均衡模式',
  high_isolation: '强隔离模式',
}

const POOL_OPTIONS = [
  {
    value: P0_POOL,
    label: 'P0 · Windows 核心',
  },
  {
    value: P1_POOL,
    label: 'P1 · 跨系统实验',
  },
]

const SOURCE_OPTIONS = [
  { value: '', label: '全部来源' },
  { value: 'kameleo', label: 'Kameleo' },
  { value: 'morelogin', label: 'MoreLogin' },
]

const GPU_OPTIONS = [
  { value: '', label: '全部 GPU 厂商' },
  { value: 'nvidia', label: 'NVIDIA' },
  { value: 'amd', label: 'AMD' },
  { value: 'intel', label: 'Intel' },
]

const LEGACY_CONFIRM_MESSAGE =
  '当前环境属于升级前的历史配置，套用新模板或预设会改变浏览器运行参数（GPU/字体/噪声等），可能导致已登录站点重新验证。建议仅对新建环境使用，或先做好备份。'

function getErrorMessage(error: unknown): string {
  if (error instanceof Error) {
    return error.message
  }

  if (typeof error === 'string' && error.trim()) {
    return error
  }

  if (
    typeof error === 'object' &&
    error !== null &&
    'message' in error &&
    typeof error.message === 'string'
  ) {
    return error.message
  }

  return '操作失败，请检查桌面客户端及后端服务状态。'
}

function readControlValue(value: unknown): string {
  if (typeof value === 'string') {
    return value
  }

  if (typeof value === 'number') {
    return String(value)
  }

  if (typeof value === 'object' && value !== null) {
    if ('target' in value) {
      const target = value.target

      if (
        typeof target === 'object' &&
        target !== null &&
        'value' in target &&
        typeof target.value === 'string'
      ) {
        return target.value
      }
    }

    if ('value' in value && typeof value.value === 'string') {
      return value.value
    }
  }

  return ''
}

function isSelectablePreset(value: string): value is SelectablePreset {
  return (
    value === 'registration_stealth' ||
    value === 'balanced' ||
    value === 'high_isolation'
  )
}

function formatProxyGeoSync(config: ProxyGeoSyncConfig): string {
  const enabled: string[] = []

  if (config.timezone) enabled.push('时区')
  if (config.language) enabled.push('语言')
  if (config.geolocation) enabled.push('地理位置')
  if (config.webrtc_ip) enabled.push('WebRTC IP')

  return enabled.length > 0 ? enabled.join('、') : '全部关闭'
}

function formatFields(fields?: string[]): string {
  return fields?.length ? fields.join('、') : '无'
}

function SyncSwitch({
  label,
  description,
  checked,
  disabled,
  onChange,
}: SyncSwitchProps) {
  return (
    <div
      className={`flex min-w-0 items-center justify-between gap-3 rounded-lg border border-slate-200 px-3 py-2.5 dark:border-slate-700 ${
        disabled ? 'opacity-60' : ''
      }`}
    >
      <div className="min-w-0">
        <div className="text-sm font-medium text-slate-700 dark:text-slate-200">
          {label}
        </div>

        {description && (
          <div className="mt-0.5 text-xs leading-5 text-slate-500 dark:text-slate-400">
            {description}
          </div>
        )}
      </div>

      <div className="shrink-0">
        <Switch
          checked={checked}
          disabled={disabled}
          onChange={onChange}
        />
      </div>
    </div>
  )
}

function ImportSummaryPanel({
  summary,
}: {
  summary: FingerprintTemplateImportSummary
}) {
  const metrics = [
    { label: '扫描文件', value: summary.totalScanned },
    { label: 'P0 导入', value: summary.p0Imported },
    { label: 'P1 导入', value: summary.p1Imported },
    { label: '排除', value: summary.excludedCount },
    { label: 'P0 去重', value: summary.uniqueP0Count },
    { label: '移除 Apple 字体', value: summary.appleFontsRemoved },
    { label: '补全字体', value: summary.fontsSynthesized },
    { label: '屏显重映射', value: summary.hostScreensRemapped },
    { label: '版本对齐', value: summary.versionsAligned },
  ]

  return (
    <div className="space-y-3 rounded-lg border border-emerald-200 bg-emerald-50/70 p-3 dark:border-emerald-900 dark:bg-emerald-950/20">
      <div className="flex items-center gap-2 text-sm font-medium text-emerald-700 dark:text-emerald-300">
        <Sparkles className="h-4 w-4" />
        最近导入与清洗摘要
      </div>

      <div className="break-all text-xs text-slate-600 dark:text-slate-400">
        {summary.directory}
      </div>

      <div className="grid grid-cols-2 gap-x-4 gap-y-2 sm:grid-cols-3 lg:grid-cols-5">
        {metrics.map((metric) => (
          <div
            key={metric.label}
            className="flex items-center justify-between gap-2 text-xs"
          >
            <span className="text-slate-500 dark:text-slate-400">
              {metric.label}
            </span>

            <span className="font-semibold tabular-nums text-slate-800 dark:text-slate-100">
              {metric.value}
            </span>
          </div>
        ))}
      </div>

      {!!summary.issues?.length && (
        <details className="rounded-md border border-amber-200 bg-amber-50 p-2 dark:border-amber-900 dark:bg-amber-950/30">
          <summary className="cursor-pointer text-xs font-medium text-amber-700 dark:text-amber-300">
            查看导入问题（{summary.issues.length}）
          </summary>

          <div className="mt-2 max-h-40 space-y-2 overflow-y-auto">
            {summary.issues.map((issue, index) => (
              <div
                key={`${issue.path}-${issue.template_id ?? ''}-${index}`}
                className="break-all text-xs leading-5 text-amber-800 dark:text-amber-200"
              >
                <div className="font-medium">
                  {issue.template_id || issue.path}
                </div>

                {issue.template_id && (
                  <div className="opacity-75">{issue.path}</div>
                )}

                <div>{issue.message}</div>
              </div>
            ))}
          </div>
        </details>
      )}
    </div>
  )
}

function AppliedResultPanel({
  result,
}: {
  result: ApplyFingerprintTemplateResult
}) {
  return (
    <div
      role="status"
      className="space-y-2 rounded-lg border border-emerald-200 bg-emerald-50/70 p-3 dark:border-emerald-900 dark:bg-emerald-950/20"
    >
      <div className="flex flex-wrap items-center gap-2">
        <Sparkles className="h-4 w-4 text-emerald-600 dark:text-emerald-400" />

        <span className="text-sm font-medium text-emerald-700 dark:text-emerald-300">
          设备模板已应用
        </span>

        <Badge>{result.backend}</Badge>

        {result.encodedLen !== undefined && (
          <span className="text-xs text-slate-500 dark:text-slate-400">
            编码长度 {result.encodedLen.toLocaleString()}
          </span>
        )}
      </div>

      <div className="space-y-1 break-words text-xs leading-5">
        <div className="text-slate-600 dark:text-slate-300">
          已生效字段：{formatFields(result.appliedFields)}
        </div>

        <div
          className={
            result.degradedFields?.length
              ? 'text-amber-700 dark:text-amber-300'
              : 'text-slate-600 dark:text-slate-300'
          }
        >
          降级字段：{formatFields(result.degradedFields)}
        </div>
      </div>

      {!!result.warnings?.length && (
        <div className="rounded-md border border-amber-200 bg-amber-50 p-2 dark:border-amber-900 dark:bg-amber-950/30">
          <div className="mb-1 flex items-center gap-1.5 text-xs font-medium text-amber-700 dark:text-amber-300">
            <ShieldAlert className="h-3.5 w-3.5" />
            应用提醒
          </div>

          <ul className="list-disc space-y-1 break-words pl-5 text-xs leading-5 text-amber-800 dark:text-amber-200">
            {result.warnings.map((warning, index) => (
              <li key={`${index}-${warning}`}>{warning}</li>
            ))}
          </ul>
        </div>
      )}
    </div>
  )
}

function TemplateRow({
  item,
  hostGpuVendor,
  disabled,
  applying,
  onApply,
}: {
  item: FingerprintTemplateRecord
  hostGpuVendor: string
  disabled: boolean
  applying: boolean
  onApply: () => void
}) {
  const sameGpuVendor =
    item.gpuVendorFamily === hostGpuVendor &&
    hostGpuVendor !== 'other' &&
    hostGpuVendor !== ''

  return (
    <div className="flex flex-col gap-3 rounded-lg border border-slate-200 bg-white p-3 transition-colors hover:border-blue-300 dark:border-slate-700 dark:bg-slate-900/40 dark:hover:border-blue-700 sm:flex-row sm:items-center">
      <div className="min-w-0 flex-1 space-y-2">
        <div className="flex flex-wrap items-center gap-2">
          <span
            className="break-all font-mono text-sm font-semibold text-slate-800 dark:text-slate-100"
            title={item.templateId}
          >
            {item.templateId}
          </span>

          <Badge>
            {item.sourceProduct} / {item.format}
          </Badge>

          {sameGpuVendor && (
            <span className="inline-flex items-center gap-1 rounded-full bg-emerald-100 px-2 py-0.5 text-xs font-medium text-emerald-700 dark:bg-emerald-900/40 dark:text-emerald-300">
              <Sparkles className="h-3 w-3" />
              本机同厂 GPU 推荐
            </span>
          )}

          {item.pool === P1_POOL && (
            <span className="inline-flex items-center rounded-full bg-amber-100 px-2 py-0.5 text-xs font-medium text-amber-700 dark:bg-amber-900/40 dark:text-amber-300">
              跨 OS 实验
            </span>
          )}
        </div>

        <div className="flex flex-wrap gap-x-4 gap-y-1 text-xs leading-5 text-slate-600 dark:text-slate-300">
          <span>
            {item.osFamily} {item.osVersion}
          </span>

          <span>
            {item.browserBrand}
            {item.browserMajor > 0 ? ` ${item.browserMajor}` : ''}
          </span>

          <span>
            {item.cpuCores} 核 / {item.deviceMemory} GB
          </span>

          <span>
            {item.screenWidth}×{item.screenHeight} @ {item.scaleFactor}
          </span>
        </div>

        <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs leading-5 text-slate-500 dark:text-slate-400">
          <span
            className="min-w-0 break-words"
            title={item.gpuRenderer}
          >
            {item.gpuRenderer || item.gpuVendor || '未知 GPU'}
          </span>

          <span>{item.fontsCount} 字体</span>

          <span
            className={
              item.assignedCount === 0
                ? 'font-medium text-emerald-600 dark:text-emerald-400'
                : ''
            }
          >
            已分配 {item.assignedCount} 次
          </span>
        </div>
      </div>

      <div className="shrink-0">
        <Button
          disabled={disabled}
          onClick={onApply}
        >
          {applying ? '应用中…' : '应用到此环境'}
        </Button>
      </div>
    </div>
  )
}

export function FingerprintTemplateLibrarySection({
  profileId,
  backend,
  onApplied,
  onSwitchToClearcote,
}: FingerprintTemplateLibrarySectionProps) {
  const [binding, setBinding] =
    useState<ProfilePersonaBindingView | null>(null)

  const [bindingLoading, setBindingLoading] = useState(Boolean(profileId))
  const [bindingError, setBindingError] = useState('')

  const [preset, setPreset] =
    useState<SelectablePreset>(DEFAULT_PRESET)

  const [proxyGeoSync, setProxyGeoSync] =
    useState<ProxyGeoSyncConfig>({ ...DEFAULT_PROXY_GEO_SYNC })

  const [preserveHostGpu, setPreserveHostGpu] = useState(false)
  const [lockTemplateVersion, setLockTemplateVersion] = useState(true)

  const [libraryOpen, setLibraryOpen] = useState(false)
  const [filters, setFilters] = useState<LibraryFilters>({
    ...DEFAULT_FILTERS,
  })
  const [searchInput, setSearchInput] = useState('')
  const [page, setPage] = useState(1)

  const [listResult, setListResult] =
    useState<FingerprintTemplateListResult>({
      items: [],
      total: 0,
      hostGpuVendor: '',
    })

  const [stats, setStats] =
    useState<FingerprintTemplateStats | null>(null)

  const [listLoading, setListLoading] = useState(false)
  const [statsLoading, setStatsLoading] = useState(false)
  const [listError, setListError] = useState('')
  const [statsError, setStatsError] = useState('')
  const [refreshVersion, setRefreshVersion] = useState(0)

  const [directoryPath, setDirectoryPath] = useState('')
  const [importSummary, setImportSummary] =
    useState<FingerprintTemplateImportSummary | null>(null)

  const [appliedResult, setAppliedResult] =
    useState<ApplyFingerprintTemplateResult | null>(null)

  const [operation, setOperation] = useState<OperationType>(null)
  const [operationError, setOperationError] = useState('')
  const [operationNotice, setOperationNotice] = useState('')
  const [applyingTemplateId, setApplyingTemplateId] = useState('')

  const [pendingAction, setPendingAction] =
    useState<PendingAction | null>(null)

  const [clearConfirmOpen, setClearConfirmOpen] = useState(false)

  const bindingRequestRef = useRef(0)
  const listRequestRef = useRef(0)
  const statsRequestRef = useRef(0)
  const operationLockRef = useRef(false)
  const profileIdRef = useRef(profileId)
  const mountedRef = useRef(true)

  const isLightweight = backend === 'fingerprint-chromium'
  const isClearcote = backend === 'clearcote'
  const busy = operation !== null

  const currentBinding =
    binding?.profileId === profileId ? binding : null

  const canApply =
    Boolean(profileId) &&
    Boolean(currentBinding) &&
    !bindingLoading &&
    !bindingError &&
    !busy &&
    pendingAction === null &&
    !clearConfirmOpen

  const totalPages = Math.max(
    1,
    Math.ceil(listResult.total / PAGE_SIZE)
  )

  useEffect(() => {
    mountedRef.current = true

    return () => {
      mountedRef.current = false
      bindingRequestRef.current += 1
      listRequestRef.current += 1
      statsRequestRef.current += 1
    }
  }, [])

  const syncBindingSettings = useCallback(
    (nextBinding: ProfilePersonaBindingView) => {
      if (
        !nextBinding.isLegacy &&
        nextBinding.templateId &&
        isSelectablePreset(nextBinding.preset)
      ) {
        setPreset(nextBinding.preset)
        setProxyGeoSync({
          ...DEFAULT_PROXY_GEO_SYNC,
          ...nextBinding.proxyGeoSync,
        })
        setPreserveHostGpu(nextBinding.preserveHostGpu)
        setLockTemplateVersion(nextBinding.lockTemplateVersion)
        return
      }

      setPreset(DEFAULT_PRESET)
      setProxyGeoSync({ ...DEFAULT_PROXY_GEO_SYNC })
      setPreserveHostGpu(false)
      setLockTemplateVersion(true)
    },
    []
  )

  const loadBinding = useCallback(async () => {
    const requestId = ++bindingRequestRef.current

    if (!profileId) {
      setBinding(null)
      setBindingLoading(false)
      setBindingError('')
      return
    }

    setBindingLoading(true)
    setBindingError('')

    try {
      const nextBinding = await fetchProfilePersonaBinding(profileId)

      if (
        !mountedRef.current ||
        requestId !== bindingRequestRef.current ||
        profileIdRef.current !== profileId
      ) {
        return
      }

      if (!nextBinding || nextBinding.profileId !== profileId) {
        throw new Error('后端返回的设备绑定信息与当前实例不匹配。')
      }

      setBinding(nextBinding)
      syncBindingSettings(nextBinding)
    } catch (error) {
      if (
        mountedRef.current &&
        requestId === bindingRequestRef.current &&
        profileIdRef.current === profileId
      ) {
        setBinding(null)
        setBindingError(getErrorMessage(error))
      }
    } finally {
      if (
        mountedRef.current &&
        requestId === bindingRequestRef.current &&
        profileIdRef.current === profileId
      ) {
        setBindingLoading(false)
      }
    }
  }, [profileId, syncBindingSettings])

  useEffect(() => {
    profileIdRef.current = profileId

    setBinding(null)
    setBindingError('')
    setBindingLoading(Boolean(profileId))
    setPendingAction(null)
    setClearConfirmOpen(false)
    setAppliedResult(null)
    setOperationError('')
    setOperationNotice('')
    setPreset(DEFAULT_PRESET)
    setProxyGeoSync({ ...DEFAULT_PROXY_GEO_SYNC })
    setPreserveHostGpu(false)
    setLockTemplateVersion(true)

    void loadBinding()

    return () => {
      bindingRequestRef.current += 1
    }
  }, [profileId, loadBinding])

  useEffect(() => {
    setPendingAction(null)
  }, [backend])

  useEffect(() => {
    if (!libraryOpen) return

    const timer = window.setTimeout(() => {
      const search = searchInput.trim()

      if (search !== filters.search) {
        setFilters((previous) => ({
          ...previous,
          search,
        }))
        setPage(1)
      }
    }, 300)

    return () => window.clearTimeout(timer)
  }, [libraryOpen, searchInput, filters.search])

  useEffect(() => {
    if (!libraryOpen) return

    const requestId = ++listRequestRef.current

    const filter: FingerprintTemplateFilter = {
      pool: filters.pool,
      sourceProduct: filters.sourceProduct || undefined,
      gpuVendorFamily: filters.gpuVendorFamily || undefined,
      search: filters.search || undefined,
      deduplicate: filters.deduplicate,
      onlyUnused: filters.onlyUnused,
      limit: PAGE_SIZE,
      offset: (page - 1) * PAGE_SIZE,
    }

    setListLoading(true)
    setListError('')

    void fetchFingerprintTemplates(filter)
      .then((result) => {
        if (
          !mountedRef.current ||
          requestId !== listRequestRef.current
        ) {
          return
        }

        const lastPage = Math.max(
          1,
          Math.ceil(result.total / PAGE_SIZE)
        )

        if (page > lastPage) {
          setPage(lastPage)
          return
        }

        setListResult({
          ...result,
          items: result.items ?? [],
          hostGpuVendor: result.hostGpuVendor ?? '',
        })
      })
      .catch((error: unknown) => {
        if (
          mountedRef.current &&
          requestId === listRequestRef.current
        ) {
          setListError(getErrorMessage(error))
          setListResult({
            items: [],
            total: 0,
            hostGpuVendor: '',
          })
        }
      })
      .finally(() => {
        if (
          mountedRef.current &&
          requestId === listRequestRef.current
        ) {
          setListLoading(false)
        }
      })

    return () => {
      listRequestRef.current += 1
    }
  }, [libraryOpen, filters, page, refreshVersion])

  useEffect(() => {
    if (!libraryOpen) return

    const requestId = ++statsRequestRef.current

    setStatsLoading(true)
    setStatsError('')

    void fetchFingerprintTemplateStats()
      .then((result) => {
        if (
          mountedRef.current &&
          requestId === statsRequestRef.current
        ) {
          setStats(result)
        }
      })
      .catch((error: unknown) => {
        if (
          mountedRef.current &&
          requestId === statsRequestRef.current
        ) {
          setStats(null)
          setStatsError(getErrorMessage(error))
        }
      })
      .finally(() => {
        if (
          mountedRef.current &&
          requestId === statsRequestRef.current
        ) {
          setStatsLoading(false)
        }
      })

    return () => {
      statsRequestRef.current += 1
    }
  }, [libraryOpen, refreshVersion])

  function refreshLibrary() {
    setRefreshVersion((previous) => previous + 1)
  }

  function updateFilters(patch: Partial<LibraryFilters>) {
    setFilters((previous) => ({
      ...previous,
      ...patch,
    }))
    setPage(1)
  }

  function updateProxyGeoSync(
    key: keyof ProxyGeoSyncConfig,
    checked: boolean
  ) {
    setProxyGeoSync((previous) => ({
      ...previous,
      [key]: checked,
    }))
  }

  function getEffectiveProxyGeoSync(): ProxyGeoSyncConfig {
    return {
      ...proxyGeoSync,
      geolocation: isClearcote && proxyGeoSync.geolocation,
      webrtc_ip: isClearcote && proxyGeoSync.webrtc_ip,
    }
  }

  function beginOperation(nextOperation: Exclude<OperationType, null>) {
    if (operationLockRef.current) {
      return false
    }

    operationLockRef.current = true
    setOperation(nextOperation)
    setOperationError('')
    setOperationNotice('')

    return true
  }

  function endOperation() {
    operationLockRef.current = false

    if (mountedRef.current) {
      setOperation(null)
      setApplyingTemplateId('')
    }
  }

  async function handleImport(mode: 'pick' | 'path') {
    if (mode === 'path' && !directoryPath.trim()) {
      setOperationError('请先输入本地模板目录路径。')
      return
    }

    if (!beginOperation('import')) return

    try {
      const summary =
        mode === 'pick'
          ? await pickAndImportFingerprintTemplateDir()
          : await importFingerprintTemplateDir(directoryPath)

      if (!mountedRef.current || !summary || !summary.directory) {
        return
      }

      setImportSummary(summary)
      setDirectoryPath(summary.directory)
      setOperationNotice(
        `导入完成，P0 导入 ${summary.p0Imported} 条，P1 导入 ${summary.p1Imported} 条，排除 ${summary.excludedCount} 条。`
      )

      setPage(1)
      setLibraryOpen(true)
      refreshLibrary()
    } catch (error) {
      if (mountedRef.current) {
        setOperationError(getErrorMessage(error))
      }
    } finally {
      endOperation()
    }
  }

  async function executeAction(action: PendingAction) {
    const targetProfileId = action.request.profileId

    if (
      !targetProfileId ||
      targetProfileId !== profileIdRef.current ||
      !currentBinding ||
      currentBinding.profileId !== targetProfileId ||
      bindingLoading ||
      bindingError
    ) {
      setPendingAction(null)
      setOperationError('当前实例的绑定状态已变化，请刷新后重试。')
      return
    }

    if (!beginOperation(action.type)) return

    setPendingAction(null)

    if (action.type === 'apply') {
      setApplyingTemplateId(action.request.templateId)
    }

    try {
      const result =
        action.type === 'apply'
          ? await applyFingerprintTemplate(action.request)
          : await assignRandomFingerprintTemplate(action.request)

      if (
        !mountedRef.current ||
        targetProfileId !== profileIdRef.current
      ) {
        return
      }

      if (!result?.binding || result.binding.profileId !== targetProfileId) {
        setOperationError('后端返回的绑定结果异常，正在重新读取当前实例状态。')
        await loadBinding()
        refreshLibrary()
        return
      }

      bindingRequestRef.current += 1
      setBinding(result.binding)
      setBindingError('')
      setBindingLoading(false)
      syncBindingSettings(result.binding)
      setAppliedResult(result)
      setLibraryOpen(false)
      refreshLibrary()

      try {
        onApplied?.(result)
      } catch (error) {
        setOperationError(
          `设备模板已应用，但父级配置刷新失败：${getErrorMessage(error)}`
        )
      }
    } catch (error) {
      if (
        mountedRef.current &&
        targetProfileId === profileIdRef.current
      ) {
        setOperationError(getErrorMessage(error))
      }
    } finally {
      endOperation()
    }
  }

  function requestAction(action: PendingAction) {
    if (!canApply || !currentBinding) return

    setOperationError('')
    setOperationNotice('')

    if (currentBinding.isLegacy) {
      setPendingAction(action)
      return
    }

    void executeAction(action)
  }

  function handleApply(templateId: string) {
    if (!profileId || !canApply) return

    requestAction({
      type: 'apply',
      request: {
        profileId,
        templateId,
        preset,
        proxyGeoSync: getEffectiveProxyGeoSync(),
        lockTemplateVersion,
        preserveHostGpu,
      },
    })
  }

  function handleRandomAssign() {
    if (!profileId || !canApply) return

    requestAction({
      type: 'random',
      request: {
        profileId,
        pool: P0_POOL,
        preset,
        proxyGeoSync: getEffectiveProxyGeoSync(),
        lockTemplateVersion,
        preserveHostGpu,
      },
    })
  }

  async function handleClearBinding() {
    if (
      !profileId ||
      !currentBinding?.templateId ||
      profileId !== profileIdRef.current
    ) {
      setClearConfirmOpen(false)
      return
    }

    if (!beginOperation('clear')) return

    const targetProfileId = profileId

    setClearConfirmOpen(false)

    try {
      await clearProfilePersonaBinding(targetProfileId)

      if (
        !mountedRef.current ||
        targetProfileId !== profileIdRef.current
      ) {
        return
      }

      setBinding(null)
      setAppliedResult(null)
      setOperationNotice('已解除设备模板绑定。')
      refreshLibrary()

      await loadBinding()
    } catch (error) {
      if (
        mountedRef.current &&
        targetProfileId === profileIdRef.current
      ) {
        setOperationError(getErrorMessage(error))
      }
    } finally {
      endOperation()
    }
  }

  function openLibrary() {
    setOperationError('')
    setOperationNotice('')
    setLibraryOpen(true)
  }

  function closeLibrary() {
    if (busy || pendingAction) return

    setLibraryOpen(false)
  }

  const statsItems = [
    {
      label: '总计',
      value: stats?.total,
      color: 'text-slate-800 dark:text-slate-100',
    },
    {
      label: 'P0 Windows 核心',
      value: stats?.p0Count,
      color: 'text-blue-600 dark:text-blue-400',
    },
    {
      label: 'P1 跨系统实验',
      value: stats?.p1Count,
      color: 'text-amber-600 dark:text-amber-400',
    },
    {
      label: '排除',
      value: stats?.excludedCount,
      color: 'text-slate-500 dark:text-slate-400',
    },
    {
      label: '去重可用',
      value: stats?.uniqueP0Count,
      color: 'text-emerald-600 dark:text-emerald-400',
    },
  ]

  return (
    <section className="space-y-4 rounded-xl border border-slate-200 bg-white p-4 dark:border-slate-700 dark:bg-slate-900/30">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2">
          <Layers className="h-5 w-5 text-blue-600 dark:text-blue-400" />

          <h3 className="text-base font-semibold text-slate-800 dark:text-slate-100">
            设备档案模板库
          </h3>
        </div>

        {profileId && (
          <Button
            disabled={busy || bindingLoading || pendingAction !== null}
            onClick={() => void loadBinding()}
          >
            <span className="inline-flex items-center gap-1.5">
              <RefreshCw
                className={`h-3.5 w-3.5 ${
                  bindingLoading ? 'animate-spin' : ''
                }`}
              />
              刷新绑定
            </span>
          </Button>
        )}
      </div>

      {!profileId ? (
        <Alert message="请先保存基础配置生成实例后，即可从此面板一键套用本地设备模板库（下方仍可直接导入本地模板目录）" />
      ) : bindingLoading ? (
        <div className="flex items-center gap-2 rounded-lg bg-slate-50 px-3 py-3 text-sm text-slate-500 dark:bg-slate-800/60 dark:text-slate-400">
          <RefreshCw className="h-4 w-4 animate-spin" />
          正在读取设备绑定状态…
        </div>
      ) : bindingError ? (
        <div
          role="alert"
          className="rounded-lg border border-red-200 bg-red-50 p-3 text-sm text-red-700 dark:border-red-900 dark:bg-red-950/30 dark:text-red-300"
        >
          <div className="font-medium">设备绑定状态读取失败</div>

          <div className="mt-1 break-words text-xs leading-5">
            {bindingError}
          </div>

          <div className="mt-1 text-xs leading-5">
            暂停应用模板，避免意外修改历史环境。请刷新绑定后重试。
          </div>
        </div>
      ) : currentBinding ? (
        <div className="space-y-2 rounded-lg border border-slate-200 bg-slate-50 p-3 dark:border-slate-700 dark:bg-slate-800/50">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex flex-wrap items-center gap-2">
              {currentBinding.isLegacy ? (
                <Badge>历史配置保护（零漂移）</Badge>
              ) : currentBinding.templateId ? (
                <Badge>已绑定设备模板</Badge>
              ) : (
                <Badge>尚未绑定模板</Badge>
              )}

              {currentBinding.templateId && (
                <span className="break-all font-mono text-xs font-medium text-slate-700 dark:text-slate-200">
                  {currentBinding.templateId}
                </span>
              )}
            </div>

            {currentBinding.templateId && (
              <Button
                disabled={busy || pendingAction !== null}
                onClick={() => setClearConfirmOpen(true)}
              >
                {operation === 'clear' ? '解除中…' : '解除绑定'}
              </Button>
            )}
          </div>

          {currentBinding.isLegacy && (
            <p className="text-xs leading-5 text-amber-700 dark:text-amber-300">
              原有浏览器运行参数已冻结，不会随版本升级自动改变。主动套用新模板时需要再次确认。
            </p>
          )}

          {currentBinding.templateId && (
            <div className="flex flex-wrap gap-x-5 gap-y-1 text-xs leading-5 text-slate-600 dark:text-slate-300">
              <span>
                配置档位：{PRESET_LABELS[currentBinding.preset]}
              </span>

              <span>
                Proxy-Geo 同步：
                {formatProxyGeoSync(currentBinding.proxyGeoSync)}
              </span>

              <span>
                GPU：
                {currentBinding.preserveHostGpu
                  ? '优先保留宿主机'
                  : '跟随模板策略'}
              </span>

              <span>
                模板版本：
                {currentBinding.lockTemplateVersion ? '已锁定' : '未锁定'}
              </span>
            </div>
          )}
        </div>
      ) : null}

      {isLightweight && (
        <Alert
          type="warning"
          message={
            <div className="space-y-2">
              <div className="flex items-center gap-2 font-medium">
                <ShieldAlert className="h-4 w-4 shrink-0" />
                当前轻量内核的设备档案能力有限
              </div>

              <p className="text-xs leading-5">
                fingerprint-chromium 仅支持 Seed、平台、品牌、CPU、语言、时区、窗口及
                WebRTC 策略。模板中的 GPU/WebGL 参数、RAM、独立屏显、字体列表与
                WebRTC IP 无法在该内核中生效，实际降级字段以应用结果为准。
              </p>

              {onSwitchToClearcote && (
                <Button
                  disabled={busy || pendingAction !== null}
                  onClick={onSwitchToClearcote}
                >
                  一键切换至 Clearcote 内核
                </Button>
              )}
            </div>
          }
        />
      )}

      <FormItem label="设备配置预设">
        <Select
          value={preset}
          options={PRESET_OPTIONS}
          disabled={busy || bindingLoading}
          onChange={(value: unknown) => {
            const nextPreset = readControlValue(value)

            if (isSelectablePreset(nextPreset)) {
              setPreset(nextPreset)
            }
          }}
        />
      </FormItem>

      <div className="grid grid-cols-1 gap-2 md:grid-cols-2">
        <SyncSwitch
          label="按代理出口自动同步时区"
          checked={proxyGeoSync.timezone}
          disabled={busy || bindingLoading}
          onChange={(checked) => updateProxyGeoSync('timezone', checked)}
        />

        <SyncSwitch
          label="按代理出口同步 WebRTC IP"
          description="仅 Clearcote 内核可用"
          checked={isClearcote && proxyGeoSync.webrtc_ip}
          disabled={!isClearcote || busy || bindingLoading}
          onChange={(checked) => updateProxyGeoSync('webrtc_ip', checked)}
        />

        <SyncSwitch
          label="按代理出口同步地理位置"
          description="仅 Clearcote 内核可用"
          checked={isClearcote && proxyGeoSync.geolocation}
          disabled={!isClearcote || busy || bindingLoading}
          onChange={(checked) =>
            updateProxyGeoSync('geolocation', checked)
          }
        />

        <SyncSwitch
          label="优先保留宿主机真实 GPU"
          description="优先使用本机显卡信息"
          checked={preserveHostGpu}
          disabled={busy || bindingLoading}
          onChange={setPreserveHostGpu}
        />
      </div>

      <p className="text-xs leading-5 text-slate-500 dark:text-slate-400">
        上述设置将在应用模板或随机分配时生效。随机分配默认使用 P0 Windows
        核心池中的未使用模板。
      </p>

      <div className="flex flex-wrap items-center gap-2">
        <Button
          disabled={busy || pendingAction !== null}
          onClick={openLibrary}
        >
          <span className="inline-flex items-center gap-1.5">
            <Layers className="h-4 w-4" />
            从模板库选择
          </span>
        </Button>

        <Button
          disabled={!canApply}
          onClick={handleRandomAssign}
        >
          <span className="inline-flex items-center gap-1.5">
            <Shuffle className="h-4 w-4" />
            {operation === 'random'
              ? '正在随机分配…'
              : '随机分配未使用模板'}
          </span>
        </Button>

        <Button
          disabled={busy || pendingAction !== null}
          onClick={() => void handleImport('pick')}
        >
          <span className="inline-flex items-center gap-1.5">
            <FolderOpen className="h-4 w-4" />
            {operation === 'import'
              ? '正在导入…'
              : '导入本地模板目录'}
          </span>
        </Button>
      </div>

      {!libraryOpen && operationError && (
        <div
          role="alert"
          className="break-words rounded-lg border border-red-200 bg-red-50 p-3 text-sm text-red-700 dark:border-red-900 dark:bg-red-950/30 dark:text-red-300"
        >
          {operationError}
        </div>
      )}

      {!libraryOpen && operationNotice && (
        <div
          role="status"
          className="rounded-lg bg-emerald-50 px-3 py-2 text-sm text-emerald-700 dark:bg-emerald-950/30 dark:text-emerald-300"
        >
          {operationNotice}
        </div>
      )}

      {appliedResult && (
        <AppliedResultPanel result={appliedResult} />
      )}

      <Modal
        open={libraryOpen}
        title="设备档案模板库"
        onClose={closeLibrary}
      >
        <div className="max-h-[75vh] space-y-4 overflow-y-auto pr-1">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2 text-sm font-medium text-slate-700 dark:text-slate-200">
              <Layers className="h-4 w-4 text-blue-500" />
              模板库概览
            </div>

            <Button
              disabled={busy || listLoading || statsLoading}
              onClick={refreshLibrary}
            >
              <span className="inline-flex items-center gap-1.5">
                <RefreshCw
                  className={`h-3.5 w-3.5 ${
                    listLoading || statsLoading ? 'animate-spin' : ''
                  }`}
                />
                刷新
              </span>
            </Button>
          </div>

          <div className="grid grid-cols-2 gap-2 sm:grid-cols-3 lg:grid-cols-5">
            {statsItems.map((item) => (
              <div
                key={item.label}
                className="rounded-lg border border-slate-200 bg-slate-50 px-3 py-2.5 dark:border-slate-700 dark:bg-slate-800/50"
              >
                <div className="text-xs text-slate-500 dark:text-slate-400">
                  {item.label}
                </div>

                <div
                  className={`mt-1 text-xl font-semibold tabular-nums ${item.color}`}
                >
                  {item.value !== undefined
                    ? item.value.toLocaleString()
                    : statsLoading
                      ? '…'
                      : '—'}
                </div>
              </div>
            ))}
          </div>

          {statsError && (
            <div
              role="alert"
              className="break-words text-xs text-amber-700 dark:text-amber-300"
            >
              统计信息读取失败：{statsError}
            </div>
          )}

          <div className="space-y-2 rounded-lg border border-dashed border-slate-300 p-3 dark:border-slate-600">
            <div className="flex items-center gap-2 text-sm font-medium text-slate-700 dark:text-slate-200">
              <FolderOpen className="h-4 w-4" />
              导入本地模板目录
            </div>

            <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
              <div className="min-w-0 flex-1">
                <Input
                  value={directoryPath}
                  placeholder={'例如 D:\\逆向\\指纹浏览器'}
                  disabled={busy}
                  onChange={(value: unknown) =>
                    setDirectoryPath(readControlValue(value))
                  }
                />
              </div>

              <div className="flex shrink-0 flex-wrap gap-2">
                <Button
                  disabled={busy || !directoryPath.trim()}
                  onClick={() => void handleImport('path')}
                >
                  {operation === 'import' ? '导入中…' : '扫描导入'}
                </Button>

                <Button
                  disabled={busy}
                  onClick={() => void handleImport('pick')}
                >
                  <span className="inline-flex items-center gap-1.5">
                    <FolderOpen className="h-4 w-4" />
                    选择目录
                  </span>
                </Button>
              </div>
            </div>
          </div>

          {operationError && (
            <div
              role="alert"
              className="break-words rounded-lg border border-red-200 bg-red-50 p-3 text-sm text-red-700 dark:border-red-900 dark:bg-red-950/30 dark:text-red-300"
            >
              {operationError}
            </div>
          )}

          {operationNotice && (
            <div
              role="status"
              className="rounded-lg bg-emerald-50 px-3 py-2 text-sm text-emerald-700 dark:bg-emerald-950/30 dark:text-emerald-300"
            >
              {operationNotice}
            </div>
          )}

          {importSummary && (
            <ImportSummaryPanel summary={importSummary} />
          )}

          {!profileId && (
            <Alert message="当前实例尚未保存，可以浏览和导入模板。保存基础配置后即可应用模板。" />
          )}

          {profileId && bindingError && (
            <Alert
              type="warning"
              message="当前实例绑定状态读取失败，暂时无法应用模板。请关闭弹窗并刷新绑定。"
            />
          )}

          <div className="space-y-3">
            <div className="grid grid-cols-1 gap-2 sm:grid-cols-3">
              <FormItem label="模板分池">
                <Select
                  value={filters.pool}
                  options={POOL_OPTIONS}
                  disabled={busy}
                  onChange={(value: unknown) => {
                    const pool = readControlValue(value)

                    if (pool === P0_POOL || pool === P1_POOL) {
                      updateFilters({ pool })
                    }
                  }}
                />
              </FormItem>

              <FormItem label="模板来源">
                <Select
                  value={filters.sourceProduct}
                  options={SOURCE_OPTIONS}
                  disabled={busy}
                  onChange={(value: unknown) =>
                    updateFilters({
                      sourceProduct: readControlValue(value),
                    })
                  }
                />
              </FormItem>

              <FormItem label="GPU 厂商">
                <Select
                  value={filters.gpuVendorFamily}
                  options={GPU_OPTIONS}
                  disabled={busy}
                  onChange={(value: unknown) =>
                    updateFilters({
                      gpuVendorFamily: readControlValue(value),
                    })
                  }
                />
              </FormItem>
            </div>

            <div className="flex flex-col gap-3 lg:flex-row lg:items-center">
              <div className="flex min-w-0 flex-1 items-center gap-2">
                <Search className="h-4 w-4 shrink-0 text-slate-400" />

                <div className="min-w-0 flex-1">
                  <Input
                    value={searchInput}
                    placeholder="搜索模板 ID、操作系统或 GPU 型号"
                    disabled={busy}
                    onChange={(value: unknown) =>
                      setSearchInput(readControlValue(value))
                    }
                  />
                </div>
              </div>

              <div className="flex shrink-0 flex-wrap items-center gap-4">
                <div className="flex items-center gap-2">
                  <span className="text-xs text-slate-600 dark:text-slate-300">
                    核心配置去重
                  </span>

                  <Switch
                    checked={filters.deduplicate}
                    disabled={busy}
                    onChange={(checked: boolean) =>
                      updateFilters({ deduplicate: checked })
                    }
                  />
                </div>

                <div className="flex items-center gap-2">
                  <span className="text-xs text-slate-600 dark:text-slate-300">
                    仅看未使用
                  </span>

                  <Switch
                    checked={filters.onlyUnused}
                    disabled={busy}
                    onChange={(checked: boolean) =>
                      updateFilters({ onlyUnused: checked })
                    }
                  />
                </div>
              </div>
            </div>
          </div>

          {filters.pool === P1_POOL && (
            <Alert
              type="warning"
              message="P1 为跨系统实验模板池，操作系统、字体及图形能力可能与宿主机存在差异，请谨慎应用。"
            />
          )}

          <div className="flex flex-wrap items-center justify-between gap-2 text-xs text-slate-500 dark:text-slate-400">
            <span>
              共 {listResult.total.toLocaleString()} 条匹配模板
            </span>

            {listResult.hostGpuVendor && (
              <span
                className="break-words"
                title={listResult.hostGpuNames?.join(' / ')}
              >
                本机 GPU：
                {listResult.hostGpuNames?.length
                  ? listResult.hostGpuNames.join(' / ')
                  : listResult.hostGpuVendor.toUpperCase()}
              </span>
            )}
          </div>

          <div
            className="min-h-32 space-y-2"
            aria-busy={listLoading}
          >
            {listLoading ? (
              <div className="flex min-h-32 items-center justify-center gap-2 text-sm text-slate-500 dark:text-slate-400">
                <RefreshCw className="h-4 w-4 animate-spin" />
                正在加载设备模板…
              </div>
            ) : listError ? (
              <div
                role="alert"
                className="flex min-h-32 flex-col items-center justify-center gap-3 rounded-lg border border-red-200 bg-red-50 p-4 text-center dark:border-red-900 dark:bg-red-950/30"
              >
                <div className="break-words text-sm text-red-700 dark:text-red-300">
                  {listError}
                </div>

                <Button
                  disabled={busy}
                  onClick={refreshLibrary}
                >
                  重新加载
                </Button>
              </div>
            ) : listResult.items.length === 0 ? (
              <div className="flex min-h-40 flex-col items-center justify-center gap-2 rounded-lg border border-dashed border-slate-300 p-5 text-center dark:border-slate-700">
                <Layers className="h-8 w-8 text-slate-300 dark:text-slate-600" />

                <div className="text-sm font-medium text-slate-600 dark:text-slate-300">
                  {stats?.total === 0
                    ? '模板库暂时为空'
                    : '没有符合当前筛选条件的模板'}
                </div>

                <p className="text-xs leading-5 text-slate-500 dark:text-slate-400">
                  {stats?.total === 0
                    ? '请先选择本地模板目录，或输入目录路径进行扫描导入。'
                    : '请调整分池、来源、GPU 厂商或搜索条件。'}
                </p>

                {stats?.total !== 0 && (
                  <Button
                    disabled={busy}
                    onClick={() => {
                      setSearchInput('')
                      setFilters({ ...DEFAULT_FILTERS })
                      setPage(1)
                    }}
                  >
                    重置筛选
                  </Button>
                )}
              </div>
            ) : (
              listResult.items.map((item) => (
                <TemplateRow
                  key={item.templateId}
                  item={item}
                  hostGpuVendor={listResult.hostGpuVendor}
                  disabled={!canApply || listLoading}
                  applying={
                    operation === 'apply' &&
                    applyingTemplateId === item.templateId
                  }
                  onApply={() => handleApply(item.templateId)}
                />
              ))
            )}
          </div>

          <div className="flex flex-wrap items-center justify-between gap-3 border-t border-slate-200 pt-3 dark:border-slate-700">
            <span className="text-xs tabular-nums text-slate-500 dark:text-slate-400">
              第 {page} / {totalPages} 页，每页 {PAGE_SIZE} 条
            </span>

            <div className="flex items-center gap-2">
              <Button
                disabled={
                  busy ||
                  listLoading ||
                  Boolean(listError) ||
                  page <= 1
                }
                onClick={() =>
                  setPage((previous) => Math.max(1, previous - 1))
                }
              >
                上一页
              </Button>

              <Button
                disabled={
                  busy ||
                  listLoading ||
                  Boolean(listError) ||
                  page >= totalPages
                }
                onClick={() =>
                  setPage((previous) =>
                    Math.min(totalPages, previous + 1)
                  )
                }
              >
                下一页
              </Button>

              <Button
                disabled={busy || pendingAction !== null}
                onClick={closeLibrary}
              >
                关闭
              </Button>
            </div>
          </div>
        </div>
      </Modal>

      <ConfirmModal
        open={pendingAction !== null}
        title="确认修改历史环境的设备配置？"
        content={LEGACY_CONFIRM_MESSAGE}
        confirmText="确认修改"
        cancelText="取消"
        danger
        onClose={() => setPendingAction(null)}
        onConfirm={() => {
          if (pendingAction) {
            void executeAction(pendingAction)
          }
        }}
      />

      <ConfirmModal
        open={clearConfirmOpen}
        title="确认解除设备模板绑定？"
        content={`即将解除当前环境与模板 ${currentBinding?.templateId ?? ''} 的绑定。模板库中的原始模板将保留，解除后的设备配置以当前内核及后端返回状态为准。`}
        confirmText="确认解除"
        cancelText="取消"
        onClose={() => setClearConfirmOpen(false)}
        onConfirm={() => void handleClearBinding()}
      />
    </section>
  )
}

export default FingerprintTemplateLibrarySection
