import { useCallback, useEffect, useMemo, useState } from 'react'
import {
  ArrowsClockwise,
  CaretDown,
  CheckSquare,
  DotsThree,
  Gauge,
  GearSix,
  GlobeHemisphereWest,
  MagnifyingGlass,
  PencilSimple,
  Plus,
  ShareNetwork,
  ShieldCheck,
  SlidersHorizontal,
  Trash,
  X,
} from './AppIcons'
import type { SortOrder } from '../../shared/components/Table'
import { toast } from '../../shared/components'
import type { BrowserProxy, ProxyIPHealthResult } from '../../modules/browser/types'
import { fetchBrowserProxies, fetchBrowserProxyGroups, saveBrowserProxies } from '../../modules/browser/api'
import {
  BUILTIN_PROXY_IDS,
  buildChainImportCandidate,
  buildDirectImportCandidate,
  createInitialChainImportForm,
  detectProxyNodeProtocol,
  ensureBuiltinProxies,
  nextProxyID,
  sourceHostLabel,
  toChainImportForm,
  toDirectImportForm,
  toDisplayList,
  INITIAL_DIRECT_IMPORT_FORM,
  type ChainImportForm,
  type DirectImportForm,
  type ProxyDisplayInfo,
} from '../../modules/browser/pages/proxyPool/helpers'
import { useProxyChecks } from '../../modules/browser/pages/proxyPool/useProxyChecks'
import { useProxyImportFlow } from '../../modules/browser/pages/proxyPool/useProxyImportFlow'
import { useProxySelection } from '../../modules/browser/pages/proxyPool/useProxySelection'
import { useProxyCheckSettingsModal } from '../../modules/browser/pages/proxyPool/useProxyCheckSettingsModal'
import { useProxyGlobalRefreshConfig } from '../../modules/browser/pages/proxyPool/useProxyGlobalRefreshConfig'
import { useProxySourceRefresh } from '../../modules/browser/pages/proxyPool/useProxySourceRefresh'
import { useProxyDeleteFlow } from '../../modules/browser/pages/proxyPool/useProxyDeleteFlow'
import { useProxyCoreDownload } from '../../modules/browser/pages/proxyPool/useProxyCoreDownload'
import { useProxyPoolFilter } from '../../modules/browser/pages/proxyPool/useProxyPoolFilter'
import { FishConfirm, FishSwitch } from './FishFormPrimitives'
import { FishProxyChainCreateModal, FishProxyCheckSettingsModal, FishProxyCoreModal, FishProxyEditModal, FishProxyGuideModal, FishProxyHealthModal, FishProxyImportModal, FishProxyPreviewModal, type FishProxyEditFormValue } from './FishProxyPoolModals'
import './fish-proxy.css'

function latencyLabel(value: number | undefined) {
  if (value === undefined) return '未测试'
  if (value === -1) return '测试中'
  if (value === -2) return '超时'
  if (value === -3) return '不支持'
  if (value === -4) return '失败'
  return `${value} ms`
}

function chainAllowedKernels(form: ChainImportForm): string[] {
  if (form.firstMode !== 'node') return ['xray']
  switch (form.firstNodeProtocol) {
    case 'hysteria':
    case 'hysteria2':
    case 'tuic':
    case 'anytls':
      return form.firstNodeSource === 'pool' ? ['sing-box', 'mihomo'] : ['sing-box']
    case 'mieru':
    case 'wireguard':
      return ['mihomo']
    case 'ss':
      return form.firstNodeSource === 'pool' ? ['xray', 'mihomo'] : ['xray']
    default:
      return ['xray']
  }
}

