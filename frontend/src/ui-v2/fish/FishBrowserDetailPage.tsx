import { useEffect, useMemo, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import {
  ArrowClockwise,
  ArrowLeft,
  ArrowsClockwise,
  ArrowSquareOut,
  Copy,
  GlobeHemisphereWest,
  PencilSimple,
  Play,
  Square,
  Stack,
  TerminalWindow,
} from './AppIcons'
import type { BrowserCore, BrowserGroup, BrowserProfile, BrowserProxy, BrowserTab } from '../../modules/browser/types'
import {
  fetchBrowserCores,
  fetchBrowserProfiles,
  fetchBrowserProxies,
  fetchBrowserTabs,
  fetchGroups,
  openBrowserUrl,
  regenerateBrowserProfileCode,
  restartBrowserInstance,
  startBrowserInstance,
  stopBrowserInstance,
} from '../../modules/browser/api'
import { resolveActionErrorMessage, resolveActionFeedback } from '../../modules/browser/utils/actionErrors'
import { warmupProfileProxyBeforeStart } from '../../modules/browser/utils/proxyWarmup'
import { browserRuntimeLabel, isBrowserRuntimeStoppable, normalizeBrowserRuntimeState } from '../../modules/browser/utils/runtimeState'
import { toast } from '../../shared/components'
import { FishCookiePanel, FishSnapshotPanel } from './FishDetailDataPanels'
import { FishEnvironmentPanel } from './FishEnvironmentPanel'

type DetailTab = 'overview' | 'environment' | 'cookies' | 'snapshots'
type PendingAction = 'starting' | 'stopping' | 'restarting' | null

function formatTime(value?: string) {
  if (!value) return '—'
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? '—' : date.toLocaleString('zh-CN')
}

function statusLabel(profile: BrowserProfile) {
  const state = normalizeBrowserRuntimeState(profile)
  if (state === 'failed') return { label: '异常', tone: 'off' }
  if (state === 'starting' || state === 'stopping') return { label: browserRuntimeLabel(profile), tone: 'warn' }
  if (state !== 'running') return { label: '已停止', tone: 'off' }
  if (!profile.debugReady) return { label: '运行中 · 待就绪', tone: 'warn' }
  return { label: '运行中', tone: 'on' }
}

function SummaryPanel({ title, description, children }: { title: string; description?: string; children: React.ReactNode }) {
  return <section className="fish-panel"><div className="fish-panel-head"><div><strong>{title}</strong>{description ? <span>{description}</span> : null}</div></div><div className="fish-panel-body fish-summary-list">{children}</div></section>
}

function SummaryRow({ label, children }: { label: string; children: React.ReactNode }) {
  return <div><span>{label}</span><strong>{children}</strong></div>
}

export function FishBrowserDetailPage() {
  const { id } = useParams()
  const [profile, setProfile] = useState<BrowserProfile | null>(null)
  const [tabs, setTabs] = useState<BrowserTab[]>([])
  const [cores, setCores] = useState<BrowserCore[]>([])
  const [proxies, setProxies] = useState<BrowserProxy[]>([])
  const [groups, setGroups] = useState<BrowserGroup[]>([])
  const [targetUrl, setTargetUrl] = useState('https://example.com')
  const [activeTab, setActiveTab] = useState<DetailTab>('overview')
  const [pendingAction, setPendingAction] = useState<PendingAction>(null)
  const [loading, setLoading] = useState(true)

  const loadProfile = async () => {
    const list = await fetchBrowserProfiles()
    const current = list.find((item) => item.profileId === id) || null
    setProfile(current)
    return current
  }

  const loadTabs = async () => {
    if (!id) return
    try { setTabs(await fetchBrowserTabs(id)) }
    catch { setTabs([]) }
  }

  useEffect(() => {
    let cancelled = false
    const load = async () => {
      setLoading(true)
      try {
        const [profileList, coreList, proxyList, groupList] = await Promise.all([fetchBrowserProfiles(), fetchBrowserCores(), fetchBrowserProxies(), fetchGroups()])
        if (cancelled) return
        setProfile(profileList.find((item) => item.profileId === id) || null)
        setCores(coreList); setProxies(proxyList); setGroups(groupList)
        if (id) {
          try { setTabs(await fetchBrowserTabs(id)) } catch { setTabs([]) }
        }
      } finally { if (!cancelled) setLoading(false) }
    }
    void load()
    return () => { cancelled = true }
  }, [id])

  useEffect(() => {
    if (!id) return
    const runtime = (window as Window & { runtime?: { EventsOn?: (event: string, callback: (payload: unknown) => void) => (() => void) | void } }).runtime
    if (!runtime?.EventsOn) return
    const handleRuntimeChange = (eventName: string, payload: unknown) => {
      const value = payload as { profileId?: string; error?: string; runtimeState?: string } | string
      const profileId = typeof value === 'string' ? value : value?.profileId
      if (profileId !== id) return
      setPendingAction(null)
      if (eventName === 'browser:instance:stopped' || eventName === 'browser:instance:crashed' || eventName === 'browser:instance:failed') {
        const nextState = typeof value === 'object' && value?.runtimeState
          ? value.runtimeState
          : (eventName === 'browser:instance:failed' ? 'failed' : 'stopped')
        setProfile((current) => current ? {
          ...current,
          runtimeState: nextState,
          running: false,
          debugReady: false,
          pid: 0,
          debugPort: 0,
          lastError: typeof value === 'object' && typeof value?.error === 'string' ? value.error : current.lastError,
        } : current)
        setTabs([])
      } else {
        void loadTabs()
      }
      void loadProfile()
    }
    const offs = ['browser:instance:started', 'browser:instance:updated', 'browser:instance:stopped', 'browser:instance:crashed', 'browser:instance:failed'].map((event) => runtime.EventsOn?.(event, (payload: unknown) => handleRuntimeChange(event, payload)))
    return () => offs.forEach((off) => off?.())
  }, [id])

  const coreName = useMemo(() => {
    if (!profile?.coreId || profile.coreId.toLowerCase() === 'default') return cores.find((core) => core.isDefault)?.coreName || '默认内核'
    return cores.find((core) => core.coreId === profile.coreId)?.coreName || profile.coreId
  }, [cores, profile])
  const proxyName = useMemo(() => {
    if (!profile) return '—'
    if (profile.proxyId) return proxies.find((proxy) => proxy.proxyId === profile.proxyId)?.proxyName || profile.proxyId
    return profile.proxyConfig || 'DIRECT'
  }, [proxies, profile])
  const groupName = useMemo(() => profile?.groupId ? groups.find((group) => group.groupId === profile.groupId)?.groupName || profile.groupId : '未分组', [groups, profile])

  if (loading) return <div className="fish-content"><div className="fish-empty"><strong>正在读取实例详情</strong><span>同步运行状态、标签页和配置摘要。</span></div></div>
  if (!profile) return <div className="fish-content"><div className="fish-empty"><strong>没有找到该实例</strong><span>它可能已被删除或移入回收站。</span><Link className="fish-btn" to="/browser/list" style={{ marginTop: 14 }}>返回实例列表</Link></div></div>

  const runtimeStatus = statusLabel(profile)
  const runtimeState = normalizeBrowserRuntimeState(profile)
  const isStarting = pendingAction === 'starting' || runtimeState === 'starting'
  const isStopping = pendingAction === 'stopping' || runtimeState === 'stopping'
  const isRestarting = pendingAction === 'restarting'
  const isBusy = pendingAction !== null || runtimeState === 'starting' || runtimeState === 'stopping'
  const isRunning = runtimeState === 'running'
  const isStoppable = isBrowserRuntimeStoppable(profile)

  const start = async () => {
    setPendingAction('starting')
    try {
      await warmupProfileProxyBeforeStart(profile)
      const updated = await startBrowserInstance(profile.profileId)
      if (updated) setProfile(updated)
      if (updated?.running && !updated.debugReady && updated.runtimeWarning) toast.warning(updated.runtimeWarning)
      else toast.success('实例已启动')
    } catch (error) {
      const feedback = resolveActionFeedback(error, '实例启动失败')
      feedback.tone === 'warning' ? toast.warning(feedback.message) : toast.error(feedback.message)
    } finally { await loadProfile(); setPendingAction(null) }
  }

  const stop = async () => {
    setPendingAction('stopping')
    try { const updated = await stopBrowserInstance(profile.profileId); if (updated) setProfile(updated); toast.success('实例已停止') }
    catch (error) { toast.error(resolveActionErrorMessage(error, '实例停止失败')) }
    finally { await loadProfile(); setPendingAction(null) }
  }

  const restart = async () => {
    setPendingAction('restarting')
    try { await warmupProfileProxyBeforeStart(profile); const updated = await restartBrowserInstance(profile.profileId); if (updated) setProfile(updated); toast.success('实例已重启') }
    catch (error) {
      const feedback = resolveActionFeedback(error, '实例重启失败')
      feedback.tone === 'warning' ? toast.warning(feedback.message) : toast.error(feedback.message)
    } finally { await loadProfile(); setPendingAction(null) }
  }

  const openUrl = async () => {
    const url = targetUrl.trim()
    if (!url) { toast.warning('请输入目标地址'); return }
    try { const opened = await openBrowserUrl(profile.profileId, url); opened ? toast.success('已在实例中打开地址') : toast.warning('打开指令未执行') }
    catch (error) {
      const feedback = resolveActionFeedback(error, '打开地址失败')
      feedback.tone === 'warning' ? toast.warning(feedback.message) : toast.error(feedback.message)
    }
  }

  const copyCode = async () => {
    if (!profile.launchCode) return
    try { await navigator.clipboard.writeText(profile.launchCode); toast.success('已复制快捷码') }
    catch { toast.error('复制快捷码失败') }
  }

  const regenerateCode = async () => {
    try { await regenerateBrowserProfileCode(profile.profileId); await loadProfile(); toast.success('快捷码已重新生成') }
    catch (error) { toast.error(error instanceof Error ? error.message : '重新生成快捷码失败') }
  }

  return (
    <div className="bp-content">
      <section className="bp-hero">
        <div style={{ display: 'flex', alignItems: 'center', gap: 14 }}>
          <div className="bp-emblem t1" style={{ width: 48, height: 48, borderRadius: 14 }}>
            <TerminalWindow size={24} weight="duotone" />
            <span className={`bp-emblem-dot${runtimeStatus.tone === 'on' ? ' running' : runtimeStatus.tone === 'warn' ? ' warn' : ''}`} />
          </div>
          <div>
            <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
              <h1 style={{ margin: 0 }}>{profile.profileName}</h1>
              <span className={`bp-pill${runtimeStatus.tone === 'on' ? ' sage' : runtimeStatus.tone === 'warn' ? ' warn' : ''}`}>
                {runtimeStatus.label}
              </span>
              {profile.tags.slice(0, 4).map((tag) => (
                <span className="bp-pill accent" key={tag}>{tag}</span>
              ))}
            </div>
            <p className="mono">{profile.launchCode || profile.profileId} · {groupName}</p>
          </div>
        </div>
        <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
          <Link className="bp-btn" to="/browser/list"><ArrowLeft size={15} weight="regular" />返回</Link>
          <Link className="bp-btn" to={`/browser/edit/${profile.profileId}`}><PencilSimple size={15} weight="duotone" />编辑</Link>
          {isStoppable ? (
            <button className="bp-btn running" type="button" disabled={isBusy && !isStopping} onClick={() => void stop()}>
              <Square size={14} weight="duotone" />{isStopping ? '停止中…' : '停止实例'}
            </button>
          ) : (
            <button className="bp-btn primary" type="button" disabled={isBusy} onClick={() => void start()}>
              <Play size={14} weight="fill" />{isStarting ? '启动中…' : '启动实例'}
            </button>
          )}
          <button className="bp-icon-btn" type="button" disabled={isBusy && !isRestarting} title="重启实例" onClick={() => void restart()}>
            <ArrowClockwise size={15} weight="regular" />
          </button>
        </div>
      </section>

      <div className="bp-tabs" role="tablist">
        <button className={activeTab === 'overview' ? 'active' : ''} type="button" onClick={() => setActiveTab('overview')}>概览</button>
        <button className={activeTab === 'environment' ? 'active' : ''} type="button" onClick={() => setActiveTab('environment')}>环境契约</button>
        <button className={activeTab === 'cookies' ? 'active' : ''} type="button" onClick={() => setActiveTab('cookies')}>Cookie</button>
        <button className={activeTab === 'snapshots' ? 'active' : ''} type="button" onClick={() => setActiveTab('snapshots')}>快照</button>
      </div>

      {activeTab === 'overview' ? (
        <div style={{ display: 'grid', gap: 14 }}>
          <div className="bp-grid-3">
            <SummaryPanel title="运行信息" description="进程、调试状态与最近运行时间。">
              <SummaryRow label="状态">
                <span className={`bp-pill${isRunning && profile.debugReady ? ' sage' : isRunning || runtimeState === 'starting' || runtimeState === 'stopping' ? ' warn' : ''}`}>
                  {runtimeStatus.label}
                </span>
              </SummaryRow>
              <SummaryRow label="进程 PID">{profile.pid || '—'}</SummaryRow>
              <SummaryRow label="调试端口">{profile.debugPort || '—'}</SummaryRow>
              <SummaryRow label="调试状态">{profile.debugReady ? '已就绪' : isRunning ? '等待就绪' : '—'}</SummaryRow>
              <SummaryRow label="最近启动">{formatTime(profile.lastStartAt)}</SummaryRow>
              <SummaryRow label="最近停止">{formatTime(profile.lastStopAt)}</SummaryRow>
            </SummaryPanel>

            <SummaryPanel title="配置摘要" description="当前实例身份、内核与网络绑定。">
              <SummaryRow label="内核">{coreName}</SummaryRow>
              <SummaryRow label="代理">{proxyName}</SummaryRow>
              <SummaryRow label="分组">{groupName}</SummaryRow>
              <SummaryRow label="指纹参数">{profile.fingerprintArgs.length} 项</SummaryRow>
              <SummaryRow label="启动参数">{profile.launchArgs.length} 项</SummaryRow>
              <SummaryRow label="内存限制">{profile.memoryLimitMb > 0 ? `${profile.memoryLimitMb} MB` : '不限制'}</SummaryRow>
            </SummaryPanel>

            <SummaryPanel title="数据与快捷码" description="本地目录和快速唤起标识。">
              <SummaryRow label="数据目录"><span className="fish-breakable mono">{profile.userDataDir || '—'}</span></SummaryRow>
              <SummaryRow label="快捷码">
                {profile.launchCode ? (
                  <span className="fish-code-actions">
                    <code className="bp-code">{profile.launchCode}</code>
                    <button className="bp-icon-btn sm" type="button" title="复制" onClick={() => void copyCode()}><Copy size={14} weight="duotone" /></button>
                    <button className="bp-icon-btn sm" type="button" title="重新生成" onClick={() => void regenerateCode()}><ArrowsClockwise size={14} weight="regular" /></button>
                  </span>
                ) : '—'}
              </SummaryRow>
              <SummaryRow label="创建时间">{formatTime(profile.createdAt)}</SummaryRow>
              <SummaryRow label="最近更新">{formatTime(profile.updatedAt)}</SummaryRow>
            </SummaryPanel>
          </div>

          {profile.lastError ? <div className="bp-banner danger"><strong>最近错误：</strong><span>{profile.lastError}</span></div> : null}
          {profile.runtimeWarning ? <div className="bp-banner warn"><strong>运行提示：</strong><span>{profile.runtimeWarning}</span></div> : null}

          <section className="bp-surface">
            <div className="bp-surface-head">
              <div className="bp-surface-head-title">
                <strong>打开地址</strong>
                <span>向当前运行中的实例发送新标签页打开指令。</span>
              </div>
            </div>
            <div className="bp-surface-body">
              <div className="fish-inline-control">
                <input
                  className="fish-input mono"
                  value={targetUrl}
                  onChange={(event) => setTargetUrl(event.target.value)}
                  placeholder="https://example.com"
                  onKeyDown={(event) => { if (event.key === 'Enter') void openUrl() }}
                />
                <button className="bp-btn primary" type="button" disabled={!isRunning} onClick={() => void openUrl()}>
                  <GlobeHemisphereWest size={15} weight="duotone" />打开
                </button>
              </div>
            </div>
          </section>

          <section className="bp-surface">
            <div className="bp-surface-head">
              <div className="bp-surface-head-title">
                <strong>标签页</strong>
                <span>{isRunning ? `当前打开 ${tabs.length} 个标签页` : '实例未运行'}</span>
              </div>
              <button className="bp-btn sm" type="button" disabled={!isRunning} onClick={() => void loadTabs()}>
                <ArrowsClockwise size={14} weight="regular" />刷新
              </button>
            </div>
            <div className="bp-surface-body no-pad">
              {tabs.length ? (
                tabs.map((tab) => (
                  <div className="bp-list-row" key={tab.tabId}>
                    <Stack size={16} weight="duotone" style={{ color: 'var(--muted)' }} />
                    <div className="bp-list-main">
                      <strong>{tab.title || '无标题页面'}</strong>
                      <small className="mono">{tab.url}</small>
                    </div>
                    <span className={`bp-pill${tab.active ? ' sage' : ''}`}>{tab.active ? '当前' : '后台'}</span>
                    <ArrowSquareOut size={15} style={{ color: 'var(--muted)' }} />
                  </div>
                ))
              ) : (
                <div style={{ padding: '28px 18px', textAlign: 'center', color: 'var(--muted)' }}>
                  <strong style={{ display: 'block', color: 'var(--text)', marginBottom: 4 }}>
                    {isRunning ? '暂无标签页信息' : '实例未运行'}
                  </strong>
                  <span style={{ fontSize: 12 }}>
                    {isRunning ? '调试接口就绪后点击刷新即可查看实时标签页。' : '启动实例后可实时管理标签页与执行页面操作。'}
                  </span>
                </div>
              )}
            </div>
          </section>
        </div>
      ) : null}

      {activeTab === 'environment' ? <FishEnvironmentPanel profileId={profile.profileId} running={isRunning} /> : null}
      {activeTab === 'cookies' ? <FishCookiePanel profileId={profile.profileId} profileName={profile.profileName} running={isRunning} ready={isRunning && profile.debugReady} /> : null}
      {activeTab === 'snapshots' ? <FishSnapshotPanel profileId={profile.profileId} running={isRunning} /> : null}
    </div>
  )
}
