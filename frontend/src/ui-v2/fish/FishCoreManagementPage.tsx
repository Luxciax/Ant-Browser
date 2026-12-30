import { useCallback, useEffect, useMemo, useState } from 'react'
import {
  ArrowsClockwise,
  Cpu,
  DotsThree,
  DownloadSimple,
  FolderOpen,
  GearSix,
  MagnifyingGlass,
  PencilSimple,
  Plus,
  Scan,
  Star,
  Trash,
  UploadSimple,
} from './AppIcons'
import { toast } from '../../shared/components'
import type { BrowserCore, BrowserCoreExtended, BrowserCoreInput, BrowserCoreValidateResult, BrowserProxy, BrowserSettings } from '../../modules/browser/types'
import {
  BrowserCoreDownload,
  deleteBrowserCore,
  detectBrowserCoreBackend,
  detectBrowserCorePathBackend,
  fetchBrowserCores,
  fetchBrowserProxies,
  fetchBrowserSettings,
  fetchCoreExtendedInfo,
  importLocalBrowserCore,
  openCorePath,
  redownloadBrowserCore,
  saveBrowserCore,
  saveBrowserSettings,
  scanBrowserCores,
  setDefaultBrowserCore,
  validateBrowserCorePath,
} from '../../modules/browser/api'
import type { CoreDisplayInfo, CoreDownloadForm, CoreDownloadProgress, CoreEditForm, CoreSettingsForm } from '../../modules/browser/pages/coreManagement.types'
import { fetchCoreDownloadRecommendation, type CoreDownloadRecommendation } from '../../modules/browser/pages/coreManagement/coreDownloadRecommendation'
import { FishConfirm } from './FishFormPrimitives'
import { FishCoreDownloadModal, FishCoreEditModal, FishCoreSettingsModal } from './FishCoreModals'
import './fish-core.css'

const defaultSettings: BrowserSettings = {
  userDataRoot: '',
  defaultFingerprintArgs: [],
  defaultLaunchArgs: [],
  defaultStartUrls: [],
  lightStartEnabled: true,
  restoreLastSession: true,
  startReadyTimeoutMs: 3000,
  startStableWindowMs: 1200,
  defaultConnectorType: 'xray',
}

function compactList(values: string[]) {
  if (!values.length) return '—'
  return values.join(' · ')
}