export function FishProxyPoolPage() {
  const [proxies, setProxies] = useState<BrowserProxy[]>([])
  const [displayList, setDisplayList] = useState<ProxyDisplayInfo[]>([])
  const [groups, setGroups] = useState<string[]>([])
  const [loading, setLoading] = useState(true)
  const [filterKeyword, setFilterKeyword] = useState('')
  const [filterProtocol, setFilterProtocol] = useState('all')
  const [filterGroup, setFilterGroup] = useState('all')
  const [filterAvailableOnly, setFilterAvailableOnly] = useState(false)
  const [sortColumn, setSortColumn] = useState('')
  const [sortOrder, setSortOrder] = useState<SortOrder>(undefined)
  const [filterOpen, setFilterOpen] = useState(false)
  const [toolsOpen, setToolsOpen] = useState(false)
  const [selectionMode, setSelectionMode] = useState(false)
  const [rowMenuId, setRowMenuId] = useState<string | null>(null)
  const [usageGuideOpen, setUsageGuideOpen] = useState(false)
  const [editModalOpen, setEditModalOpen] = useState(false)
  const [editingProxy, setEditingProxy] = useState<BrowserProxy | null>(null)
  const [chainEditMode, setChainEditMode] = useState(false)
  const [chainEditForm, setChainEditForm] = useState<ChainImportForm>(() => createInitialChainImportForm())
  const [directEditMode, setDirectEditMode] = useState(false)
  const [directEditForm, setDirectEditForm] = useState<DirectImportForm>({ ...INITIAL_DIRECT_IMPORT_FORM })
  const [editForm, setEditForm] = useState<FishProxyEditFormValue>({ proxyName: '', proxyConfig: '', preferredKernel: 'auto', dnsServers: '', groupName: '' })
  const [saving, setSaving] = useState(false)
  const [chainCreateOpen, setChainCreateOpen] = useState(false)
  const [chainCreateForm, setChainCreateForm] = useState<ChainImportForm>(() => createInitialChainImportForm())
  const [chainCreateGroup, setChainCreateGroup] = useState('链式代理')
  const [chainCreateKernel, setChainCreateKernel] = useState('auto')
  const [savingChainCreate, setSavingChainCreate] = useState(false)

  const saveProxies = useCallback(async (list: BrowserProxy[]) => {
    await saveBrowserProxies(list)
    setProxies(list)
    setDisplayList(toDisplayList(list))
    setGroups(await fetchBrowserProxyGroups())
  }, [])

  const { globalAutoRefreshEnabled, setGlobalAutoRefreshEnabled, globalRefreshInterval, globalRefreshIntervalM, setGlobalRefreshIntervalM } = useProxyGlobalRefreshConfig()
  const checks = useProxyChecks({ proxies })
  const importFlow = useProxyImportFlow({ proxies, globalAutoRefreshEnabled, globalRefreshInterval, saveProxies })
  const sourceRefresh = useProxySourceRefresh({ proxies, globalAutoRefreshEnabled, globalRefreshInterval, saveProxies })
  const checkSettingsFlow = useProxyCheckSettingsModal()
  const coreFlow = useProxyCoreDownload()

  const loadProxies = useCallback(async () => {
    setLoading(true)
    try {
      const [list, groupList] = await Promise.all([fetchBrowserProxies(), fetchBrowserProxyGroups()])
      const finalList = await ensureBuiltinProxies(list)
      setProxies(finalList)
      setDisplayList(toDisplayList(finalList))
      setGroups(groupList)
    } catch (error) { toast.error(error instanceof Error ? error.message : '加载代理失败') } finally { setLoading(false) }
  }, [])

  useEffect(() => { void loadProxies(); void coreFlow.loadBrowserSettings() }, [loadProxies, coreFlow.loadBrowserSettings])

  const { protocolOptions, filteredList } = useProxyPoolFilter({ displayList, filterProtocol, filterKeyword, filterGroup, filterAvailableOnly, sortColumn, sortOrder, latencyMap: checks.latencyMap, ipHealthMap: checks.ipHealthMap })
  const selection = useProxySelection({ proxies, filteredList, saveProxies })
  const deleteFlow = useProxyDeleteFlow({ proxies, saveProxies, removeSelectedId: selection.removeSelectedId })

  const nonDirect = displayList.filter((item) => item.proxyConfig !== 'direct://')
  const healthyCount = nonDirect.filter((item) => (checks.latencyMap[item.proxyId] ?? -1) >= 0 || checks.ipHealthMap[item.proxyId]?.ok).length
  const latencyValues = nonDirect.map((item) => checks.latencyMap[item.proxyId]).filter((value): value is number => typeof value === 'number' && value >= 0)
  const averageLatency = latencyValues.length ? Math.round(latencyValues.reduce((sum, value) => sum + value, 0) / latencyValues.length) : 0
  const sourceCount = useMemo(() => new Set(displayList.map((item) => item.sourceId).filter(Boolean)).size, [displayList])
  const hasActiveFilters = !!filterKeyword || filterProtocol !== 'all' || filterGroup !== 'all' || filterAvailableOnly || !!sortColumn

  const handleEdit = (record: ProxyDisplayInfo) => {
    const proxy = proxies.find((item) => item.proxyId === record.proxyId)
    if (!proxy || BUILTIN_PROXY_IDS.has(proxy.proxyId)) return
    setEditingProxy(proxy)
    setEditForm({ proxyName: proxy.proxyName, proxyConfig: proxy.proxyConfig, preferredKernel: proxy.preferredKernel || 'auto', dnsServers: proxy.dnsServers || '', groupName: proxy.groupName || '' })
    const chain = toChainImportForm(proxy.proxyName, proxy.proxyConfig, proxies)
    const direct = chain ? null : toDirectImportForm(proxy.proxyName, proxy.proxyConfig)
    setChainEditMode(Boolean(chain)); setChainEditForm(chain || createInitialChainImportForm())
    setDirectEditMode(Boolean(direct)); setDirectEditForm(direct || { ...INITIAL_DIRECT_IMPORT_FORM })
    setEditModalOpen(true)
  }

  const updateChainEditHop = (hop: 'first' | 'second', field: keyof ChainImportForm['first'], value: string) => setChainEditForm((current) => ({ ...current, [hop]: { ...current[hop], [field]: value } }))

  const updateChainCreateHop = (hop: 'first' | 'second', field: keyof ChainImportForm['first'], value: string) => setChainCreateForm((current) => ({ ...current, [hop]: { ...current[hop], [field]: value } }))

  const handleOpenChainCreateFromNode = (record: ProxyDisplayInfo) => {
    const proxy = proxies.find((item) => item.proxyId === record.proxyId)
    if (!proxy || BUILTIN_PROXY_IDS.has(proxy.proxyId)) return
    const base = createInitialChainImportForm()
    const direct = toDirectImportForm(proxy.proxyName, proxy.proxyConfig)
    const nodeProtocol = detectProxyNodeProtocol(proxy.proxyConfig)

    if (direct) {
      const firstPoolNode = proxies.find((item) => item.proxyId !== proxy.proxyId && !BUILTIN_PROXY_IDS.has(item.proxyId) && !item.proxyConfig.trim().toLowerCase().startsWith('chain+') && Boolean(detectProxyNodeProtocol(item.proxyConfig)))
      const firstNodeProtocol = firstPoolNode ? detectProxyNodeProtocol(firstPoolNode.proxyConfig) : null
      setChainCreateForm({
        ...base,
        proxyName: firstPoolNode ? `${firstPoolNode.proxyName} → ${proxy.proxyName}` : `链式代理 → ${proxy.proxyName}`,
        firstMode: firstNodeProtocol ? 'node' : 'standard',
        firstNodeProtocol: firstNodeProtocol || 'vless',
        firstNodeSource: 'pool',
        firstProxyId: firstPoolNode?.proxyId || '',
        firstProxyConfig: firstPoolNode?.proxyConfig || '',
        second: {
          protocol: direct.protocol === 'socks5' ? 'socks5' : 'http',
          server: direct.server,
          port: direct.port,
          username: direct.username,
          password: direct.password,
        },
      })
    } else if (nodeProtocol) {
      const firstDirectNode = proxies.find((item) => item.proxyId !== proxy.proxyId && Boolean(toDirectImportForm(item.proxyName, item.proxyConfig)))
      const firstDirectParsed = firstDirectNode ? toDirectImportForm(firstDirectNode.proxyName, firstDirectNode.proxyConfig) : null
      setChainCreateForm({
        ...base,
        proxyName: firstDirectNode ? `${proxy.proxyName} → ${firstDirectNode.proxyName}` : `${proxy.proxyName} → 落地代理`,
        firstMode: 'node',
        firstNodeProtocol: nodeProtocol,
        firstNodeSource: 'pool',
        firstProxyId: proxy.proxyId,
        firstProxyConfig: proxy.proxyConfig,
        second: firstDirectParsed ? {
          protocol: firstDirectParsed.protocol === 'socks5' ? 'socks5' : 'http',
          server: firstDirectParsed.server,
          port: firstDirectParsed.port,
          username: firstDirectParsed.username,
          password: firstDirectParsed.password,
        } : { ...base.second, protocol: 'socks5' },
      })
    } else {
      toast.warning('该节点类型暂不支持直接作为链式代理跳点')
      return
    }

    setChainCreateGroup('链式代理')
    setChainCreateKernel('auto')
    setChainCreateOpen(true)
  }

  const handleSaveChainCreate = async () => {
    setSavingChainCreate(true)
    try {
      const candidate = buildChainImportCandidate(chainCreateForm)
      const allowed = chainAllowedKernels(chainCreateForm)
      const nextKernel = chainCreateKernel !== 'auto' && allowed.includes(chainCreateKernel) ? chainCreateKernel : undefined
      const frontProxy = chainCreateForm.firstMode === 'node'
        ? proxies.find((item) => item.proxyId === chainCreateForm.firstProxyId)
        : undefined
      const landingProxy = proxies.find((item) => {
        const d = toDirectImportForm(item.proxyName, item.proxyConfig)
        return d && d.server.trim().toLowerCase() === chainCreateForm.second.server.trim().toLowerCase()
          && d.port.trim() === chainCreateForm.second.port.trim()
          && (d.username || '').trim() === (chainCreateForm.second.username || '').trim()
      })
      const autoName = frontProxy && landingProxy
        ? `${frontProxy.proxyName} → ${landingProxy.proxyName}`
        : candidate.proxyName
      const finalName = chainCreateForm.proxyName.trim() || autoName
      const finalGroup = chainCreateGroup.trim() || '链式代理'
      const newProxy: BrowserProxy = {
        proxyId: nextProxyID(),
        proxyName: finalName,
        proxyConfig: candidate.proxyConfig,
        preferredKernel: nextKernel,
        groupName: finalGroup,
      }
      await saveProxies([...proxies, newProxy])
      setChainCreateOpen(false)
      toast.success(`已新建链式代理「${finalName}」（分组：${finalGroup}）`)
    } catch (error) {
      toast.error(error instanceof Error ? error.message : '创建链式代理失败')
    } finally {
      setSavingChainCreate(false)
    }
  }

  const handleSaveProxy = async () => {
    if (!editingProxy) return
    let proxyName = editForm.proxyName.trim()
    let proxyConfig = editForm.proxyConfig
    try {
      if (chainEditMode) { const candidate = buildChainImportCandidate(chainEditForm); proxyName = candidate.proxyName; proxyConfig = candidate.proxyConfig }
      else if (directEditMode) { const candidate = buildDirectImportCandidate(directEditForm); proxyName = candidate.proxyName; proxyConfig = candidate.proxyConfig }
      else if (!proxyName) throw new Error('请输入代理名称')
    } catch (error) { toast.error(error instanceof Error ? error.message : '代理配置无效'); return }
    let preferredKernel = editForm.preferredKernel
    if (chainEditMode) {
      const allowedKernels = chainAllowedKernels(chainEditForm)
      if (preferredKernel !== 'auto' && !allowedKernels.includes(preferredKernel)) preferredKernel = 'auto'
    }
    setSaving(true)
    try {
      await saveProxies(proxies.map((proxy) => proxy.proxyId === editingProxy.proxyId ? { ...proxy, proxyName, proxyConfig, preferredKernel: preferredKernel === 'auto' ? undefined : preferredKernel, dnsServers: editForm.dnsServers.trim() || undefined, groupName: editForm.groupName.trim() || undefined } : proxy))
      setEditModalOpen(false); toast.success('代理已更新')
    } catch (error) { toast.error(error instanceof Error ? error.message : '保存失败') } finally { setSaving(false) }
  }

  const clearFilters = () => { setFilterKeyword(''); setFilterProtocol('all'); setFilterGroup('all'); setFilterAvailableOnly(false); setSortColumn(''); setSortOrder(undefined) }
  const chooseSort = (value: string) => { if (!value) { setSortColumn(''); setSortOrder(undefined); return } const [column, order] = value.split(':'); setSortColumn(column); setSortOrder(order as SortOrder) }

  return (
    <div className="bp-content" onClick={() => { setFilterOpen(false); setToolsOpen(false); setRowMenuId(null) }}>
      <section className="bp-hero">
        <div>
          <h1>
            代理池
            <em>{filteredList.length}</em>
          </h1>
          <p>统一管理单节点、链式代理、订阅自动更新、测速与出口 IP 健康画像。</p>
        </div>
        <div className="bp-kpi-strip">
          <div className="bp-kpi-pill"><span>代理总数</span><strong>{displayList.length}</strong></div>
          <div className="bp-kpi-pill sage"><span>当前可用</span><strong>{healthyCount}</strong></div>
          <div className="bp-kpi-pill"><span>平均延迟</span><strong>{averageLatency ? `${averageLatency} ms` : '—'}</strong></div>
          <div className="bp-kpi-pill"><span>订阅来源</span><strong>{sourceCount}</strong></div>
          <button className="bp-btn primary" type="button" onClick={() => importFlow.setImportModalOpen(true)}>
            <Plus size={14} weight="bold" />
            导入代理
          </button>
        </div>
      </section>

      <div className="bp-filter-bar" onClick={(e) => e.stopPropagation()}>
        <label className="bp-search">
          <MagnifyingGlass size={15} weight="regular" />
          <input value={filterKeyword} onChange={(e) => setFilterKeyword(e.target.value)} placeholder="搜索代理名称、服务器地址或分组…" />
        </label>

        <div className="bp-popover-wrap">
          <button
            className={`bp-btn${hasActiveFilters ? ' soft' : ''}`}
            type="button"
            onClick={() => { setFilterOpen((value) => !value); setToolsOpen(false) }}
          >
            <SlidersHorizontal size={15} weight={hasActiveFilters ? 'duotone' : 'regular'} />
            筛选{hasActiveFilters ? ' · 已启用' : ''}
            <CaretDown size={13} weight="bold" />
          </button>
          {filterOpen ? (
            <div className="bp-popover wide" style={{ left: 0, right: 'auto' }}>
              <div className="fish-form-grid two">
                <label className="fish-field">
                  <span>协议</span>
                  <select className="fish-select" value={filterProtocol} onChange={(e) => setFilterProtocol(e.target.value)}>
                    {protocolOptions.map((protocol) => (
                      <option key={protocol} value={protocol}>{protocol === 'all' ? '全部协议' : protocol.toUpperCase()}</option>
                    ))}
                  </select>
                </label>
                <label className="fish-field">
                  <span>分组</span>
                  <select className="fish-select" value={filterGroup} onChange={(e) => setFilterGroup(e.target.value)}>
                    <option value="all">全部分组</option>
                    {groups.map((group) => <option key={group} value={group}>{group}</option>)}
                  </select>
                </label>
                <label className="fish-field">
                  <span>排序</span>
                  <select className="fish-select" value={sortColumn && sortOrder ? `${sortColumn}:${sortOrder}` : ''} onChange={(e) => chooseSort(e.target.value)}>
                    <option value="">默认顺序</option>
                    <option value="proxyName:asc">名称 A → Z</option>
                    <option value="latency:asc">延迟低 → 高</option>
                    <option value="latency:desc">延迟高 → 低</option>
                  </select>
                </label>
                <div className="fish-setting-row compact">
                  <div><strong>只显示可用</strong><span>测速或 IP 通过</span></div>
                  <FishSwitch checked={filterAvailableOnly} onChange={setFilterAvailableOnly} />
                </div>
              </div>
              <div style={{ display: 'flex', justifyContent: 'flex-end' }}>
                <button className="bp-btn sm" type="button" onClick={clearFilters}><X size={13} />清除筛选</button>
              </div>
            </div>
          ) : null}
        </div>

        <button className="bp-btn" type="button" disabled={!filteredList.length || checks.testingAll} onClick={() => void checks.handleTestAll(filteredList)}>
          <Gauge size={15} weight="duotone" />
          {checks.testingAll ? '测速中…' : '测试全部'}
        </button>
        <button className="bp-btn" type="button" disabled={!filteredList.length || checks.checkingAllIPHealth} onClick={() => void checks.handleCheckAllIPHealth(filteredList)}>
          <ShieldCheck size={15} weight="duotone" />
          {checks.checkingAllIPHealth ? '检测中…' : 'IP 健康'}
        </button>
        <button className="bp-icon-btn" type="button" title="刷新列表" onClick={() => void loadProxies()}>
          <ArrowsClockwise size={15} weight="regular" />
        </button>

        <span className="fish-spacer" />

        {selectionMode ? (
          <>
            <span className="bp-pill accent">已选 {selection.selectedCount}</span>
            <button className="bp-btn sm" type="button" onClick={selection.handleToggleAll}>
              <CheckSquare size={14} weight="duotone" />{selection.allFilteredSelected ? '取消全选' : '全选'}
            </button>
            {selection.selectedCount ? (
              <button className="bp-btn sm danger" type="button" onClick={() => selection.setBatchDeleteConfirmOpen(true)}>
                <Trash size={14} weight="duotone" />删除所选
              </button>
            ) : null}
            <button className="bp-btn sm" type="button" onClick={() => setSelectionMode(false)}>完成</button>
          </>
        ) : null}

        <div className="bp-popover-wrap">
          <button
            className="bp-icon-btn"
            type="button"
            aria-label="更多工具"
            title="更多工具"
            onClick={() => { setToolsOpen((value) => !value); setFilterOpen(false) }}
          >
            <DotsThree size={18} weight="bold" />
          </button>
          {toolsOpen ? (
            <div className="bp-popover" style={{ minWidth: 248 }}>
              <button className="bp-popover-btn" type="button" onClick={() => { setSelectionMode(true); setToolsOpen(false) }}>
                <CheckSquare size={15} weight="duotone" />批量选择
              </button>
              <button className="bp-popover-btn" type="button" disabled={!sourceRefresh.hasURLImportSources} onClick={() => { void sourceRefresh.handleRefreshAllSources(false); setToolsOpen(false) }}>
                <ArrowsClockwise size={15} weight="regular" />刷新全部订阅
              </button>
              <button className="bp-popover-btn" type="button" onClick={() => { void checkSettingsFlow.openCheckSettings(); setToolsOpen(false) }}>
                <GearSix size={15} weight="duotone" />测速与检测设置
              </button>
              <button className="bp-popover-btn" type="button" onClick={() => { coreFlow.openCoreDownload(); setToolsOpen(false) }}>
                <ShareNetwork size={15} weight="duotone" />代理内核管理
              </button>
              <button className="bp-popover-btn" type="button" onClick={() => { setUsageGuideOpen(true); setToolsOpen(false) }}>
                <GlobeHemisphereWest size={15} weight="duotone" />格式与使用说明
              </button>
              <div style={{ borderTop: '1px solid var(--line)', margin: '4px 0' }} />
              <div style={{ padding: '6px 8px', display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 10 }}>
                <div>
                  <div style={{ fontSize: 12.5, fontWeight: 600 }}>订阅自动刷新</div>
                  <div style={{ fontSize: 11, color: 'var(--muted)' }}>每 {globalRefreshInterval} 分钟</div>
                </div>
                <FishSwitch checked={globalAutoRefreshEnabled} onChange={setGlobalAutoRefreshEnabled} />
              </div>
              {globalAutoRefreshEnabled ? (
                <label className="fish-field compact" style={{ padding: '0 8px 6px' }}>
                  <span>刷新间隔（分钟）</span>
                  <input className="fish-input" type="number" min={5} max={1440} value={globalRefreshIntervalM} onChange={(e) => setGlobalRefreshIntervalM(e.target.value)} />
                </label>
              ) : null}
            </div>
          ) : null}
        </div>
      </div>

      {loading ? (
        <div className="bp-empty">
          <strong>正在读取代理节点</strong>
          <span>正在加载本地代理池与订阅来源…</span>
        </div>
      ) : filteredList.length === 0 ? (
        <div className="bp-empty">
          <strong>没有匹配的代理节点</strong>
          <span>{hasActiveFilters ? '调整筛选条件，或清除筛选后再试。' : '点击右上角「导入代理」添加订阅链接、单节点或链式代理。'}</span>
        </div>
      ) : (
        <div className="bp-table-wrap">
          <table className="bp-table">
            <thead>
              <tr>
                {selectionMode ? <th style={{ width: 42 }} /> : null}
                <th>节点名称</th>
                <th style={{ width: 170 }}>分组 / 来源</th>
                <th style={{ width: 136 }}>延迟</th>
                <th style={{ width: 196 }}>出口 IP 健康</th>
                <th style={{ width: 232, textAlign: 'right' }}>操作</th>
              </tr>
            </thead>
            <tbody>
              {filteredList.map((record, idx) => {
                const builtin = BUILTIN_PROXY_IDS.has(record.proxyId)
                const health: ProxyIPHealthResult | undefined = checks.ipHealthMap[record.proxyId]
                const latency = checks.latencyMap[record.proxyId]
                const sourceLabel = record.sourceUrl ? sourceHostLabel(record.sourceUrl) : '手动添加'
                const latencyGood = typeof latency === 'number' && latency >= 0 && latency < 250
                const latencyBad = typeof latency === 'number' && latency < -1
                const tone = `t${(idx % 3) + 1}`

                return (
                  <tr key={record.proxyId} className={selection.selectedIds.has(record.proxyId) ? 'selected' : ''}>
                    {selectionMode ? (
                      <td>
                        <input
                          className="fish-row-check"
                          type="checkbox"
                          disabled={builtin}
                          checked={selection.selectedIds.has(record.proxyId)}
                          onChange={() => selection.handleToggleOne(record.proxyId)}
                        />
                      </td>
                    ) : null}
                    <td>
                      <div style={{ display: 'flex', alignItems: 'center', gap: 10 }}>
                        <div className={`bp-emblem ${tone}`} style={{ width: 34, height: 34, borderRadius: 9 }}>
                          <ShareNetwork size={16} weight="duotone" />
                        </div>
                        <div style={{ minWidth: 0 }}>
                          <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
                            <strong style={{ fontWeight: 640 }}>{record.proxyName}</strong>
                            <span className="bp-code">{record.type.toUpperCase()}</span>
                          </div>
                          <div className="mono" style={{ fontSize: 11.5, color: 'var(--muted)', marginTop: 1 }}>
                            {record.server || 'DIRECT'}{record.port ? `:${record.port}` : ''}
                          </div>
                        </div>
                      </div>
                    </td>
                    <td>
                      <div style={{ display: 'grid', gap: 2 }}>
                        <span style={{ fontWeight: 560 }}>{record.groupName || '未分组'}</span>
                        <small style={{ fontSize: 11.5, color: 'var(--muted)' }}>{sourceLabel}</small>
                      </div>
                    </td>
                    <td>
                      <div style={{ display: 'grid', gap: 2 }}>
                        <span className={`bp-pill mono${latencyGood ? ' sage' : latencyBad ? ' danger' : ''}`} style={{ width: 'fit-content' }}>
                          {record.proxyConfig === 'direct://' ? 'DIRECT' : latencyLabel(latency)}
                        </span>
                        <small style={{ fontSize: 11, color: 'var(--muted)' }}>{checks.latencyEngineMap[record.proxyId] || '延迟检测'}</small>
                      </div>
                    </td>
                    <td>
                      <div style={{ display: 'grid', gap: 2 }}>
                        <span className={`bp-pill mono${health?.ok ? ' sage' : health && !health.ok ? ' danger' : ''}`} style={{ width: 'fit-content' }}>
                          {record.proxyConfig === 'direct://'
                            ? '不适用'
                            : checks.checkingIPHealthIds.has(record.proxyId)
                              ? '检测中…'
                              : health?.ok
                                ? health.ip || '健康'
                                : health
                                  ? '检测失败'
                                  : '未检测'}
                        </span>
                        <small style={{ fontSize: 11, color: 'var(--muted)', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap', maxWidth: 180 }}>
                          {health?.ok ? `${health.isResidential ? '住宅' : '机房'} · fraud ${health.fraudScore}` : health?.error || '出口画像'}
                        </small>
                      </div>
                    </td>
                    <td onClick={(e) => e.stopPropagation()}>
                      <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 6 }}>
                        <button
                          className="bp-btn sm"
                          type="button"
                          disabled={record.proxyConfig === 'direct://' || latency === -1}
                          onClick={() => void checks.handleTestOne(record)}
                        >
                          <Gauge size={14} weight="duotone" />测速
                        </button>
                        <button
                          className="bp-btn sm"
                          type="button"
                          disabled={builtin}
                          onClick={() => handleEdit(record)}
                        >
                          <PencilSimple size={14} weight="duotone" />编辑
                        </button>
                        {!builtin && !record.proxyConfig.trim().toLowerCase().startsWith('chain+') ? (
                          <button
                            className="bp-btn sm"
                            type="button"
                            onClick={() => handleOpenChainCreateFromNode(record)}
                          >
                            <ShareNetwork size={14} weight="duotone" />链式
                          </button>
                        ) : null}
                        <div className="bp-popover-wrap">
                          <button
                            className="bp-icon-btn sm"
                            type="button"
                            onClick={() => setRowMenuId(rowMenuId === record.proxyId ? null : record.proxyId)}
                          >
                            <DotsThree size={17} weight="bold" />
                          </button>
                          {rowMenuId === record.proxyId ? (
                            <div className="bp-popover" style={{ minWidth: 170 }}>
                              {record.sourceId && record.sourceUrl ? (
                                <button className="bp-popover-btn" type="button" onClick={() => { void sourceRefresh.refreshSingleSource(record.sourceId, false); setRowMenuId(null) }}>
                                  <ArrowsClockwise size={14} weight="regular" />刷新订阅
                                </button>
                              ) : null}
                              <button className="bp-popover-btn" type="button" disabled={record.proxyConfig === 'direct://'} onClick={() => { void checks.handleCheckOneIPHealth(record); setRowMenuId(null) }}>
                                <ShieldCheck size={14} weight="duotone" />检测 IP 健康
                              </button>
                              {health ? (
                                <button className="bp-popover-btn" type="button" onClick={() => { checks.openIPHealthDetail(record.proxyId); setRowMenuId(null) }}>
                                  <GlobeHemisphereWest size={14} weight="duotone" />查看原始结果
                                </button>
                              ) : null}
                              <button className="bp-popover-btn danger" type="button" disabled={builtin} onClick={() => { deleteFlow.handleDeleteClick(record.proxyId); setRowMenuId(null) }}>
                                <Trash size={14} weight="duotone" />删除节点
                              </button>
                            </div>
                          ) : null}
                        </div>
                      </div>
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
      )}

      <FishProxyImportModal open={importFlow.importModalOpen} groups={groups} proxies={proxies} mode={importFlow.importMode} url={importFlow.importUrl} fetchProxyId={importFlow.importFetchProxyId} resolvedUrl={importFlow.importResolvedUrl} text={importFlow.importText} dns={importFlow.importDnsServers} prefix={importFlow.importNamePrefix} group={importFlow.importGroupName} directDefaultProtocol={importFlow.importDirectProtocol} chainText={importFlow.chainImportText} directText={importFlow.directImportText} chainForm={importFlow.chainImportForm} directForm={importFlow.directImportForm} fetching={importFlow.fetchingImportUrl} parsing={importFlow.parsingImport} canParse={importFlow.canParseImport} onClose={() => importFlow.setImportModalOpen(false)} onParse={importFlow.handleParseImport} onFetchURL={importFlow.handleFetchImportURL} onModeChange={importFlow.handleImportModeChange} onUrlChange={importFlow.handleImportUrlChange} onFetchProxyChange={importFlow.setImportFetchProxyId} onTextChange={importFlow.setImportText} onDnsChange={importFlow.setImportDnsServers} onPrefixChange={importFlow.setImportNamePrefix} onGroupChange={importFlow.setImportGroupName} onDirectDefaultProtocolChange={importFlow.setImportDirectProtocol} onChainTextChange={importFlow.setChainImportText} onDirectTextChange={importFlow.setDirectImportText} onApplyChainJSON={importFlow.handleApplyChainJSON} onApplyDirectText={importFlow.handleApplyDirectText} onChainFormChange={(patch) => importFlow.setChainImportForm((current) => ({ ...current, ...patch }))} onChainHopChange={importFlow.updateChainImportHop} onDirectFormChange={(patch) => importFlow.setDirectImportForm((current) => ({ ...current, ...patch }))} onFillChainTemplate={importFlow.handleFillChainTemplate} onCopyChainTemplate={() => void importFlow.handleCopyChainTemplate()} onFillDirectTemplate={importFlow.handleFillDirectTemplate} onCopyDirectTemplate={() => void importFlow.handleCopyDirectTemplate()} />
      <FishProxyChainCreateModal open={chainCreateOpen} saving={savingChainCreate} groups={groups} proxies={proxies} form={chainCreateForm} groupName={chainCreateGroup} preferredKernel={chainCreateKernel} onGroupNameChange={setChainCreateGroup} onKernelChange={setChainCreateKernel} onFormChange={(patch) => setChainCreateForm((current) => ({ ...current, ...patch }))} onHopChange={updateChainCreateHop} onClose={() => setChainCreateOpen(false)} onSave={() => void handleSaveChainCreate()} />
      <FishProxyPreviewModal open={importFlow.previewModalOpen} list={importFlow.previewList} removedCount={importFlow.removedPreviewProxyNames.length} importing={importFlow.importing} onClose={() => importFlow.setPreviewModalOpen(false)} onBack={() => { importFlow.setPreviewModalOpen(false); importFlow.setImportModalOpen(true) }} onConfirm={() => void importFlow.handleConfirmImport()} onRemove={importFlow.handleRemovePreviewProxy} />
      <FishProxyEditModal open={editModalOpen} saving={saving} groups={groups} proxies={proxies.filter((proxy) => proxy.proxyId !== editingProxy?.proxyId)} form={editForm} chainMode={chainEditMode} chainForm={chainEditForm} directMode={directEditMode} directForm={directEditForm} onClose={() => setEditModalOpen(false)} onSave={() => void handleSaveProxy()} onChange={(patch) => setEditForm((current) => ({ ...current, ...patch }))} onChainFormChange={(patch) => setChainEditForm((current) => ({ ...current, ...patch }))} onDirectFormChange={(patch) => setDirectEditForm((current) => ({ ...current, ...patch }))} onChainHopChange={updateChainEditHop} />
      <FishProxyHealthModal open={checks.ipHealthDetailOpen} detail={checks.currentIPHealthDetail} onClose={() => checks.setIPHealthDetailOpen(false)} />
      <FishProxyCheckSettingsModal open={checkSettingsFlow.checkSettingsOpen} settings={checkSettingsFlow.checkSettings} targetsText={checkSettingsFlow.checkTargetsText} saving={checkSettingsFlow.savingCheckSettings} onClose={() => checkSettingsFlow.setCheckSettingsOpen(false)} onSave={() => void checkSettingsFlow.saveCheckSettings()} onSettingsChange={checkSettingsFlow.setCheckSettings} onTargetsTextChange={checkSettingsFlow.setCheckTargetsText} />
      <FishProxyCoreModal open={coreFlow.coreDownloadOpen} core={coreFlow.coreDownloadType} goos={coreFlow.coreDownloadGOOS} goarch={coreFlow.coreDownloadGOARCH} downloadProxy={coreFlow.coreDownloadProxy} progress={coreFlow.coreDownloadProgress} status={coreFlow.downloadCoreStatus} statusLoading={coreFlow.downloadCoreStatusLoading} onCoreChange={coreFlow.setCoreDownloadType} onGOOSChange={coreFlow.setCoreDownloadGOOS} onGOARCHChange={coreFlow.setCoreDownloadGOARCH} onDownloadProxyChange={coreFlow.setCoreDownloadProxy} onClose={coreFlow.closeCoreDownload} onStart={() => void coreFlow.handleStartCoreDownload()} />
      <FishProxyGuideModal open={usageGuideOpen} onClose={() => setUsageGuideOpen(false)} />
      <FishConfirm open={deleteFlow.deleteConfirmOpen} title="删除代理" content="确定删除这个代理吗？此操作不可恢复。" confirmText="删除" danger onClose={() => deleteFlow.setDeleteConfirmOpen(false)} onConfirm={() => { void deleteFlow.handleDeleteConfirm(); deleteFlow.setDeleteConfirmOpen(false) }} />
      <FishConfirm open={selection.batchDeleteConfirmOpen} title="批量删除代理" content={`确定删除选中的 ${selection.selectedCount} 个代理吗？此操作不可恢复。`} confirmText="删除" danger onClose={() => selection.setBatchDeleteConfirmOpen(false)} onConfirm={() => { void selection.handleBatchDeleteConfirm(); selection.setBatchDeleteConfirmOpen(false); setSelectionMode(false) }} />
    </div>
  )
}
