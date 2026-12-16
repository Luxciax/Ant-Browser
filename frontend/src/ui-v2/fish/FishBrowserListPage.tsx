import { useCallback, useEffect, useMemo, useState, type MouseEvent } from 'react'
import { useNavigate } from 'react-router-dom'
import {
  Archive,
  ArrowClockwise,
  ArrowsClockwise,
  ArrowSquareOut,
  CheckSquare,
  Copy,
  DotsThree,
  DownloadSimple,
  FolderOpen,
  Gauge,
  GlobeHemisphereWest,
  Key,
  List,
  MagnifyingGlass,
  MapPin,
  PencilSimple,
  Play,
  Plus,
  PuzzlePiece,
  ShareNetwork,
  SidebarSimple,
  SlidersHorizontal,
  Square,
  SquaresFour,
  StopCircle,
  Tag,
  Trash,
  UploadSimple,
  Users,
  X,
} from './AppIcons'
import { toast } from '../../shared/components'
import type {
  BrowserCore,
  BrowserProfile,
  BrowserProfilePackageImportAction,
  BrowserProfilePackageImportPreview,
  BrowserProxy,
  ProxyIPHealthResult,
} from '../../modules/browser/types'
import {
  browserProxyCheckIPHealth,
  browserProxyTestSpeed,
  deleteBrowserProfile,
  exportBrowserProfilePackage,
  fetchBrowserCores,
  importBrowserProfilePackageWithOptions,
  openUserDataDir,
  prepareBrowserProfilePackageImport,
  updateBrowserProfile,
} from '../../modules/browser/api'
import {
  fetchProfilePersonaBinding,
  type ProfilePersonaBindingView,
} from '../../modules/browser/api/fingerprintTemplates'
import { ProfilePackageExportModal } from '../../modules/browser/components/ProfilePackageExportModal'
import { ProfilePackageConflictModal } from '../../modules/backup/components/ProfilePackageConflictModal'
import { useBrowserListData } from '../../modules/browser/pages/browserList/useBrowserListData'
import { useBrowserListDerived, useBrowserListViewState } from '../../modules/browser/pages/browserList/useBrowserListViewState'
import { useBrowserProfileActions } from '../../modules/browser/pages/browserList/useBrowserProfileActions'
import { isBrowserRuntimeConfigLocked, isBrowserRuntimeStoppable, normalizeBrowserRuntimeState } from '../../modules/browser/utils/runtimeState'
import {
  FishBackupModal,
  FishKeywordsModal,
  FishLaunchCodeModal,
  FishProfileExtensionsModal,
  FishProxyPickerModal,
  FishTrashModal,
} from './FishBrowserListModals'

