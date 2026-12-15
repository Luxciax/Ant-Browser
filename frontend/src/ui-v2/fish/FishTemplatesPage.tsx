import { useCallback, useEffect, useMemo, useState } from 'react'
import {
  ArrowsClockwise,
  Cpu,
  Fingerprint,
  FolderOpen,
  HardDrives,
  MagnifyingGlass,
  Monitor,
  Sparkle,
  Trash,
  X,
} from './AppIcons'
import { toast } from '../../shared/components'
import {
  clearFingerprintTemplates,
  deleteFingerprintTemplate,
  fetchFingerprintTemplates,
  fetchFingerprintTemplateStats,
  importFingerprintTemplateDir,
  pickAndImportFingerprintTemplateDir,
  type FingerprintTemplateImportSummary,
  type FingerprintTemplateListResult,
  type FingerprintTemplateRecord,
  type FingerprintTemplateStats,
} from '../../modules/browser/api/fingerprintTemplates'
import { FishConfirm } from './FishFormPrimitives'

const POOL_TABS = [
  { id: '', label: '全部池' },
  { id: 'p0_windows_chromium', label: 'P0 · Windows 核心' },
  { id: 'p1_cross_os_chromium', label: 'P1 · 跨系统实验' },
  { id: 'excluded', label: '已排除' },
]