export function FishCoreManagementPage() {
  const [cores, setCores] = useState<BrowserCore[]>([])
  const [displayList, setDisplayList] = useState<CoreDisplayInfo[]>([])
  const [settings, setSettings] = useState<BrowserSettings>(defaultSettings)
  const [proxies, setProxies] = useState<BrowserProxy[]>([])
  const [loading, setLoading] = useState(true)
  const [keyword, setKeyword] = useState('')
  const [scanning, setScanning] = useState(false)
  const [importing, setImporting] = useState(false)
  const [importProgress, setImportProgress] = useState<CoreDownloadProgress | null>(null)
  const [rowMenuId, setRowMenuId] = useState<string | null>(null)

  const [settingsOpen, setSettingsOpen] = useState(false)
  const [settingsForm, setSettingsForm] = useState<CoreSettingsForm>({ userDataRoot: '', defaultFingerprintArgs: '', defaultLaunchArgs: '', defaultStartUrls: '', lightStartEnabled: true, restoreLastSession: true, startReadyTimeoutMs: 3000, startStableWindowMs: 1200 })
  const [savingSettings, setSavingSettings] = useState(false)

  const [editOpen, setEditOpen] = useState(false)
  const [editingCore, setEditingCore] = useState<BrowserCore | null>(null)
  const [editForm, setEditForm] = useState<CoreEditForm>({ coreName: '', corePath: '' })
  const [savingCore, setSavingCore] = useState(false)
  const [detectingEditBackend, setDetectingEditBackend] = useState(false)
  const [detectingCoreId, setDetectingCoreId] = useState<string | null>(null)
  const [pathValidating, setPathValidating] = useState(false)
  const [pathValidation, setPathValidation] = useState<BrowserCoreValidateResult | null>(null)

  const [deleteCore, setDeleteCore] = useState<CoreDisplayInfo | null>(null)
  const [deleteBusy, setDeleteBusy] = useState(false)

  const [downloadOpen, setDownloadOpen] = useState(false)
  const [downloadForm, setDownloadForm] = useState<CoreDownloadForm>({ name: '', url: '', proxyMode: 'system', proxyId: '', mode: 'download' })
  const [downloadProgress, setDownloadProgress] = useState<CoreDownloadProgress | null>(null)
  const [recommendation, setRecommendation] = useState<CoreDownloadRecommendation | null>(null)
  const [recommendationLoading, setRecommendationLoading] = useState(false)
  const [recommendationError, setRecommendationError] = useState('')

  const loadData = useCallback(async () => {
    setLoading(true)
    try {
      const [settingsData, coreList, extendedInfo, proxyList] = await Promise.all([fetchBrowserSettings(), fetchBrowserCores(), fetchCoreExtendedInfo(), fetchBrowserProxies()])
      setSettings(settingsData)
      setCores(coreList)
      setProxies(proxyList)
      const extendedMap = new Map<string, BrowserCoreExtended>(extendedInfo.map((item) => [item.coreId, item]))
      const rows = await Promise.all(coreList.map(async (core): Promise<CoreDisplayInfo> => {
        const validation = await validateBrowserCorePath(core.corePath)
        const extended = extendedMap.get(core.coreId)
        return { coreId: core.coreId, coreName: core.coreName, corePath: core.corePath, fingerprintBackend: core.fingerprintBackend, isDefault: core.isDefault, pathValid: validation.valid, pathMessage: validation.message, chromeVersion: extended?.chromeVersion || '', instanceCount: extended?.instanceCount || 0 }
      }))
      setDisplayList(rows)
    } catch (error) {
      toast.error(error instanceof Error ? error.message : '加载内核失败')
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    void loadData()
    const runtime = (window as Window & { runtime?: { EventsOn?: (event: string, callback: (payload: any) => void) => (() => void) | void } }).runtime
    const offDownload = runtime?.EventsOn?.('download:progress', (data: CoreDownloadProgress) => {
      setDownloadProgress(data)
      if (data.phase === 'done') {
        toast.success(data.message)
        window.setTimeout(() => { setDownloadOpen(false); setDownloadProgress(null); void loadData() }, 1500)
      } else if (data.phase === 'error') {
        toast.error(data.message)
      }
    }) || (() => {})
    const offImport = runtime?.EventsOn?.('core-import:progress', (data: CoreDownloadProgress) => {
      setImportProgress(data)
      if (data.phase === 'done' || data.phase === 'error') window.setTimeout(() => setImportProgress(null), 1200)
    }) || (() => {})
    return () => { offDownload(); offImport() }
  }, [loadData])

  useEffect(() => {
    const timer = window.setTimeout(() => {
      if (!editOpen || !editForm.corePath.trim()) { if (!editForm.corePath.trim()) setPathValidation(null); return }
      setPathValidating(true)
      void validateBrowserCorePath(editForm.corePath).then(setPathValidation).finally(() => setPathValidating(false))
    }, 500)
    return () => window.clearTimeout(timer)
  }, [editForm.corePath, editOpen])

  const filteredRows = useMemo(() => {
    const q = keyword.trim().toLowerCase()
    if (!q) return displayList
    return displayList.filter((row) => `${row.coreName} ${row.corePath} ${row.chromeVersion}`.toLowerCase().includes(q))
  }, [displayList, keyword])

  const validCount = displayList.filter((row) => row.pathValid).length
  const instanceCount = displayList.reduce((sum, row) => sum + row.instanceCount, 0)
  const defaultCore = displayList.find((row) => row.isDefault)

  const openSettings = () => {
    setSettingsForm({ userDataRoot: settings.userDataRoot, defaultFingerprintArgs: settings.defaultFingerprintArgs.join('\n'), defaultLaunchArgs: settings.defaultLaunchArgs.join('\n'), defaultStartUrls: settings.defaultStartUrls.join('\n'), lightStartEnabled: settings.lightStartEnabled, restoreLastSession: settings.restoreLastSession, startReadyTimeoutMs: settings.startReadyTimeoutMs, startStableWindowMs: settings.startStableWindowMs })
    setSettingsOpen(true)
  }

  const saveSettings = async () => {
    setSavingSettings(true)
    try {
      const next: BrowserSettings = {
        userDataRoot: settingsForm.userDataRoot.trim(),
        defaultFingerprintArgs: settingsForm.defaultFingerprintArgs.split('\n').map((item) => item.trim()).filter(Boolean),
        defaultLaunchArgs: settingsForm.defaultLaunchArgs.split('\n').map((item) => item.trim()).filter(Boolean),
        defaultStartUrls: settingsForm.defaultStartUrls.split('\n').map((item) => item.trim()).filter(Boolean),
        lightStartEnabled: settingsForm.lightStartEnabled,
        restoreLastSession: settingsForm.restoreLastSession,
        startReadyTimeoutMs: Math.max(1000, Number(settingsForm.startReadyTimeoutMs) || 3000),
        startStableWindowMs: Math.max(0, Number(settingsForm.startStableWindowMs) || 1200),
        defaultConnectorType: settings.defaultConnectorType || 'xray',
      }
      await saveBrowserSettings(next)
      setSettings(next)
      setSettingsOpen(false)
      toast.success('全局浏览器基线已保存')
    } catch (error) { toast.error(error instanceof Error ? error.message : '保存失败') } finally { setSavingSettings(false) }
  }

  const openAdd = () => { setEditingCore(null); setEditForm({ coreName: '', corePath: '' }); setPathValidation(null); setEditOpen(true) }
  const openEdit = (row: CoreDisplayInfo) => {
    const core = cores.find((item) => item.coreId === row.coreId)
    if (!core) return
    setEditingCore(core)
    setEditForm({ coreName: core.coreName, corePath: core.corePath, fingerprintBackend: core.fingerprintBackend })
    setPathValidation({ valid: row.pathValid, message: row.pathMessage })
    setEditOpen(true)
  }

  const saveCore = async () => {
    if (!editForm.coreName.trim()) { toast.error('请输入内核名称'); return }
    if (!editForm.corePath.trim()) { toast.error('请输入内核路径'); return }
    setSavingCore(true)
    try {
      const input: BrowserCoreInput = { coreId: editingCore?.coreId || `core-${Date.now()}`, coreName: editForm.coreName.trim(), corePath: editForm.corePath.trim(), fingerprintBackend: editForm.fingerprintBackend || 'auto', isDefault: editingCore?.isDefault || false }
      await saveBrowserCore(input)
      setEditOpen(false)
      await loadData()
      toast.success(editingCore ? '内核已更新' : '内核已添加')
    } catch (error) { toast.error(error instanceof Error ? error.message : '保存失败') } finally { setSavingCore(false) }
  }

  const handleScan = async () => {
    setScanning(true)
    try { await scanBrowserCores(); await loadData(); toast.success('扫描完成') }
    catch (error) { toast.error(error instanceof Error ? error.message : '扫描失败') }
    finally { setScanning(false) }
  }

  const handleImport = async () => {
    setImporting(true)
    setImportProgress({ phase: 'selecting', progress: 0, message: '请选择本地内核包…' })
    try {
      const imported = await importLocalBrowserCore()
      if (!imported) { setImportProgress(null); return }
      await loadData(); toast.success(`已导入：${imported.coreName}`)
    } catch (error) { toast.error(error instanceof Error ? error.message : '导入失败') }
    finally { setImporting(false) }
  }

  const setDefaultCore = async (coreId: string) => {
    try { await setDefaultBrowserCore(coreId); await loadData(); toast.success('已设为默认内核') }
    catch (error) { toast.error(error instanceof Error ? error.message : '设置失败') }
  }

  const confirmDelete = async () => {
    if (!deleteCore) return
    setDeleteBusy(true)
    try { await deleteBrowserCore(deleteCore.coreId); setDeleteCore(null); await loadData(); toast.success('内核已删除') }
    catch (error) { toast.error(error instanceof Error ? error.message : '删除失败') }
    finally { setDeleteBusy(false) }
  }

  const openPath = async (path: string) => {
    try { const opened = await openCorePath(path); if (!opened) toast.warning('当前环境不支持打开目录') }
    catch (error) { toast.error(error instanceof Error ? error.message : '打开目录失败') }
  }

  const handleDetectCoreBackend = async (row: CoreDisplayInfo) => {
    setDetectingCoreId(row.coreId)
    try {
      const result = await detectBrowserCoreBackend(row.coreId)
      await loadData()
      toast.success(result.message || `已识别所属：${result.fingerprintBackend || 'generic-chromium'}`)
    } catch (error) {
      toast.error(error instanceof Error ? error.message : '自动检测内核所属失败')
    } finally {
      setDetectingCoreId(null)
    }
  }

  const handleDetectEditBackend = async () => {
    const corePath = editForm.corePath.trim()
    if (!corePath) { toast.error('请先填写内核路径'); return }
    setDetectingEditBackend(true)
    try {
      const result = await detectBrowserCorePathBackend(corePath)
      if (result.fingerprintBackend) {
        setEditForm((current) => ({ ...current, fingerprintBackend: result.fingerprintBackend }))
      }
      toast.success(result.message || `已识别所属：${result.fingerprintBackend || 'generic-chromium'}`)
    } catch (error) {
      toast.error(error instanceof Error ? error.message : '自动检测内核所属失败')
    } finally {
      setDetectingEditBackend(false)
    }
  }

  const loadRecommendation = async (provider: 'clearcote' | 'fingerprint-chromium' = 'fingerprint-chromium') => {
    setRecommendationLoading(true); setRecommendationError('')
    try {
      const runtime = (window as Window & { runtime?: { Environment?: () => Promise<{ platform?: string; arch?: string }> } }).runtime
      let env: { platform?: string; arch?: string } | null = null
      try { env = runtime?.Environment ? await runtime.Environment() : null } catch { env = null }
      const result = await fetchCoreDownloadRecommendation(env, undefined, provider)
      setRecommendation(result)
      if (!result) { setRecommendationError('当前环境没有可自动解压的 Release 压缩包'); return }
      setDownloadForm((current) => ({ ...current, url: current.url.trim() ? current.url : result.downloadUrl }))
    } catch (error) { setRecommendation(null); setRecommendationError(error instanceof Error ? error.message : '获取推荐地址失败') }
    finally { setRecommendationLoading(false) }
  }

  const openDownload = () => {
    setDownloadForm({ name: '', url: '', proxyMode: 'system', proxyId: '', mode: 'download' })
    setDownloadProgress(null); setRecommendation(null); setRecommendationError(''); setDownloadOpen(true); void loadRecommendation()
  }
  const openRedownload = (row: CoreDisplayInfo) => {
    setDownloadForm({ coreId: row.coreId, name: row.coreName, url: '', proxyMode: 'system', proxyId: '', mode: 'redownload', provider: row.fingerprintBackend === 'clearcote' ? 'clearcote' : 'fingerprint-chromium' })
    setDownloadProgress(null); setRecommendation(null); setRecommendationError(''); setDownloadOpen(true); void loadRecommendation(row.fingerprintBackend === 'clearcote' ? 'clearcote' : 'fingerprint-chromium')
  }

  const startDownload = async () => {
    if (!downloadForm.name.trim() || !downloadForm.url.trim()) { toast.error('请输入名称和下载地址'); return }
    if (downloadForm.mode === 'redownload' && !downloadForm.coreId) { toast.error('缺少内核 ID'); return }
    setDownloadProgress({ phase: 'starting', progress: 0, message: '准备下载…' })
    try {
      let targetProxy = downloadForm.proxyMode === 'system' ? '__system__' : downloadForm.proxyMode === 'direct' ? '__direct__' : downloadForm.proxyId
      if (downloadForm.proxyMode === 'custom') {
        const proxy = proxies.find((item) => item.proxyId === downloadForm.proxyId)
        if (proxy?.proxyConfig) targetProxy = proxy.proxyConfig
      }
      if (downloadForm.mode === 'redownload') await redownloadBrowserCore(downloadForm.coreId || '', downloadForm.url.trim(), targetProxy)
      else await BrowserCoreDownload(downloadForm.name.trim(), downloadForm.url.trim(), targetProxy)
    } catch (error) { toast.error(error instanceof Error ? error.message : '启动下载失败'); setDownloadProgress(null) }
  }

  return (
    <div className="bp-content" onClick={() => setRowMenuId(null)}>
      <section className="bp-hero">
        <div>
          <h1>
            内核管理
            <em>{displayList.length}</em>
          </h1>
          <p>管理 Clearcote / Fingerprint-Chromium 双内核路径、版本检测与全局启动基线。</p>
        </div>
        <div className="bp-kpi-strip">
          <div className="bp-kpi-pill"><span>已配置内核</span><strong>{displayList.length}</strong></div>
          <div className="bp-kpi-pill sage"><span>路径有效</span><strong>{validCount}</strong></div>
          <div className="bp-kpi-pill"><span>默认内核</span><strong>{defaultCore?.coreName || '—'}</strong></div>
          <div className="bp-kpi-pill"><span>关联实例</span><strong>{instanceCount}</strong></div>
          <button className="bp-btn primary" type="button" onClick={openDownload}>
            <DownloadSimple size={15} weight="bold" />
            下载内核
          </button>
        </div>
      </section>

      <section className="bp-surface" style={{ marginBottom: 16 }}>
        <div className="bp-surface-head">
          <div className="bp-surface-head-title">
            <strong>全局浏览器基线</strong>
            <span>实例未单独覆盖时默认沿用以下目录、启动策略与参数。</span>
          </div>
          <button className="bp-btn sm" type="button" onClick={openSettings}>
            <GearSix size={15} weight="duotone" />
            编辑基线
          </button>
        </div>
        <div className="bp-surface-body">
          <div className="bp-kv-grid">
            <div className="bp-kv-tile"><span>用户数据根目录</span><strong>{settings.userDataRoot || '—'}</strong></div>
            <div className="bp-kv-tile"><span>轻启动</span><strong>{settings.lightStartEnabled ? '开启' : '关闭'}</strong></div>
            <div className="bp-kv-tile"><span>恢复历史标签</span><strong>{settings.restoreLastSession ? '开启' : '关闭'}</strong></div>
            <div className="bp-kv-tile"><span>就绪超时</span><strong>{settings.startReadyTimeoutMs} ms</strong></div>
            <div className="bp-kv-tile"><span>稳定窗口</span><strong>{settings.startStableWindowMs} ms</strong></div>
          </div>
          <div className="bp-grid-3">
            <div className="bp-kv-tile"><span>默认启动页面</span><strong>{compactList(settings.defaultStartUrls)}</strong></div>
            <div className="bp-kv-tile"><span>默认指纹参数</span><strong>{compactList(settings.defaultFingerprintArgs)}</strong></div>
            <div className="bp-kv-tile"><span>默认启动参数</span><strong>{compactList(settings.defaultLaunchArgs)}</strong></div>
          </div>
        </div>
      </section>

      {importProgress ? (
        <div className="bp-banner sage" style={{ marginBottom: 14 }}>
          <span>{importProgress.message}</span>
          <strong className="mono">{Math.max(0, Math.min(100, importProgress.progress))}%</strong>
        </div>
      ) : null}

      <div className="bp-filter-bar">
        <label className="bp-search">
          <MagnifyingGlass size={15} weight="regular" />
          <input value={keyword} onChange={(event) => setKeyword(event.target.value)} placeholder="搜索内核名称、版本号或可执行文件路径…" />
        </label>
        <button className="bp-btn" type="button" disabled={scanning} onClick={() => void handleScan()}>
          <Scan size={15} weight="duotone" />{scanning ? '扫描中…' : '扫描内核'}
        </button>
        <button className="bp-btn" type="button" disabled={importing} onClick={() => void handleImport()}>
          <UploadSimple size={15} weight="duotone" />{importing ? '导入中…' : '导入本地'}
        </button>
        <button className="bp-icon-btn" type="button" title="刷新" onClick={() => void loadData()}>
          <ArrowsClockwise size={15} weight="regular" />
        </button>
        <span className="fish-spacer" />
        <button className="bp-btn" type="button" onClick={openAdd}>
          <Plus size={14} weight="bold" />新增内核
        </button>
      </div>

      {loading ? (
        <div className="bp-empty">
          <strong>正在读取内核列表</strong>
          <span>正在校验本地内核路径、Chrome 版本及关联实例数…</span>
        </div>
      ) : filteredRows.length === 0 ? (
        <div className="bp-empty">
          <strong>{keyword ? '没有匹配的内核' : '尚未配置浏览器内核'}</strong>
          <span>{keyword ? '换一个关键词，或清空搜索框。' : '点击右上角「下载内核」，或扫描 / 导入本地 Chrome 内核。'}</span>
        </div>
      ) : (
        <div className="bp-deck">
          {filteredRows.map((row, idx) => {
            const tone = `t${(idx % 3) + 1}`
            return (
              <article key={row.coreId} className="bp-id-card" style={{ cursor: 'default' }}>
                <div className="bp-id-top">
                  <div className={`bp-emblem ${tone}`}>
                    <Cpu size={18} weight="duotone" />
                    <span className={`bp-emblem-dot ${row.pathValid ? 'running' : 'error'}`} />
                  </div>
                  <div className="bp-id-title-wrap">
                    <div className="bp-id-title-row">
                      <strong title={row.coreName}>{row.coreName}</strong>
                      {row.isDefault ? <span className="bp-pill accent">默认</span> : null}
                      <span className={`bp-pill ${row.pathValid ? 'sage' : 'danger'}`}>{row.pathValid ? '有效' : '无效'}</span>
                    </div>
                    <div className="bp-id-sub">
                      <span className="mono">{row.fingerprintBackend || 'fingerprint-chromium'}</span>
                      <span>·</span>
                      <span className="mono">{row.chromeVersion ? `Chrome ${row.chromeVersion}` : '版本未识别'}</span>
                    </div>
                  </div>
                </div>

                <div className="bp-spec">
                  <div className="bp-spec-r">
                    <span>内核路径</span>
                    <strong className="mono" title={row.corePath}>{row.corePath || '—'}</strong>
                  </div>
                  <div className="bp-spec-r">
                    <span>校验状态</span>
                    <strong title={row.pathMessage}>{row.pathMessage || (row.pathValid ? '可执行文件就绪' : '路径异常')}</strong>
                  </div>
                  <div className="bp-spec-r">
                    <span>占用实例</span>
                    <strong className="mono">{row.instanceCount} 个实例</strong>
                  </div>
                </div>

                <div className="bp-card-foot" onClick={(e) => e.stopPropagation()}>
                  {!row.isDefault ? (
                    <button className="bp-btn sm soft" type="button" onClick={() => void setDefaultCore(row.coreId)}>
                      <Star size={14} weight="duotone" />设为默认
                    </button>
                  ) : null}
                  <span className="fish-spacer" />
                  <button className="bp-btn sm" type="button" onClick={() => void openPath(row.corePath)}>
                    <FolderOpen size={14} weight="duotone" />目录
                  </button>
                  <button className="bp-btn sm" type="button" onClick={() => openEdit(row)}>
                    <PencilSimple size={14} weight="duotone" />编辑
                  </button>
                  <div className="bp-popover-wrap">
                    <button className="bp-icon-btn sm" type="button" onClick={() => setRowMenuId(rowMenuId === row.coreId ? null : row.coreId)}>
                      <DotsThree size={17} weight="bold" />
                    </button>
                    {rowMenuId === row.coreId ? (
                      <div className="bp-popover" style={{ minWidth: 168 }}>
                        <button
                          className="bp-popover-btn"
                          type="button"
                          disabled={detectingCoreId === row.coreId}
                          onClick={() => { void handleDetectCoreBackend(row); setRowMenuId(null) }}
                        >
                          <Scan size={14} weight="duotone" />{detectingCoreId === row.coreId ? '检测中…' : '自动检测所属'}
                        </button>
                        <button className="bp-popover-btn" type="button" onClick={() => { openRedownload(row); setRowMenuId(null) }}>
                          <DownloadSimple size={14} weight="duotone" />重新下载
                        </button>
                        {!row.isDefault ? (
                          <button className="bp-popover-btn" type="button" onClick={() => { void setDefaultCore(row.coreId); setRowMenuId(null) }}>
                            <Star size={14} weight="duotone" />设为默认
                          </button>
                        ) : null}
                        <button
                          className="bp-popover-btn danger"
                          type="button"
                          disabled={row.isDefault}
                          onClick={() => {
                            if (row.isDefault) toast.warning('默认内核不能删除')
                            else setDeleteCore(row)
                            setRowMenuId(null)
                          }}
                        >
                          <Trash size={14} weight="duotone" />删除内核
                        </button>
                      </div>
                    ) : null}
                  </div>
                </div>
              </article>
            )
          })}
        </div>
      )}

      <FishCoreSettingsModal open={settingsOpen} form={settingsForm} saving={savingSettings} setForm={setSettingsForm} onClose={() => setSettingsOpen(false)} onSave={() => void saveSettings()} />
      <FishCoreEditModal open={editOpen} editing={Boolean(editingCore)} form={editForm} saving={savingCore} validating={pathValidating} validation={pathValidation} detectingBackend={detectingEditBackend} setForm={setEditForm} onDetectBackend={() => void handleDetectEditBackend()} onClose={() => setEditOpen(false)} onSave={() => void saveCore()} />
      <FishCoreDownloadModal open={downloadOpen} form={downloadForm} progress={downloadProgress} recommendation={recommendation} recommendationLoading={recommendationLoading} recommendationError={recommendationError} proxies={proxies} setForm={setDownloadForm} setProgress={setDownloadProgress} onRefreshRecommendation={(provider) => void loadRecommendation(provider)} onOpenPath={(path) => void openPath(path)} onClose={() => setDownloadOpen(false)} onStart={() => void startDownload()} />
      <FishConfirm open={Boolean(deleteCore)} title="删除 Chrome 内核" content={`确定删除“${deleteCore?.coreName || ''}”吗？此操作不可恢复。`} confirmText="删除" danger busy={deleteBusy} onClose={() => setDeleteCore(null)} onConfirm={() => void confirmDelete()} />
    </div>
  )
}