function formatUpdatedAt(value: string) {
  if (!value) return '—'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value
  return date.toLocaleString('zh-CN', { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' })
}

const DIRECT_PROXY_ID = '__direct__'

function parseProxyIPHealth(raw?: string): Partial<ProxyIPHealthResult> | null {
  if (!raw || !raw.trim()) return null
  try {
    const parsed = JSON.parse(raw)
    if (parsed && typeof parsed === 'object') {
      return parsed as Partial<ProxyIPHealthResult>
    }
  } catch {
    // ignore malformed json
  }
  return null
}

function isDirectProxy(profile: BrowserProfile, proxy?: BrowserProxy): boolean {
  const pid = (profile.proxyId || '').trim()
  const cfg = (profile.proxyConfig || proxy?.proxyConfig || '').trim().toLowerCase()
  if (!pid && !cfg) return true
  if (pid === DIRECT_PROXY_ID || cfg === 'direct://') return true
  return false
}

function resolveCountryMeta(
  profile: BrowserProfile,
  proxy: BrowserProxy | undefined,
  override?: ProxyIPHealthResult,
): {
  label: string
  tooltip: string
  isResidential: boolean
  muted: boolean
  canProbe: boolean
} {
  if (isDirectProxy(profile, proxy)) {
    return {
      label: '本地直连',
      tooltip: '当前未绑定代理节点，使用本机网络出口',
      isResidential: false,
      muted: true,
      canProbe: false,
    }
  }
  const health = override || parseProxyIPHealth(proxy?.lastIPHealthJson)
  if (health && health.ok && (health.country || health.region || health.city)) {
    const countryText = [health.country, health.city || health.region].filter(Boolean).join(' · ')
    const detailParts = [
      health.country,
      health.region,
      health.city,
      health.ip ? `IP: ${health.ip}` : '',
      health.asOrganization ? health.asOrganization : '',
    ].filter(Boolean)
    return {
      label: countryText,
      tooltip: detailParts.join(' · '),
      isResidential: Boolean(health.isResidential),
      muted: false,
      canProbe: Boolean(profile.proxyId && profile.proxyId !== DIRECT_PROXY_ID),
    }
  }
  return {
    label: profile.proxyId ? '未检测国家' : '自定义代理',
    tooltip: profile.proxyId ? '点击右侧「检测」获取该代理出口 IP 所属国家' : profile.proxyConfig || '本地自定义代理',
    isResidential: false,
    muted: true,
    canProbe: Boolean(profile.proxyId && profile.proxyId !== DIRECT_PROXY_ID),
  }
}

export function FishBrowserListPage() {
  const navigate = useNavigate()
  const { viewMode, setViewMode, filters, setFilters } = useBrowserListViewState()
  const [cores, setCores] = useState<BrowserCore[]>([])
  const [selectedIds, setSelectedIds] = useState<Set<string>>(new Set())
  const [selectionMode, setSelectionMode] = useState(false)
  const [filterOpen, setFilterOpen] = useState(false)
  const [manageOpen, setManageOpen] = useState(false)
  const [detailProfileId, setDetailProfileId] = useState<string | null>(null)
  const [detailPersona, setDetailPersona] = useState<ProfilePersonaBindingView | null>(null)
  const [rowMenu, setRowMenu] = useState<{ profile: BrowserProfile; x: number; y: number } | null>(null)
  const [deleteProfile, setDeleteProfile] = useState<BrowserProfile | null>(null)
  const [proxyErrorModal, setProxyErrorModal] = useState(false)
  const [proxyErrorMsg, setProxyErrorMsg] = useState('')
  const [pendingStartId, setPendingStartId] = useState<string | null>(null)
  const [opError, setOpError] = useState('')
  const [bulkBusy, setBulkBusy] = useState(false)
  const [profilePackageBusy, setProfilePackageBusy] = useState(false)
  const [profileExportIds, setProfileExportIds] = useState<string[]>([])
  const [profileImportPreview, setProfileImportPreview] = useState<BrowserProfilePackageImportPreview | null>(null)
  const [keywordsProfile, setKeywordsProfile] = useState<BrowserProfile | null>(null)
  const [extensionsProfile, setExtensionsProfile] = useState<BrowserProfile | null>(null)
  const [proxyPickerProfile, setProxyPickerProfile] = useState<BrowserProfile | null>(null)
  const [launchCodeProfile, setLaunchCodeProfile] = useState<BrowserProfile | null>(null)
  const [trashOpen, setTrashOpen] = useState(false)
  const [backupOpen, setBackupOpen] = useState(false)
  const [batchDeleteOpen, setBatchDeleteOpen] = useState(false)
  const [expandedAccounts, setExpandedAccounts] = useState<Set<string>>(new Set())
  const [expandedTags, setExpandedTags] = useState<Set<string>>(new Set())
  const [probingProxyId, setProbingProxyId] = useState<string>('')
  const [ipHealthOverrides, setIpHealthOverrides] = useState<Record<string, ProxyIPHealthResult>>({})

  const loadCores = useCallback(async () => {
    try {
      setCores(await fetchBrowserCores())
    } catch {
      setCores([])
    }
  }, [])

  const {
    profiles,
    loading,
    proxies,
    groups,
    startingIds,
    stoppingIds,
    setStartingIds,
    setStoppingIds,
    updatePendingIds,
    mergeProfileState,
    loadProfiles,
  } = useBrowserListData({ loadCores })

  const {
    runningCount,
    filteredProfiles,
    getProfileCoreLabel,
    isProfileStarting,
    isProfileStopping,
    getProfileStatus,
  } = useBrowserListDerived(profiles, cores, filters, startingIds, stoppingIds)

  const { handleStart, handleStartDirect, handleStop, handleRestart } = useBrowserProfileActions({
    profiles,
    setProxyErrorModal,
    setProxyErrorMsg,
    setPendingStartId,
    setOpError,
    setStartingIds,
    setStoppingIds,
    updatePendingIds,
    mergeProfileState,
    loadProfiles,
  })

  const detailProfile = useMemo(
    () => (detailProfileId ? profiles.find((item) => item.profileId === detailProfileId) || null : null),
    [detailProfileId, profiles],
  )

  useEffect(() => {
    if (!detailProfileId) {
      setDetailPersona(null)
      return
    }
    let cancelled = false
    fetchProfilePersonaBinding(detailProfileId)
      .then((binding) => {
        if (!cancelled) setDetailPersona(binding)
      })
      .catch(() => {
        if (!cancelled) setDetailPersona(null)
      })
    return () => {
      cancelled = true
    }
  }, [detailProfileId])

  const groupNameMap = useMemo(() => new Map(groups.map((group) => [group.groupId, group.groupName])), [groups])
  const proxyMap = useMemo(() => new Map(proxies.map((proxy) => [proxy.proxyId, proxy])), [proxies])
  const proxyNameMap = useMemo(() => new Map(proxies.map((proxy) => [proxy.proxyId, proxy.proxyName || proxy.proxyId])), [proxies])

  const toggleExpandedAccounts = (profileId: string) => {
    setExpandedAccounts((current) => {
      const next = new Set(current)
      next.has(profileId) ? next.delete(profileId) : next.add(profileId)
      return next
    })
  }

  const toggleExpandedTags = (profileId: string) => {
    setExpandedTags((current) => {
      const next = new Set(current)
      next.has(profileId) ? next.delete(profileId) : next.add(profileId)
      return next
    })
  }

  const copyAccountText = async (account: string) => {
    try {
      await navigator.clipboard.writeText(account)
      toast.success(`已复制账号：${account}`)
    } catch {
      toast.error('复制失败，请手动复制')
    }
  }

  const handleProbeProxyCountry = async (proxyId: string) => {
    if (!proxyId || proxyId === DIRECT_PROXY_ID || probingProxyId === proxyId) return
    setProbingProxyId(proxyId)
    try {
      const result = await browserProxyCheckIPHealth(proxyId)
      setIpHealthOverrides((current) => ({ ...current, [proxyId]: result }))
      if (result.ok && result.country) {
        toast.success(`IP 归属：${[result.country, result.city].filter(Boolean).join(' · ')}`)
      } else {
        toast.error(result.error || '未能解析出口 IP 国家')
      }
    } catch (error) {
      toast.error(error instanceof Error ? error.message : 'IP 归属检测失败')
    } finally {
      setProbingProxyId('')
    }
  }
  const errorCount = useMemo(() => profiles.filter((profile) => Boolean(profile.lastError)).length, [profiles])
  const selectedProfiles = useMemo(() => profiles.filter((profile) => selectedIds.has(profile.profileId)), [profiles, selectedIds])
  const searchValue = filters.keyword || filters.kwSearch
  const hasAdvancedFilter = Boolean(filters.groupId || filters.proxyId || filters.coreId || filters.tags.size)

  const updateStatus = (status: '' | 'running' | 'stopped') => setFilters({ ...filters, status })
  const clearAdvancedFilters = () => setFilters({ ...filters, groupId: '', proxyId: '', coreId: '', tags: new Set() })
  const closeTransient = () => {
    setRowMenu(null)
    setFilterOpen(false)
    setManageOpen(false)
  }

  const toggleSelected = (profileId: string) => {
    setSelectedIds((current) => {
      const next = new Set(current)
      next.has(profileId) ? next.delete(profileId) : next.add(profileId)
      return next
    })
  }

  const leaveSelectionMode = () => {
    setSelectionMode(false)
    setSelectedIds(new Set())
  }

  const handleBatchStart = async () => {
    const targets = filteredProfiles.filter((profile) => selectedIds.has(profile.profileId) && !isBrowserRuntimeConfigLocked(profile))
    if (targets.length === 0) return
    setBulkBusy(true)
    try {
      for (const profile of targets) await handleStart(profile.profileId)
    } finally {
      setBulkBusy(false)
    }
  }

  const handleBatchStop = async () => {
    const targets = filteredProfiles.filter((profile) => selectedIds.has(profile.profileId) && isBrowserRuntimeStoppable(profile))
    if (targets.length === 0) return
    setBulkBusy(true)
    try {
      for (const profile of targets) await handleStop(profile.profileId)
    } finally {
      setBulkBusy(false)
    }
  }

  const handleBatchExport = async () => {
    if (selectedIds.size === 0) return
    const running = selectedProfiles.filter((profile) => isBrowserRuntimeConfigLocked(profile))
    if (running.length > 0) {
      toast.error(`请先停止实例再导出：${running.slice(0, 3).map((profile) => profile.profileName).join('、')}${running.length > 3 ? ' 等' : ''}`)
      return
    }
    setProfileExportIds(Array.from(selectedIds))
  }

  const confirmBatchDelete = async () => {
    if (selectedIds.size === 0) return
    setBulkBusy(true)
    try {
      for (const profileId of selectedIds) await deleteBrowserProfile(profileId)
      toast.success(`已将 ${selectedIds.size} 个实例移入回收站`)
      leaveSelectionMode()
      setBatchDeleteOpen(false)
      await loadProfiles()
    } catch (error) {
      toast.error(error instanceof Error ? error.message : '批量删除失败')
    } finally {
      setBulkBusy(false)
    }
  }

  const handleImport = async () => {
    setManageOpen(false)
    if (profilePackageBusy) return
    setProfilePackageBusy(true)
    try {
      const preview = await prepareBrowserProfilePackageImport()
      if (preview.cancelled) return
      setProfileImportPreview(preview)
    } catch (error) {
      toast.error(error instanceof Error ? error.message : '导入实例失败')
    } finally {
      setProfilePackageBusy(false)
    }
  }

  const handleOpenDataDir = async (profile: BrowserProfile) => {
    try {
      if (!profile.userDataDir.trim()) {
        toast.warning('该实例没有用户数据目录')
        return
      }
      const opened = await openUserDataDir(profile.userDataDir)
      if (!opened) toast.warning('当前环境不支持打开数据目录')
    } catch (error) {
      toast.error(error instanceof Error ? error.message : '打开数据目录失败')
    }
  }

  const handleExportProfile = async (profile: BrowserProfile) => {
    if (isBrowserRuntimeConfigLocked(profile)) {
      toast.error(`请先停止实例再导出：${profile.profileName}`)
      return
    }
    setProfileExportIds([profile.profileId])
  }

  const executeProfileExport = async (options: NonNullable<Parameters<typeof exportBrowserProfilePackage>[1]>) => {
    if (profileExportIds.length === 0) return
    setProfilePackageBusy(true)
    try {
      const result = await exportBrowserProfilePackage(profileExportIds, options)
      if (result.cancelled) return
      const warning = result.warnings?.[0]
      const summary = `已导出 ${result.profileCount} 个实例${result.portableLoginCount ? `，其中 ${result.portableLoginCount} 个包含可迁移登录态` : ''}`
      if (warning) toast.warning(`${summary}；${warning}`)
      else toast.success(summary)
      setProfileExportIds([])
    } catch (error) {
      toast.error(error instanceof Error ? error.message : '导出实例失败')
    } finally {
      setProfilePackageBusy(false)
    }
  }

  const executeProfileImport = async (actions: BrowserProfilePackageImportAction[], migrationPassword: string) => {
    if (!profileImportPreview) return
    const preview = profileImportPreview
    setProfilePackageBusy(true)
    try {
      const result = await importBrowserProfilePackageWithOptions(preview.zipPath, 'new', true, actions, migrationPassword)
      if (result.cancelled) return
      const warning = result.warnings?.[0]
      const summary = result.message || `已导入 ${result.importedCount} 个实例`
      if (warning) toast.warning(`${summary}；${warning}`)
      else toast.success(summary)
      setProfileImportPreview(null)
      await loadProfiles()
    } catch (error) {
      toast.error(error instanceof Error ? error.message : '导入实例失败')
    } finally {
      setProfilePackageBusy(false)
    }
  }

  const handleSpeedTest = async (profile: BrowserProfile) => {
    if (!profile.proxyId) {
      toast.warning('当前实例没有绑定代理')
      return
    }
    try {
      const result = await browserProxyTestSpeed(profile.proxyId)
      toast.success(result.ok ? `代理延迟 ${result.latencyMs} ms` : result.error || '代理测速失败')
    } catch (error) {
      toast.error(error instanceof Error ? error.message : '代理测速失败')
    }
  }

  const saveProfileProxy = async (profile: BrowserProfile, proxy: BrowserProxy) => {
    try {
      const updated = await updateBrowserProfile(profile.profileId, {
        profileName: profile.profileName,
        userDataDir: profile.userDataDir,
        coreId: profile.coreId,
        restoreLastSession: profile.restoreLastSession,
        fingerprintArgs: profile.fingerprintArgs,
        proxyId: proxy.proxyId,
        proxyConfig: '',
        memoryLimitMb: profile.memoryLimitMb || 0,
        launchArgs: profile.launchArgs,
        tags: profile.tags,
        keywords: profile.keywords || [],
        groupId: profile.groupId || '',
      })
      mergeProfileState(updated || { ...profile, proxyId: proxy.proxyId, proxyConfig: '' })
      toast.success('代理已切换')
    } catch (error) {
      toast.error(error instanceof Error ? error.message : '切换代理失败')
      throw error
    }
  }

  const confirmDelete = async () => {
    if (!deleteProfile) return
    const profileId = deleteProfile.profileId
    try {
      await deleteBrowserProfile(profileId)
      toast.success('实例已移入回收站')
      setDeleteProfile(null)
      if (detailProfileId === profileId) setDetailProfileId(null)
      setSelectedIds((current) => {
        const next = new Set(current)
        next.delete(profileId)
        return next
      })
      await loadProfiles()
    } catch (error) {
      toast.error(error instanceof Error ? error.message : '删除实例失败')
    }
  }

  const openRowMenu = (event: MouseEvent, profile: BrowserProfile) => {
    event.stopPropagation()
    const rect = event.currentTarget.getBoundingClientRect()
    setFilterOpen(false)
    setManageOpen(false)
    setRowMenu({
      profile,
      x: Math.min(rect.left, window.innerWidth - 216),
      y: Math.min(rect.bottom + 6, window.innerHeight - 360),
    })
  }

  const runMenuAction = async (action: string, profile: BrowserProfile) => {
    setRowMenu(null)
    if (action === 'edit') navigate(`/browser/edit/${profile.profileId}`)
    if (action === 'copy') navigate(`/browser/copy/${profile.profileId}`)
    if (action === 'restart') await handleRestart(profile.profileId)
    if (action === 'stop') await handleStop(profile.profileId)
    if (action === 'folder') await handleOpenDataDir(profile)
    if (action === 'export') await handleExportProfile(profile)
    if (action === 'speed') await handleSpeedTest(profile)
    if (action === 'proxy') setProxyPickerProfile(profile)
    if (action === 'keywords') setKeywordsProfile(profile)
    if (action === 'extensions') setExtensionsProfile(profile)
    if (action === 'code') setLaunchCodeProfile(profile)
    if (action === 'delete') setDeleteProfile(profile)
  }

  const resolveBadgeMeta = (profile: BrowserProfile) => {
    const status = getProfileStatus(profile)
    const starting = isProfileStarting(profile.profileId)
    const stopping = isProfileStopping(profile.profileId)
    const runtimeState = normalizeBrowserRuntimeState(profile)
    const runtimeRunning = runtimeState === 'running'
    const runtimeStoppable = isBrowserRuntimeStoppable(profile)
    const dotClass =
      runtimeState === 'failed' || profile.lastError
        ? 'error'
        : starting || stopping
          ? 'warn'
          : runtimeRunning
            ? 'running'
            : ''
    const pillClass =
      runtimeState === 'failed' || profile.lastError
        ? 'danger'
        : starting || stopping
          ? 'warn'
          : runtimeRunning
            ? 'sage'
            : ''
    return { status, starting, stopping, runtimeRunning, runtimeStoppable, dotClass, pillClass }
  }

  return (
    <div className="bp-content" onClick={closeTransient}>
      {/* Hero + KPI Strip */}
      <section className="bp-hero">
        <div>
          <h1>
            环境矩阵
            <em>{filteredProfiles.length}</em>
          </h1>
          <p>独立指纹隔离与代理绑定工作台 · 点击任意环境卡片即可展开详情抽屉。</p>
        </div>
        <div className="bp-kpi-strip">
          <div className="bp-kpi-pill">
            <span>全部环境</span>
            <strong>{profiles.length}</strong>
          </div>
          <div className="bp-kpi-pill sage">
            <span>运行中</span>
            <strong>{runningCount}</strong>
          </div>
          <div className="bp-kpi-pill">
            <span>可用代理</span>
            <strong>{proxies.length}</strong>
          </div>
          {errorCount > 0 ? (
            <div className="bp-kpi-pill danger">
              <span>异常</span>
              <strong>{errorCount}</strong>
            </div>
          ) : null}
        </div>
      </section>

      {/* Filter & View Bar */}
      <div className="bp-filter-bar">
        <label className="bp-search">
          <MagnifyingGlass size={15} weight="regular" />
          <input
            value={searchValue}
            onChange={(event) => setFilters({ ...filters, keyword: event.target.value, kwSearch: '' })}
            placeholder="搜索环境名称、快捷码、分组、代理或标签…"
          />
        </label>

        <button
          className={`bp-chip${filters.status === '' && !filters.groupId ? ' active' : ''}`}
          type="button"
          onClick={(event) => {
            event.stopPropagation()
            setFilters({ ...filters, status: '', groupId: '' })
          }}
        >
          全部
        </button>
        <button
          className={`bp-chip${filters.status === 'running' ? ' active' : ''}`}
          type="button"
          onClick={(event) => {
            event.stopPropagation()
            updateStatus('running')
          }}
        >
          运行中
        </button>
        <button
          className={`bp-chip${filters.status === 'stopped' ? ' active' : ''}`}
          type="button"
          onClick={(event) => {
            event.stopPropagation()
            updateStatus('stopped')
          }}
        >
          已停止
        </button>
        {groups.slice(0, 3).map((group) => (
          <button
            className={`bp-chip${filters.groupId === group.groupId ? ' active' : ''}`}
            type="button"
            key={group.groupId}
            onClick={(event) => {
              event.stopPropagation()
              setFilters({ ...filters, groupId: filters.groupId === group.groupId ? '' : group.groupId })
            }}
          >
            {group.groupName}
          </button>
        ))}

        <span className="fish-spacer" />

        {/* 卡片 / 列表 双视图直切 */}
        <div className="bp-view-toggle" role="group" aria-label="视图切换" onClick={(event) => event.stopPropagation()}>
          <button
            type="button"
            className={viewMode === 'card' ? 'active' : ''}
            onClick={() => setViewMode('card')}
          >
            <SquaresFour size={15} weight={viewMode === 'card' ? 'duotone' : 'regular'} />
            卡片
          </button>
          <button
            type="button"
            className={viewMode === 'table' ? 'active' : ''}
            onClick={() => setViewMode('table')}
          >
            <List size={15} weight={viewMode === 'table' ? 'duotone' : 'regular'} />
            列表
          </button>
        </div>

        <button
          className={`bp-btn${hasAdvancedFilter ? ' soft' : ''}`}
          type="button"
          onClick={(event) => {
            event.stopPropagation()
            setManageOpen(false)
            setFilterOpen((value) => !value)
          }}
        >
          <SlidersHorizontal size={15} weight={hasAdvancedFilter ? 'duotone' : 'regular'} />
          筛选
        </button>

        <button
          className="bp-icon-btn"
          type="button"
          title="同步刷新"
          onClick={(event) => {
            event.stopPropagation()
            void loadProfiles()
          }}
        >
          <ArrowsClockwise size={15} weight="regular" />
        </button>

        <button
          className="bp-icon-btn"
          type="button"
          title="更多管理"
          onClick={(event) => {
            event.stopPropagation()
            setFilterOpen(false)
            setManageOpen((value) => !value)
          }}
        >
          <DotsThree size={18} weight="bold" />
        </button>

        {filterOpen ? (
          <div className="fish-menu fish-filter-panel" onClick={(event) => event.stopPropagation()}>
            <div className="fish-filter-grid">
              <div className="fish-field">
                <label>分组</label>
                <select
                  className="fish-select"
                  value={filters.groupId}
                  onChange={(event) => setFilters({ ...filters, groupId: event.target.value })}
                >
                  <option value="">全部分组</option>
                  <option value="__ungrouped__">未分组</option>
                  {groups.map((group) => (
                    <option value={group.groupId} key={group.groupId}>{group.groupName}</option>
                  ))}
                </select>
              </div>
              <div className="fish-field">
                <label>代理</label>
                <select
                  className="fish-select"
                  value={filters.proxyId}
                  onChange={(event) => setFilters({ ...filters, proxyId: event.target.value })}
                >
                  <option value="">全部代理</option>
                  <option value="__none__">直连 / 无代理</option>
                  {proxies.map((proxy) => (
                    <option value={proxy.proxyId} key={proxy.proxyId}>{proxy.proxyName || proxy.proxyId}</option>
                  ))}
                </select>
              </div>
              <div className="fish-field">
                <label>内核</label>
                <select
                  className="fish-select"
                  value={filters.coreId}
                  onChange={(event) => setFilters({ ...filters, coreId: event.target.value })}
                >
                  <option value="">全部内核</option>
                  {cores.map((core) => (
                    <option value={core.coreId} key={core.coreId}>{core.coreName}</option>
                  ))}
                </select>
              </div>
            </div>
            {hasAdvancedFilter ? (
              <button className="bp-btn sm" type="button" style={{ marginTop: 10 }} onClick={clearAdvancedFilters}>
                <X size={14} />
                清除高级筛选
              </button>
            ) : null}
          </div>
        ) : null}

        {manageOpen ? (
          <div className="fish-menu" style={{ right: 0, top: 44 }} onClick={(event) => event.stopPropagation()}>
            <button className="fish-menu-item" type="button" onClick={() => { setSelectionMode(true); setManageOpen(false) }}>
              <CheckSquare size={15} weight="duotone" />批量操作
            </button>
            <button className="fish-menu-item" type="button" onClick={() => void handleImport()}>
              <UploadSimple size={15} weight="duotone" />导入环境
            </button>
            <button className="fish-menu-item" type="button" onClick={() => { setBackupOpen(true); setManageOpen(false) }}>
              <Archive size={15} weight="duotone" />备份与恢复
            </button>
            <button className="fish-menu-item" type="button" onClick={() => { setTrashOpen(true); setManageOpen(false) }}>
              <Trash size={15} weight="duotone" />回收站
            </button>
          </div>
        ) : null}
      </div>

      {/* Selection Batch Bar */}
      {selectionMode ? (
        <div className="fish-batch" style={{ marginBottom: 14 }} onClick={(event) => event.stopPropagation()}>
          <strong>已选择 {selectedIds.size} 个环境</strong>
          <button className="bp-btn sm" disabled={bulkBusy || selectedIds.size === 0} type="button" onClick={() => void handleBatchStart()}>
            <Play size={14} weight="duotone" />启动
          </button>
          <button className="bp-btn sm" disabled={bulkBusy || selectedIds.size === 0} type="button" onClick={() => void handleBatchStop()}>
            <StopCircle size={14} weight="duotone" />停止
          </button>
          <button className="bp-btn sm" disabled={bulkBusy || selectedIds.size === 0} type="button" onClick={() => void handleBatchExport()}>
            <DownloadSimple size={14} weight="regular" />导出
          </button>
          <button className="bp-btn sm" disabled={bulkBusy || selectedIds.size === 0} type="button" onClick={() => setBackupOpen(true)}>
            <Archive size={14} weight="duotone" />备份
          </button>
          <span className="fish-spacer" />
          <button className="bp-btn sm danger" disabled={bulkBusy || selectedIds.size === 0} type="button" onClick={() => setBatchDeleteOpen(true)}>
            <Trash size={14} weight="regular" />移到回收站
          </button>
          <button className="bp-icon-btn sm" type="button" title="退出批量操作" onClick={leaveSelectionMode}>
            <X size={14} weight="bold" />
          </button>
        </div>
      ) : null}

      {/* Main Content: Tactile Card Deck OR Clean Table */}
      {loading ? (
        <div className="fish-empty">
          <strong>正在读取环境</strong>
          <span>正在同步本地浏览器配置与实例运行状态…</span>
        </div>
      ) : filteredProfiles.length === 0 ? (
        <div className="fish-empty">
          <strong>没有匹配的浏览器环境</strong>
          <span>调整搜索关键词或筛选条件，或点击右上角「新建环境」。</span>
        </div>
      ) : viewMode === 'card' ? (
        <div className="bp-deck">
          {filteredProfiles.map((profile, index) => {
            const selected = selectedIds.has(profile.profileId)
            const { status, starting, stopping, runtimeStoppable, dotClass, pillClass } = resolveBadgeMeta(profile)
            const groupName = profile.groupId ? groupNameMap.get(profile.groupId) || profile.groupId : ''
            const proxyObj = profile.proxyId ? proxyMap.get(profile.proxyId) : undefined
            const direct = isDirectProxy(profile, proxyObj)
            const proxyName = direct
              ? '直连（点击设置）'
              : profile.proxyId
                ? proxyNameMap.get(profile.proxyId) || profile.proxyId
                : profile.proxyConfig
                  ? '自定义代理'
                  : '直连（点击设置）'
            const countryMeta = resolveCountryMeta(profile, proxyObj, profile.proxyId ? ipHealthOverrides[profile.proxyId] : undefined)
            const accounts = (profile.keywords || []).map((item) => item.trim()).filter(Boolean)
            const tags = (profile.tags || []).map((item) => item.trim()).filter(Boolean)
            const accExpanded = expandedAccounts.has(profile.profileId)
            const tagExpanded = expandedTags.has(profile.profileId)
            const visibleAccounts = accExpanded ? accounts : accounts.slice(0, 3)
            const hiddenAccountsCount = accounts.length - visibleAccounts.length
            const visibleTags = tagExpanded ? tags : tags.slice(0, 5)
            const hiddenTagsCount = tags.length - visibleTags.length
            const tone = `t${(index % 3) + 1}`

            return (
              <article
                key={profile.profileId}
                className={`bp-id-card${selected ? ' selected' : ''}`}
                onClick={() => (selectionMode ? toggleSelected(profile.profileId) : setDetailProfileId(profile.profileId))}
              >
                <div className="bp-id-top">
                  {selectionMode ? (
                    <button
                      type="button"
                      className={`fish-select-btn${selected ? ' selected' : ''}`}
                      onClick={(event) => {
                        event.stopPropagation()
                        toggleSelected(profile.profileId)
                      }}
                    >
                      {selected ? <CheckSquare size={16} weight="duotone" /> : <Square size={16} weight="regular" />}
                    </button>
                  ) : null}
                  <div className={`bp-emblem ${tone}`}>
                    {String(index + 1).padStart(2, '0')}
                    <span className={`bp-emblem-dot${dotClass ? ` ${dotClass}` : ''}`} />
                  </div>
                  <div className="bp-id-title-wrap">
                    <div className="bp-id-title-row">
                      <strong title={profile.profileName}>{profile.profileName}</strong>
                      <span className={`bp-pill${pillClass ? ` ${pillClass}` : ''}`}>{status.label}</span>
                    </div>
                    <div className="bp-id-sub">
                      <span className="mono">{profile.launchCode || profile.profileId.slice(0, 10)}</span>
                      {groupName ? (
                        <>
                          <span>·</span>
                          <span>{groupName}</span>
                        </>
                      ) : null}
                    </div>
                  </div>
                </div>

                {/* 核心网络参数：IP 所属国家 + 代理节点快捷设置 */}
                <div className="bp-spec" onClick={(event) => event.stopPropagation()}>
                  <div className="bp-spec-r">
                    <span className="bp-spec-label">
                      <MapPin size={13} weight="duotone" />
                      IP 国家
                    </span>
                    <div className="bp-spec-val">
                      <span
                        className={`bp-country-badge${countryMeta.muted ? ' muted' : ''}`}
                        title={countryMeta.tooltip}
                      >
                        <span>{countryMeta.label}</span>
                        {countryMeta.isResidential ? <em className="bp-country-tag" style={{ fontStyle: 'normal' }}>住宅</em> : null}
                      </span>
                      {countryMeta.canProbe ? (
                        <button
                          type="button"
                          className="bp-probe-btn"
                          title="检测代理出口 IP 归属国家"
                          disabled={probingProxyId === profile.proxyId}
                          onClick={() => void handleProbeProxyCountry(profile.proxyId)}
                        >
                          <ArrowsClockwise size={11} weight="bold" />
                          {probingProxyId === profile.proxyId ? '检测中' : countryMeta.muted ? '检测' : '刷新'}
                        </button>
                      ) : null}
                    </div>
                  </div>
                  <div className="bp-spec-r">
                    <span className="bp-spec-label">
                      <GlobeHemisphereWest size={13} weight="duotone" />
                      代理节点
                    </span>
                    <div className="bp-spec-val">
                      <button
                        type="button"
                        className="bp-inline-proxy-btn"
                        title={`当前代理：${proxyName}（点击切换代理节点）`}
                        onClick={() => setProxyPickerProfile(profile)}
                      >
                        <span>{proxyName}</span>
                        {proxyObj?.lastTestOk && typeof proxyObj.lastLatencyMs === 'number' && !direct ? (
                          <em className="bp-inline-latency" style={{ fontStyle: 'normal' }}>
                            {proxyObj.lastLatencyMs}ms
                          </em>
                        ) : null}
                        <SlidersHorizontal size={12} weight="regular" />
                      </button>
                    </div>
                  </div>
                </div>

                {/* 多账号展示区 */}
                <div className="bp-card-block" onClick={(event) => event.stopPropagation()}>
                  <div className="bp-card-block-head">
                    <span className="bp-card-block-title">
                      <Users size={13} weight="duotone" />
                      关联账号
                      {accounts.length > 0 ? <span className="bp-count-dot">{accounts.length}</span> : null}
                    </span>
                    <button
                      type="button"
                      className="bp-card-micro-btn"
                      title="管理此环境的关联账号"
                      onClick={() => setKeywordsProfile(profile)}
                    >
                      <Plus size={11} weight="bold" />
                      管理
                    </button>
                  </div>
                  <div className="bp-chip-wrap">
                    {accounts.length === 0 ? (
                      <button
                        type="button"
                        className="bp-acc-empty"
                        onClick={() => setKeywordsProfile(profile)}
                      >
                        <Plus size={11} weight="bold" />
                        添加关联账号
                      </button>
                    ) : (
                      <>
                        {visibleAccounts.map((acc, accIndex) => (
                          <button
                            key={`${profile.profileId}-acc-${accIndex}-${acc}`}
                            type="button"
                            className="bp-acc-chip"
                            title={`${acc}（单击复制）`}
                            onClick={() => void copyAccountText(acc)}
                          >
                            <span>{acc}</span>
                            <Copy size={11} weight="regular" />
                          </button>
                        ))}
                        {hiddenAccountsCount > 0 ? (
                          <button
                            type="button"
                            className="bp-more-chip"
                            onClick={() => toggleExpandedAccounts(profile.profileId)}
                          >
                            +{hiddenAccountsCount} 个账号
                          </button>
                        ) : accounts.length > 3 ? (
                          <button
                            type="button"
                            className="bp-more-chip"
                            onClick={() => toggleExpandedAccounts(profile.profileId)}
                          >
                            收起
                          </button>
                        ) : null}
                      </>
                    )}
                  </div>
                </div>

                {/* 多标签展示区 */}
                <div className="bp-card-block" onClick={(event) => event.stopPropagation()}>
                  <div className="bp-card-block-head">
                    <span className="bp-card-block-title">
                      <Tag size={13} weight="duotone" />
                      标签
                      {tags.length > 0 ? <span className="bp-count-dot">{tags.length}</span> : null}
                    </span>
                  </div>
                  <div className="bp-chip-wrap">
                    {tags.length === 0 ? (
                      <span className="bp-pill" style={{ opacity: 0.65 }}>无标签</span>
                    ) : (
                      <>
                        {visibleTags.map((tag, idx) => (
                          <span key={tag} className={`bp-pill${idx === 0 ? ' accent' : ''}`}>{tag}</span>
                        ))}
                        {hiddenTagsCount > 0 ? (
                          <button
                            type="button"
                            className="bp-more-chip"
                            onClick={() => toggleExpandedTags(profile.profileId)}
                          >
                            +{hiddenTagsCount}
                          </button>
                        ) : tags.length > 5 ? (
                          <button
                            type="button"
                            className="bp-more-chip"
                            onClick={() => toggleExpandedTags(profile.profileId)}
                          >
                            收起
                          </button>
                        ) : null}
                      </>
                    )}
                  </div>
                </div>

                <div className="bp-card-foot" onClick={(event) => event.stopPropagation()}>
                  {profile.debugPort ? (
                    <span className="bp-code">:{profile.debugPort}</span>
                  ) : (
                    <span className="mono" style={{ fontSize: 11, color: 'var(--muted)' }}>
                      {formatUpdatedAt(profile.lastStartAt || profile.updatedAt)}
                    </span>
                  )}
                  <span className="fish-spacer" />
                  <button
                    type="button"
                    className={`bp-btn sm${runtimeStoppable ? ' running' : ' primary'}`}
                    disabled={starting || stopping}
                    onClick={() => void (runtimeStoppable ? handleStop(profile.profileId) : handleStart(profile.profileId))}
                  >
                    {starting ? '启动中' : stopping ? '停止中' : runtimeStoppable ? '停止' : '启动'}
                  </button>
                  <button
                    type="button"
                    className="bp-icon-btn sm"
                    title="快速详情"
                    onClick={() => setDetailProfileId(profile.profileId)}
                  >
                    <SidebarSimple size={15} weight="duotone" />
                  </button>
                  <button
                    type="button"
                    className="bp-icon-btn sm"
                    title="更多操作"
                    onClick={(event) => openRowMenu(event, profile)}
                  >
                    <DotsThree size={17} weight="bold" />
                  </button>
                </div>
              </article>
            )
          })}
        </div>
      ) : (
        <div className="bp-table-wrap">
          <table className="bp-table">
            <thead>
              <tr>
                {selectionMode ? <th style={{ width: 42 }} /> : null}
                <th>环境与标签</th>
                <th>关联账号</th>
                <th style={{ width: 108 }}>状态</th>
                <th>IP 国家</th>
                <th>代理节点</th>
                <th style={{ width: 158, textAlign: 'right' }}>操作</th>
              </tr>
            </thead>
            <tbody>
              {filteredProfiles.map((profile, index) => {
                const selected = selectedIds.has(profile.profileId)
                const { status, starting, stopping, runtimeStoppable, dotClass, pillClass } = resolveBadgeMeta(profile)
                const groupName = profile.groupId ? groupNameMap.get(profile.groupId) || profile.groupId : ''
                const proxyObj = profile.proxyId ? proxyMap.get(profile.proxyId) : undefined
                const direct = isDirectProxy(profile, proxyObj)
                const proxyName = direct
                  ? '直连'
                  : profile.proxyId
                    ? proxyNameMap.get(profile.proxyId) || profile.proxyId
                    : profile.proxyConfig
                      ? '自定义代理'
                      : '直连'
                const countryMeta = resolveCountryMeta(profile, proxyObj, profile.proxyId ? ipHealthOverrides[profile.proxyId] : undefined)
                const accounts = (profile.keywords || []).map((item) => item.trim()).filter(Boolean)
                const tags = (profile.tags || []).map((item) => item.trim()).filter(Boolean)
                const tone = `t${(index % 3) + 1}`

                return (
                  <tr
                    key={profile.profileId}
                    className={selected ? 'selected' : ''}
                    onClick={() => (selectionMode ? toggleSelected(profile.profileId) : setDetailProfileId(profile.profileId))}
                  >
                    {selectionMode ? (
                      <td onClick={(event) => event.stopPropagation()}>
                        <button
                          type="button"
                          className={`fish-select-btn${selected ? ' selected' : ''}`}
                          onClick={() => toggleSelected(profile.profileId)}
                        >
                          {selected ? <CheckSquare size={16} weight="duotone" /> : <Square size={16} weight="regular" />}
                        </button>
                      </td>
                    ) : null}
                    <td>
                      <div style={{ display: 'flex', alignItems: 'center', gap: 10 }}>
                        <div className={`bp-emblem ${tone}`} style={{ width: 34, height: 34, borderRadius: 9, fontSize: 11.5 }}>
                          {String(index + 1).padStart(2, '0')}
                          <span className={`bp-emblem-dot${dotClass ? ` ${dotClass}` : ''}`} />
                        </div>
                        <div style={{ minWidth: 0 }}>
                          <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
                            <strong style={{ fontWeight: 640 }}>{profile.profileName}</strong>
                            {groupName ? <span className="bp-pill">{groupName}</span> : null}
                          </div>
                          <div style={{ display: 'flex', alignItems: 'center', flexWrap: 'wrap', gap: 5, marginTop: 3 }}>
                            <span className="mono" style={{ fontSize: 11, color: 'var(--muted)' }}>
                              {profile.launchCode || profile.profileId.slice(0, 10)}
                            </span>
                            {tags.slice(0, 4).map((tag, idx) => (
                              <span key={tag} className={`bp-pill${idx === 0 ? ' accent' : ''}`} style={{ height: 19, fontSize: 10.5 }}>
                                {tag}
                              </span>
                            ))}
                            {tags.length > 4 ? (
                              <span className="bp-code" title={tags.join('、')}>+{tags.length - 4}</span>
                            ) : null}
                          </div>
                        </div>
                      </div>
                    </td>
                    <td onClick={(event) => event.stopPropagation()}>
                      <div className="bp-chip-wrap" style={{ maxWidth: 260 }}>
                        {accounts.length === 0 ? (
                          <button type="button" className="bp-acc-empty" onClick={() => setKeywordsProfile(profile)}>
                            <Plus size={11} weight="bold" />添加
                          </button>
                        ) : (
                          <>
                            {accounts.slice(0, 2).map((acc, accIdx) => (
                              <button
                                key={`${profile.profileId}-tacc-${accIdx}-${acc}`}
                                type="button"
                                className="bp-acc-chip"
                                title={`${acc}（单击复制）`}
                                onClick={() => void copyAccountText(acc)}
                              >
                                <span>{acc}</span>
                                <Copy size={10} weight="regular" />
                              </button>
                            ))}
                            {accounts.length > 2 ? (
                              <button
                                type="button"
                                className="bp-more-chip"
                                title={accounts.join(' / ')}
                                onClick={() => setKeywordsProfile(profile)}
                              >
                                +{accounts.length - 2}
                              </button>
                            ) : null}
                          </>
                        )}
                      </div>
                    </td>
                    <td>
                      <span className={`bp-pill${pillClass ? ` ${pillClass}` : ''}`}>{status.label}</span>
                    </td>
                    <td onClick={(event) => event.stopPropagation()}>
                      <div style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
                        <span
                          className={`bp-country-badge${countryMeta.muted ? ' muted' : ''}`}
                          title={countryMeta.tooltip}
                        >
                          <span>{countryMeta.label}</span>
                          {countryMeta.isResidential ? <em className="bp-country-tag" style={{ fontStyle: 'normal' }}>住宅</em> : null}
                        </span>
                        {countryMeta.canProbe ? (
                          <button
                            type="button"
                            className="bp-probe-btn"
                            title="检测出口 IP 国家"
                            disabled={probingProxyId === profile.proxyId}
                            onClick={() => void handleProbeProxyCountry(profile.proxyId)}
                          >
                            <ArrowsClockwise size={11} weight="bold" />
                          </button>
                        ) : null}
                      </div>
                    </td>
                    <td onClick={(event) => event.stopPropagation()} style={{ maxWidth: 210 }}>
                      <button
                        type="button"
                        className="bp-inline-proxy-btn"
                        title={`当前代理：${proxyName}（点击切换）`}
                        onClick={() => setProxyPickerProfile(profile)}
                      >
                        <span>{proxyName}</span>
                        {proxyObj?.lastTestOk && typeof proxyObj.lastLatencyMs === 'number' && !direct ? (
                          <em className="bp-inline-latency" style={{ fontStyle: 'normal' }}>
                            {proxyObj.lastLatencyMs}ms
                          </em>
                        ) : null}
                        <SlidersHorizontal size={12} weight="regular" />
                      </button>
                    </td>
                    <td onClick={(event) => event.stopPropagation()}>
                      <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 6 }}>
                        <button
                          type="button"
                          className={`bp-btn sm${runtimeStoppable ? ' running' : ' primary'}`}
                          disabled={starting || stopping}
                          onClick={() => void (runtimeStoppable ? handleStop(profile.profileId) : handleStart(profile.profileId))}
                        >
                          {starting ? '启动中' : stopping ? '停止中' : runtimeStoppable ? '停止' : '启动'}
                        </button>
                        <button
                          type="button"
                          className="bp-icon-btn sm"
                          title="快速详情"
                          onClick={() => setDetailProfileId(profile.profileId)}
                        >
                          <SidebarSimple size={15} weight="duotone" />
                        </button>
                        <button
                          type="button"
                          className="bp-icon-btn sm"
                          title="更多操作"
                          onClick={(event) => openRowMenu(event, profile)}
                        >
                          <DotsThree size={17} weight="bold" />
                        </button>
                      </div>
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
      )}

      {/* Row Action Context Menu */}
      {rowMenu ? (
        <div
          className="fish-menu fixed"
          style={{ left: rowMenu.x, top: rowMenu.y }}
          onClick={(event) => event.stopPropagation()}
        >
          <button className="fish-menu-item" type="button" onClick={() => void runMenuAction('edit', rowMenu.profile)}>
            <PencilSimple size={15} weight="duotone" />编辑配置
          </button>
          <button className="fish-menu-item" type="button" onClick={() => void runMenuAction('restart', rowMenu.profile)}>
            <ArrowClockwise size={15} weight="regular" />重新启动
          </button>
          {isBrowserRuntimeStoppable(rowMenu.profile) ? (
            <button className="fish-menu-item" type="button" onClick={() => void runMenuAction('stop', rowMenu.profile)}>
              <StopCircle size={15} weight="duotone" />停止环境
            </button>
          ) : null}
          <button className="fish-menu-item" type="button" onClick={() => void runMenuAction('copy', rowMenu.profile)}>
            <Copy size={15} weight="duotone" />复制环境
          </button>
          <button className="fish-menu-item" type="button" onClick={() => void runMenuAction('code', rowMenu.profile)}>
            <Key size={15} weight="duotone" />快捷打开码
          </button>
          <div className="fish-menu-sep" />
          <button className="fish-menu-item" type="button" onClick={() => void runMenuAction('keywords', rowMenu.profile)}>
            <Users size={15} weight="duotone" />关联账号管理
          </button>
          <button className="fish-menu-item" type="button" onClick={() => void runMenuAction('extensions', rowMenu.profile)}>
            <PuzzlePiece size={15} weight="duotone" />实例扩展
          </button>
          <button className="fish-menu-item" type="button" onClick={() => void runMenuAction('proxy', rowMenu.profile)}>
            <ShareNetwork size={15} weight="duotone" />切换代理
          </button>
          <button className="fish-menu-item" type="button" onClick={() => void runMenuAction('speed', rowMenu.profile)}>
            <Gauge size={15} weight="duotone" />代理测速
          </button>
          <button className="fish-menu-item" type="button" onClick={() => void runMenuAction('folder', rowMenu.profile)}>
            <FolderOpen size={15} weight="duotone" />打开数据目录
          </button>
          <button className="fish-menu-item" type="button" onClick={() => void runMenuAction('export', rowMenu.profile)}>
            <DownloadSimple size={15} weight="regular" />导出环境
          </button>
          <div className="fish-menu-sep" />
          <button className="fish-menu-item danger" type="button" onClick={() => void runMenuAction('delete', rowMenu.profile)}>
            <Trash size={15} weight="duotone" />移到回收站
          </button>
        </div>
      ) : null}

      {/* Right Detail Drawer (Scheme B+) */}
      {detailProfile ? (
        <div className="bp-drawer-mask" onClick={() => setDetailProfileId(null)}>
          <aside className="bp-drawer" onClick={(event) => event.stopPropagation()}>
            <div className="bp-drawer-head">
              <strong style={{ fontSize: 15, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                {detailProfile.profileName}
              </strong>
              <span className={`bp-pill${resolveBadgeMeta(detailProfile).pillClass ? ` ${resolveBadgeMeta(detailProfile).pillClass}` : ''}`}>
                {getProfileStatus(detailProfile).label}
              </span>
              <span className="fish-spacer" />
              <button className="bp-icon-btn sm" type="button" onClick={() => setDetailProfileId(null)}>
                <X size={15} />
              </button>
            </div>
            <div className="bp-drawer-body">
              <div className="bp-drawer-card">
                <h4>环境概览</h4>
                <div className="fish-kv"><span>实例 ID</span><span>{detailProfile.profileId}</span></div>
                <div className="fish-kv"><span>快捷打开码</span><span>{detailProfile.launchCode || '—'}</span></div>
                <div className="fish-kv"><span>所属分组</span><span>{detailProfile.groupId ? groupNameMap.get(detailProfile.groupId) || detailProfile.groupId : '未分组'}</span></div>
                <div className="fish-kv"><span>最近使用</span><span>{formatUpdatedAt(detailProfile.lastStartAt || detailProfile.updatedAt)}</span></div>
              </div>

              <div className="bp-drawer-card">
                <h4>网络与运行态</h4>
                <div className="fish-kv"><span>代理节点</span><span>{detailProfile.proxyId ? proxyNameMap.get(detailProfile.proxyId) || detailProfile.proxyId : detailProfile.proxyConfig ? '自定义代理' : 'DIRECT'}</span></div>
                <div className="fish-kv"><span>进程 PID</span><span>{detailProfile.pid || '—'}</span></div>
                <div className="fish-kv"><span>调试端口</span><span>{detailProfile.debugPort || '—'}</span></div>
                {detailProfile.lastError ? (
                  <div className="fish-kv"><span>最近异常</span><span style={{ color: 'var(--red)' }}>{detailProfile.lastError}</span></div>
                ) : null}
              </div>

              <div className="bp-drawer-card">
                <h4>内核与设备档案</h4>
                <div className="fish-kv"><span>运行内核</span><span>{getProfileCoreLabel(detailProfile)}</span></div>
                <div className="fish-kv"><span>指纹参数</span><span>{detailProfile.fingerprintArgs?.length || 0} 项</span></div>
                {detailPersona ? (
                  <>
                    <div className="fish-kv">
                      <span>绑定档案</span>
                      <span>{detailPersona.templateId || (detailPersona.isLegacy ? '历史透传保护' : '未绑定')}</span>
                    </div>
                    <div className="fish-kv"><span>对齐预设</span><span>{detailPersona.preset}</span></div>
                  </>
                ) : null}
                <div className="fish-kv"><span>数据目录</span><span style={{ wordBreak: 'break-all' }}>{detailProfile.userDataDir || '—'}</span></div>
              </div>
            </div>
            <div className="bp-drawer-foot">
              <button
                type="button"
                className={`bp-btn${isBrowserRuntimeStoppable(detailProfile) ? ' running' : ' primary'}`}
                style={{ flex: 1, justifyContent: 'center' }}
                disabled={isProfileStarting(detailProfile.profileId) || isProfileStopping(detailProfile.profileId)}
                onClick={() =>
                  void (isBrowserRuntimeStoppable(detailProfile)
                    ? handleStop(detailProfile.profileId)
                    : handleStart(detailProfile.profileId))
                }
              >
                {isBrowserRuntimeStoppable(detailProfile) ? '停止实例' : '启动实例'}
              </button>
              <button
                type="button"
                className="bp-btn"
                onClick={() => navigate(`/browser/edit/${detailProfile.profileId}`)}
              >
                <PencilSimple size={15} weight="duotone" />
                编辑
              </button>
              <button
                type="button"
                className="bp-btn"
                onClick={() => navigate(`/browser/detail/${detailProfile.profileId}`)}
              >
                <ArrowSquareOut size={15} weight="regular" />
                完整详情
              </button>
            </div>
          </aside>
        </div>
      ) : null}

      {/* Confirm & Utility Modals */}
      {proxyErrorModal ? (
        <div className="ui-v2-backdrop">
          <div className="ui-v2-modal">
            <div className="ui-v2-modal-head"><strong>代理不可用</strong></div>
            <div className="ui-v2-modal-body"><p>{proxyErrorMsg || '当前代理配置无法启动。'}</p></div>
            <div className="ui-v2-modal-foot">
              <button className="ui-v2-btn" type="button" onClick={() => { setProxyErrorModal(false); setPendingStartId(null) }}>取消</button>
              <button className="ui-v2-btn primary" type="button" onClick={() => pendingStartId && void handleStartDirect(pendingStartId)}>使用直连启动</button>
            </div>
          </div>
        </div>
      ) : null}

      {deleteProfile ? (
        <div className="ui-v2-backdrop">
          <div className="ui-v2-modal">
            <div className="ui-v2-modal-head"><strong>移到回收站</strong></div>
            <div className="ui-v2-modal-body"><p>确定将「{deleteProfile.profileName}」移到回收站？3 天内可以恢复。</p></div>
            <div className="ui-v2-modal-foot">
              <button className="ui-v2-btn" type="button" onClick={() => setDeleteProfile(null)}>取消</button>
              <button className="ui-v2-btn danger" type="button" onClick={() => void confirmDelete()}>确认删除</button>
            </div>
          </div>
        </div>
      ) : null}

      {batchDeleteOpen ? (
        <div className="ui-v2-backdrop">
          <div className="ui-v2-modal">
            <div className="ui-v2-modal-head"><strong>批量移到回收站</strong></div>
            <div className="ui-v2-modal-body"><p>确定将选中的 {selectedIds.size} 个实例移到回收站？3 天内可以恢复。</p></div>
            <div className="ui-v2-modal-foot">
              <button className="ui-v2-btn" type="button" disabled={bulkBusy} onClick={() => setBatchDeleteOpen(false)}>取消</button>
              <button className="ui-v2-btn danger" type="button" disabled={bulkBusy} onClick={() => void confirmBatchDelete()}>{bulkBusy ? '删除中' : '确认删除'}</button>
            </div>
          </div>
        </div>
      ) : null}

      {keywordsProfile ? <FishKeywordsModal profile={keywordsProfile} onClose={() => setKeywordsProfile(null)} onChanged={loadProfiles} /> : null}
      {extensionsProfile ? <FishProfileExtensionsModal profile={extensionsProfile} onClose={() => setExtensionsProfile(null)} /> : null}
      {launchCodeProfile ? <FishLaunchCodeModal profile={launchCodeProfile} onClose={() => setLaunchCodeProfile(null)} onChanged={loadProfiles} /> : null}
      {proxyPickerProfile ? <FishProxyPickerModal profile={proxyPickerProfile} proxies={proxies} onSelect={(proxy) => saveProfileProxy(proxyPickerProfile, proxy)} onClose={() => setProxyPickerProfile(null)} /> : null}
      {trashOpen ? <FishTrashModal onClose={() => setTrashOpen(false)} onChanged={loadProfiles} /> : null}
      {backupOpen ? <FishBackupModal selectedProfiles={selectedProfiles} runningCount={runningCount} onClose={() => setBackupOpen(false)} /> : null}
      <ProfilePackageExportModal
        open={profileExportIds.length > 0}
        profileCount={profileExportIds.length}
        busy={profilePackageBusy}
        onClose={() => setProfileExportIds([])}
        onConfirm={(options) => { void executeProfileExport(options) }}
      />
      <ProfilePackageConflictModal
        preview={profileImportPreview}
        busy={profilePackageBusy}
        onClose={() => setProfileImportPreview(null)}
        onConfirm={(actions, migrationPassword) => { void executeProfileImport(actions, migrationPassword) }}
      />
      {opError ? (
        <div className="ui-v2-backdrop">
          <div className="ui-v2-modal">
            <div className="ui-v2-modal-head"><strong>操作失败</strong></div>
            <div className="ui-v2-modal-body"><p>{opError}</p></div>
            <div className="ui-v2-modal-foot"><button className="ui-v2-btn primary" type="button" onClick={() => setOpError('')}>知道了</button></div>
          </div>
        </div>
      ) : null}
    </div>
  )
}