function formatShortTime(value?: string) {
  if (!value) return '—'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value
  return date.toLocaleString('zh-CN', { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' })
}

export function FishTemplatesPage() {
  const [loading, setLoading] = useState(true)
  const [busy, setBusy] = useState(false)
  const [stats, setStats] = useState<FingerprintTemplateStats | null>(null)
  const [listResult, setListResult] = useState<FingerprintTemplateListResult | null>(null)
  const [runtimeUnavailable, setRuntimeUnavailable] = useState(false)

  const [pool, setPool] = useState('')
  const [sourceProduct, setSourceProduct] = useState('')
  const [gpuVendorFamily, setGpuVendorFamily] = useState('')
  const [search, setSearch] = useState('')
  const [deduplicate, setDeduplicate] = useState(true)
  const [onlyUnused, setOnlyUnused] = useState(false)

  const [manualDirOpen, setManualDirOpen] = useState(false)
  const [manualDirPath, setManualDirPath] = useState('')
  const [lastImportSummary, setLastImportSummary] = useState<FingerprintTemplateImportSummary | null>(null)
  const [selectedTemplate, setSelectedTemplate] = useState<FingerprintTemplateRecord | null>(null)
  const [deleteTarget, setDeleteTarget] = useState<FingerprintTemplateRecord | null>(null)
  const [clearAllOpen, setClearAllOpen] = useState(false)

  const loadData = useCallback(async () => {
    setLoading(true)
    setRuntimeUnavailable(false)
    try {
      const [nextStats, nextList] = await Promise.all([
        fetchFingerprintTemplateStats(),
        fetchFingerprintTemplates({
          pool: pool || undefined,
          sourceProduct: sourceProduct || undefined,
          gpuVendorFamily: gpuVendorFamily || undefined,
          search: search.trim() || undefined,
          deduplicate,
          onlyUnused,
          limit: 120,
          offset: 0,
        }),
      ])
      setStats(nextStats)
      setListResult(nextList)
    } catch (error) {
      const msg = error instanceof Error ? error.message : String(error)
      if (msg.includes('Wails') || msg.includes('不可用')) {
        setRuntimeUnavailable(true)
      } else {
        toast.error(msg || '加载设备档案库失败')
      }
      setStats(null)
      setListResult(null)
    } finally {
      setLoading(false)
    }
  }, [pool, sourceProduct, gpuVendorFamily, search, deduplicate, onlyUnused])

  useEffect(() => {
    void loadData()
  }, [loadData])

  const handlePickImport = async () => {
    setBusy(true)
    try {
      const summary = await pickAndImportFingerprintTemplateDir()
      if (!summary) return
      setLastImportSummary(summary)
      toast.success(`已扫描 ${summary.totalScanned} 份，入库 P0 ${summary.p0Imported} / P1 ${summary.p1Imported}`)
      await loadData()
    } catch (error) {
      toast.error(error instanceof Error ? error.message : '导入目录失败')
    } finally {
      setBusy(false)
    }
  }

  const handleManualImport = async () => {
    if (!manualDirPath.trim()) {
      toast.warning('请输入本地模板目录路径')
      return
    }
    setBusy(true)
    try {
      const summary = await importFingerprintTemplateDir(manualDirPath.trim())
      setLastImportSummary(summary)
      setManualDirOpen(false)
      setManualDirPath('')
      toast.success(`已扫描 ${summary.totalScanned} 份，入库 P0 ${summary.p0Imported} / P1 ${summary.p1Imported}`)
      await loadData()
    } catch (error) {
      toast.error(error instanceof Error ? error.message : '导入目录失败')
    } finally {
      setBusy(false)
    }
  }

  const confirmDeleteSingle = async () => {
    if (!deleteTarget) return
    setBusy(true)
    try {
      await deleteFingerprintTemplate(deleteTarget.templateId)
      toast.success(`已删除档案 ${deleteTarget.templateId}`)
      if (selectedTemplate?.templateId === deleteTarget.templateId) setSelectedTemplate(null)
      setDeleteTarget(null)
      await loadData()
    } catch (error) {
      toast.error(error instanceof Error ? error.message : '删除档案失败')
    } finally {
      setBusy(false)
    }
  }

  const confirmClearAll = async () => {
    setBusy(true)
    try {
      await clearFingerprintTemplates()
      toast.success('设备档案库已清空')
      setSelectedTemplate(null)
      setClearAllOpen(false)
      await loadData()
    } catch (error) {
      toast.error(error instanceof Error ? error.message : '清空档案库失败')
    } finally {
      setBusy(false)
    }
  }

  const items = listResult?.items || []
  const sourceKeys = useMemo(() => Object.keys(stats?.bySource || {}), [stats])
  const gpuKeys = useMemo(() => Object.keys(stats?.byGpuVendor || {}), [stats])

  return (
    <div className="bp-content">
      <section className="bp-hero">
        <div>
          <h1>
            设备档案库
            <em>{stats ? `${stats.total} 份` : ''}</em>
          </h1>
          <p>管理 v2.1 清洗预编译的真实设备 Persona 档案（支持 Kameleo K1 / MoreLogin M1 / M2），供 Clearcote 与双内核环境绑定复用。</p>
        </div>
        <div className="bp-kpi-strip">
          <div className="bp-kpi-pill">
            <span>总档案</span>
            <strong>{stats?.total ?? 0}</strong>
          </div>
          <div className="bp-kpi-pill sage">
            <span>P0 Windows</span>
            <strong>{stats?.p0Count ?? 0}</strong>
          </div>
          <div className="bp-kpi-pill">
            <span>P0 去重</span>
            <strong>{stats?.uniqueP0Count ?? 0}</strong>
          </div>
          <div className="bp-kpi-pill">
            <span>P1 跨系统</span>
            <strong>{stats?.p1Count ?? 0}</strong>
          </div>
          {listResult?.hostGpuVendor ? (
            <div className="bp-kpi-pill">
              <span>宿主 GPU</span>
              <strong>{listResult.hostGpuVendor.toUpperCase()}</strong>
            </div>
          ) : null}
        </div>
      </section>

      {lastImportSummary ? (
        <div
          className="bp-drawer-card"
          style={{ marginBottom: 16, display: 'flex', flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', gap: 14, flexWrap: 'wrap' }}
        >
          <div style={{ display: 'flex', alignItems: 'center', gap: 10, flexWrap: 'wrap' }}>
            <span className="bp-pill sage"><Sparkle size={13} weight="duotone" /> 最近导入完成</span>
            <span style={{ fontSize: 12.5, color: 'var(--text)' }}>
              扫描 <strong className="mono">{lastImportSummary.totalScanned}</strong> ·
              P0 <strong className="mono">{lastImportSummary.p0Imported}</strong> ·
              P1 <strong className="mono">{lastImportSummary.p1Imported}</strong> ·
              排除 <strong className="mono">{lastImportSummary.excludedCount}</strong> ·
              版本对齐 <strong className="mono">{lastImportSummary.versionsAligned}</strong>
            </span>
          </div>
          <button type="button" className="bp-icon-btn sm" onClick={() => setLastImportSummary(null)}>
            <X size={14} />
          </button>
        </div>
      ) : null}

      <div className="bp-filter-bar">
        <label className="bp-search">
          <MagnifyingGlass size={15} weight="regular" />
          <input
            value={search}
            onChange={(event) => setSearch(event.target.value)}
            placeholder="搜索档案 ID、GPU 渲染器、系统或来源…"
          />
        </label>

        {POOL_TABS.map((item) => (
          <button
            key={item.id || 'all'}
            type="button"
            className={`bp-chip${pool === item.id ? ' active' : ''}`}
            onClick={() => setPool(item.id)}
          >
            {item.label}
          </button>
        ))}

        <button
          type="button"
          className={`bp-chip${deduplicate ? ' active' : ''}`}
          onClick={() => setDeduplicate((value) => !value)}
        >
          核心签名去重
        </button>
        <button
          type="button"
          className={`bp-chip${onlyUnused ? ' active' : ''}`}
          onClick={() => setOnlyUnused((value) => !value)}
        >
          仅未使用
        </button>

        <span className="fish-spacer" />

        <select
          className="fish-select"
          style={{ width: 132, height: 34, padding: '0 10px', borderRadius: 10, fontSize: 12.5 }}
          value={sourceProduct}
          onChange={(event) => setSourceProduct(event.target.value)}
        >
          <option value="">全部来源</option>
          {['kameleo', 'morelogin', ...sourceKeys]
            .filter((v, i, arr) => v && arr.indexOf(v) === i)
            .map((src) => (
              <option key={src} value={src}>{src}</option>
            ))}
        </select>

        <select
          className="fish-select"
          style={{ width: 126, height: 34, padding: '0 10px', borderRadius: 10, fontSize: 12.5 }}
          value={gpuVendorFamily}
          onChange={(event) => setGpuVendorFamily(event.target.value)}
        >
          <option value="">全部 GPU</option>
          {['nvidia', 'amd', 'intel', ...gpuKeys]
            .filter((v, i, arr) => v && arr.indexOf(v) === i)
            .map((gpu) => (
              <option key={gpu} value={gpu}>{gpu.toUpperCase()}</option>
            ))}
        </select>

        <button type="button" className="bp-btn primary" disabled={busy || runtimeUnavailable} onClick={() => void handlePickImport()}>
          <FolderOpen size={15} weight="duotone" />
          导入模板目录
        </button>
        <button type="button" className="bp-btn" disabled={busy || runtimeUnavailable} onClick={() => setManualDirOpen(true)}>
          <HardDrives size={15} weight="duotone" />
          按路径导入
        </button>
        <button type="button" className="bp-icon-btn" title="刷新档案库" onClick={() => void loadData()}>
          <ArrowsClockwise size={15} weight="regular" />
        </button>
        {(stats?.total ?? 0) > 0 ? (
          <button type="button" className="bp-btn danger" disabled={busy} onClick={() => setClearAllOpen(true)}>
            <Trash size={14} weight="duotone" />
            清空
          </button>
        ) : null}
      </div>

      {runtimeUnavailable ? (
        <div className="fish-empty">
          <strong>当前为纯浏览器预览模式</strong>
          <span>设备档案库（SQLite + Clearcote 预编译引擎）依赖桌面端 Wails 运行时。在 Ant Browser 桌面客户端中打开后，即可直接选择本地模板目录并管理全部档案。</span>
        </div>
      ) : loading ? (
        <div className="fish-empty">
          <strong>正在读取设备档案库</strong>
          <span>正在加载本地预编译 Persona 档案和宿主 GPU 匹配信息…</span>
        </div>
      ) : items.length === 0 ? (
        <div className="fish-empty">
          <strong>暂无匹配的设备档案</strong>
          <span>点击右上角「导入模板目录」扫描本地 Kameleo K1 / MoreLogin M1 / M2 设备模板，或调整筛选条件。</span>
        </div>
      ) : (
        <div className="bp-deck">
          {items.map((item, idx) => {
            const tone = `t${(idx % 3) + 1}`
            const poolPillClass =
              item.pool === 'p0_windows_chromium'
                ? 'sage'
                : item.pool === 'p1_cross_os_chromium'
                  ? 'accent'
                  : 'danger'
            return (
              <article
                key={item.templateId}
                className="bp-id-card"
                onClick={() => setSelectedTemplate(item)}
              >
                <div className="bp-id-top">
                  <div className={`bp-emblem ${tone}`}>
                    <Fingerprint size={19} weight="duotone" />
                  </div>
                  <div className="bp-id-title-wrap">
                    <div className="bp-id-title-row">
                      <strong title={item.templateId}>{item.templateId}</strong>
                      <span className={`bp-pill ${poolPillClass}`}>
                        {item.pool === 'p0_windows_chromium' ? 'P0' : item.pool === 'p1_cross_os_chromium' ? 'P1' : '排除'}
                      </span>
                    </div>
                    <div className="bp-id-sub">
                      <span>{item.sourceProduct || 'unknown'} · {item.format || 'json'}</span>
                      <span>·</span>
                      <span>已绑定 <strong className="mono">{item.assignedCount}</strong> 次</span>
                    </div>
                  </div>
                  <button
                    type="button"
                    className="bp-icon-btn sm"
                    title="删除该档案"
                    onClick={(event) => {
                      event.stopPropagation()
                      setDeleteTarget(item)
                    }}
                  >
                    <Trash size={14} weight="regular" />
                  </button>
                </div>

                <div className="bp-spec">
                  <div className="bp-spec-r">
                    <span><Cpu size={13} weight="duotone" style={{ display: 'inline', marginRight: 4, verticalAlign: -2 }} />平台 / 硬件</span>
                    <strong className="mono">{item.osFamily} {item.osVersion} · {item.cpuCores}C / {item.deviceMemory}GB</strong>
                  </div>
                  <div className="bp-spec-r">
                    <span><Monitor size={13} weight="duotone" style={{ display: 'inline', marginRight: 4, verticalAlign: -2 }} />分辨率 / 内核</span>
                    <strong className="mono">{item.screenWidth}×{item.screenHeight} · {item.browserBrand} {item.browserMajor}</strong>
                  </div>
                  <div className="bp-spec-r">
                    <span>GPU 渲染器</span>
                    <strong title={item.gpuRenderer}>{item.gpuRenderer || item.gpuVendor || '—'}</strong>
                  </div>
                </div>

                <div className="bp-card-foot">
                  <span className="bp-code">{(item.gpuVendorFamily || 'gpu').toUpperCase()}</span>
                  <span className="bp-pill">字体 {item.fontsCount}</span>
                  <span className="fish-spacer" />
                  <span style={{ fontSize: 11, color: 'var(--muted)' }} className="mono">{formatShortTime(item.importedAt)}</span>
                </div>
              </article>
            )
          })}
        </div>
      )}

      {selectedTemplate ? (
        <div className="bp-drawer-mask" onClick={() => setSelectedTemplate(null)}>
          <aside className="bp-drawer" onClick={(event) => event.stopPropagation()}>
            <div className="bp-drawer-head">
              <Fingerprint size={19} weight="duotone" />
              <strong style={{ fontSize: 14, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                {selectedTemplate.templateId}
              </strong>
              <span className="fish-spacer" />
              <button type="button" className="bp-icon-btn sm" onClick={() => setSelectedTemplate(null)}>
                <X size={15} weight="bold" />
              </button>
            </div>
            <div className="bp-drawer-body">
              <div className="bp-drawer-card">
                <h4>档案来源与归属</h4>
                <div className="fish-kv"><span>档案池</span><span>{selectedTemplate.pool}</span></div>
                <div className="fish-kv"><span>来源格式</span><span>{selectedTemplate.sourceProduct} / {selectedTemplate.format}</span></div>
                <div className="fish-kv"><span>绑定实例数</span><span>{selectedTemplate.assignedCount}</span></div>
                <div className="fish-kv"><span>核心签名</span><span style={{ wordBreak: 'break-all' }}>{selectedTemplate.coreSignature || '—'}</span></div>
                {selectedTemplate.excludeReason ? (
                  <div className="fish-kv"><span>排除原因</span><span style={{ color: 'var(--red)' }}>{selectedTemplate.excludeReason}</span></div>
                ) : null}
              </div>

              <div className="bp-drawer-card">
                <h4>设备指纹画像</h4>
                <div className="fish-kv"><span>系统</span><span>{selectedTemplate.osFamily} {selectedTemplate.osVersion}</span></div>
                <div className="fish-kv"><span>浏览器</span><span>{selectedTemplate.browserBrand} {selectedTemplate.browserMajor}</span></div>
                <div className="fish-kv"><span>CPU / RAM</span><span>{selectedTemplate.cpuCores} Cores / {selectedTemplate.deviceMemory} GB</span></div>
                <div className="fish-kv"><span>屏幕</span><span>{selectedTemplate.screenWidth}×{selectedTemplate.screenHeight} @{selectedTemplate.scaleFactor}x</span></div>
                <div className="fish-kv"><span>字体数量</span><span>{selectedTemplate.fontsCount}</span></div>
              </div>

              <div className="bp-drawer-card">
                <h4>图形与预编译产物</h4>
                <div className="fish-kv"><span>GPU 厂商</span><span>{selectedTemplate.gpuVendor || selectedTemplate.gpuVendorFamily || '—'}</span></div>
                <div className="fish-kv"><span>GPU 渲染器</span><span style={{ wordBreak: 'break-word' }}>{selectedTemplate.gpuRenderer || '—'}</span></div>
                <div className="fish-kv"><span>预编译路径</span><span style={{ wordBreak: 'break-all' }}>{selectedTemplate.compiledProfilePath || '—'}</span></div>
              </div>
            </div>
            <div className="bp-drawer-foot">
              <button
                type="button"
                className="bp-btn danger"
                style={{ flex: 1, justifyContent: 'center' }}
                onClick={() => setDeleteTarget(selectedTemplate)}
              >
                <Trash size={14} weight="duotone" />
                删除该档案
              </button>
            </div>
          </aside>
        </div>
      ) : null}

      {manualDirOpen ? (
        <div className="ui-v2-backdrop" onClick={() => setManualDirOpen(false)}>
          <div className="ui-v2-modal" onClick={(event) => event.stopPropagation()}>
            <div className="ui-v2-modal-head">
              <strong>按路径导入模板目录</strong>
            </div>
            <div className="ui-v2-modal-body">
              <p className="ui-v2-modal-note">输入本地包含 Kameleo K1 / MoreLogin M1 / M2 设备模板的文件夹路径，后端将自动清洗并预编译入库，不会修改原始文件。</p>
              <div className="ui-v2-field">
                <label>目录路径</label>
                <input
                  className="ui-v2-input"
                  value={manualDirPath}
                  onChange={(event) => setManualDirPath(event.target.value)}
                  placeholder="例如：D:\Profiles\templates"
                />
              </div>
            </div>
            <div className="ui-v2-modal-foot">
              <button type="button" className="ui-v2-btn" onClick={() => setManualDirOpen(false)}>取消</button>
              <button type="button" className="ui-v2-btn primary" disabled={busy} onClick={() => void handleManualImport()}>
                {busy ? '导入中…' : '开始扫描导入'}
              </button>
            </div>
          </div>
        </div>
      ) : null}

      <FishConfirm
        open={Boolean(deleteTarget)}
        title="删除设备档案"
        content={deleteTarget ? `确定删除设备档案「${deleteTarget.templateId}」？已绑定该档案的实例将失去对应预编译模板。` : ''}
        confirmText="确认删除"
        danger
        busy={busy}
        onClose={() => setDeleteTarget(null)}
        onConfirm={() => void confirmDeleteSingle()}
      />

      <FishConfirm
        open={clearAllOpen}
        title="清空设备档案库"
        content="确定清空全部已导入的设备档案和预编译缓存？此操作不可撤销。"
        confirmText="确认清空"
        danger
        busy={busy}
        onClose={() => setClearAllOpen(false)}
        onConfirm={() => void confirmClearAll()}
      />
    </div>
  )
}
