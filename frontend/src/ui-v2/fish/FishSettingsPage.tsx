import { useCallback, useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { ArrowsClockwise, DownloadSimple, FloppyDisk, ShieldCheck } from './AppIcons'
import { toast } from '../../shared/components'
import { themeConfigs, useTheme, type ThemeType } from '../../shared/theme'
import {
  CLOSE_BEHAVIOR_OPTIONS,
  getCloseBehaviorPreference,
  setCloseBehaviorPreference,
  subscribeCloseBehaviorPreference,
  type CloseBehaviorPreference,
} from '../../shared/utils/closeBehavior'
import {
  automationProbeSystemNode,
  automationRuntimeSelfCheck,
  fetchAutomationState,
  fetchLaunchServerSettings,
  fetchSettings,
  installAutomationRuntime,
  resetSettings,
  saveAutomationRuntimeSettings,
  saveAutomationScriptPackageSettings,
  saveAutomationSettings,
  saveLaunchServerSettings,
  saveSettings,
  type AutomationNodeSource,
  type AutomationRuntimeCheck,
  type AutomationState,
  type AutomationSystemNodeProbe,
  type LaunchServerSettings,
} from '../../modules/settings/api'
import type { AppSettings } from '../../modules/settings/types'
import type { AutomationRuntimeProgress } from '../../modules/settings/progress'
import { fetchBrowserSettings, saveBrowserSettings } from '../../modules/browser/api/settings'
import type { BrowserDiagnosticsMode, BrowserSettings } from '../../modules/browser/types'
import { FishConfirm, FishSwitch } from './FishFormPrimitives'
import './fish-modules.css'

type Tab = 'general' | 'automation' | 'backup' | 'advanced'
type Action = 'none' | 'runtime'

const DIAGNOSTICS_MODE_OPTIONS: { value: BrowserDiagnosticsMode; label: string }[] = [
  { value: 'light', label: '轻量模式（推荐，仅监控页面）' },
  { value: 'off', label: '关闭（不建立常驻 CDP 监控）' },
  { value: 'full', label: '完整模式（监控页面与 Worker）' },
]

const CANVAS_NOISE_FLAGS = ['--fingerprinting-canvas-image-data-noise', '--fingerprint-canvas-noise']
const CLIENT_RECTS_NOISE_FLAGS = ['--fingerprinting-client-rects-noise', '--fingerprint-client-rects-noise']

function normalizeDiagnosticsMode(value?: string): BrowserDiagnosticsMode {
  const normalized = (value || '').trim().toLowerCase()
  if (normalized === 'off' || normalized === 'full') return normalized
  return 'light'
}

function readNoiseFlagEnabled(args: string[] | undefined, flagKeys: string[]): boolean {
  let state: boolean | null = null
  for (const raw of args || []) {
    const trimmed = raw.trim()
    const eqIndex = trimmed.indexOf('=')
    const key = (eqIndex >= 0 ? trimmed.slice(0, eqIndex) : trimmed).toLowerCase()
    if (!flagKeys.includes(key)) continue
    if (eqIndex < 0) {
      state = true
      continue
    }
    const val = trimmed.slice(eqIndex + 1).trim().toLowerCase()
    state = !(val === '0' || val === 'false' || val === 'off' || val === 'no')
  }
  return state === true
}

function updateNoiseFlagArgs(args: string[] | undefined, flagKeys: string[], enabled: boolean): string[] {
  const filtered = (args || []).filter((raw) => {
    const trimmed = raw.trim()
    const eqIndex = trimmed.indexOf('=')
    const key = (eqIndex >= 0 ? trimmed.slice(0, eqIndex) : trimmed).toLowerCase()
    return !flagKeys.includes(key)
  })
  return [...filtered, enabled ? flagKeys[0] : `${flagKeys[0]}=0`]
}

export function FishSettingsPage() {
  const navigate = useNavigate()
  const { theme, setTheme } = useTheme()
  const [tab, setTab] = useState<Tab>('general')
  const [settings, setSettings] = useState<AppSettings | null>(null)
  const [browserSettings, setBrowserSettings] = useState<BrowserSettings | null>(null)
  const [automation, setAutomation] = useState<AutomationState | null>(null)
  const [launch, setLaunch] = useState<LaunchServerSettings | null>(null)
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [action, setAction] = useState<Action>('none')
  const [automationProgress, setAutomationProgress] = useState<AutomationRuntimeProgress | null>(null)
  const [nodePath, setNodePath] = useState('')
  const [nodeProbe, setNodeProbe] = useState<AutomationSystemNodeProbe | null>(null)
  const [runtimeCheck, setRuntimeCheck] = useState<AutomationRuntimeCheck | null>(null)
  const [resetSettingsOpen, setResetSettingsOpen] = useState(false)
  const [closeBehavior, setCloseBehavior] = useState<CloseBehaviorPreference>(() => getCloseBehaviorPreference())

  useEffect(() => subscribeCloseBehaviorPreference(setCloseBehavior), [])

  const load = useCallback(async () => {
    setLoading(true)
    try {
      const [nextSettings, nextBrowserSettings, nextAutomation, nextLaunch] = await Promise.all([
        fetchSettings(),
        fetchBrowserSettings(),
        fetchAutomationState(),
        fetchLaunchServerSettings(),
      ])
      setSettings(nextSettings)
      setBrowserSettings({
        ...nextBrowserSettings,
        diagnosticsMode: normalizeDiagnosticsMode(nextBrowserSettings.diagnosticsMode),
      })
      setAutomation(nextAutomation)
      setLaunch(nextLaunch)
      setNodePath(nextAutomation.settings.systemNodePath || nextAutomation.status.systemNodePath || '')
    } catch (error) {
      toast.error(error instanceof Error ? error.message : '设置加载失败')
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  useEffect(() => {
    const runtime = (window as Window & {
      runtime?: { EventsOn?: (name: string, cb: (payload: any) => void) => (() => void) | void }
    }).runtime
    const offRuntime = runtime?.EventsOn?.('automation:runtime:progress', (payload: any) => {
      const next: AutomationRuntimeProgress = {
        phase: String(payload?.phase || 'working'),
        progress: Number(payload?.progress) || 0,
        message: String(payload?.message || '正在准备自动化运行时…'),
        component: payload?.component,
      }
      setAutomationProgress(next)
      if (next.phase === 'done' || next.phase === 'error') {
        void fetchAutomationState().then(setAutomation).catch(() => {})
      }
    }) || (() => {})
    return () => offRuntime()
  }, [])

  const saveGeneral = async () => {
    if (!settings) return
    setSaving(true)
    try {
      const ok = await saveSettings(settings)
      if (!ok) throw new Error('保存失败')
      toast.success('通用设置已保存')
    } catch (error) {
      toast.error(error instanceof Error ? error.message : '保存失败')
    } finally {
      setSaving(false)
    }
  }

  const resetGeneral = async () => {
    try {
      const nextSettings = await resetSettings()
      const [nextAutomation, nextLaunch] = await Promise.all([
        fetchAutomationState(),
        fetchLaunchServerSettings(),
      ])
      setSettings(nextSettings)
      setTheme(nextSettings.theme as ThemeType)
      setCloseBehaviorPreference('ask')
      setCloseBehavior('ask')
      setAutomation(nextAutomation)
      setLaunch(nextLaunch)
      setNodePath(nextAutomation.settings.systemNodePath || nextAutomation.status.systemNodePath || '')
      setNodeProbe(null)
      setRuntimeCheck(null)
      setAutomationProgress(null)
      setResetSettingsOpen(false)
      toast.success('已恢复默认设置并刷新运行时状态')
    } catch (error) {
      toast.error(error instanceof Error ? error.message : '恢复默认设置失败')
    }
  }

  const saveAutomation = async (patch?: { enabled?: boolean; headless?: boolean }) => {
    if (!automation) return
    setSaving(true)
    try {
      const next = await saveAutomationSettings(
        patch?.enabled ?? automation.settings.enabled,
        patch?.headless ?? automation.settings.headlessDefault,
      )
      setAutomation(next)
      toast.success('自动化设置已保存')
    } catch (error) {
      toast.error(error instanceof Error ? error.message : '保存失败')
    } finally {
      setSaving(false)
    }
  }

  const saveRuntime = async (source?: AutomationNodeSource) => {
    if (!automation) return
    setSaving(true)
    try {
      const next = await saveAutomationRuntimeSettings(source || automation.settings.nodeSource, nodePath)
      setAutomation(next)
      toast.success('运行时设置已保存')
    } catch (error) {
      toast.error(error instanceof Error ? error.message : '保存失败')
    } finally {
      setSaving(false)
    }
  }

  const saveTypeScriptBuild = async (allowTypeScriptBuild: boolean) => {
    if (!automation) return
    setSaving(true)
    try {
      const next = await saveAutomationScriptPackageSettings(allowTypeScriptBuild)
      setAutomation(next)
      toast.success(allowTypeScriptBuild ? 'TypeScript 导入构建已开启' : 'TypeScript 导入构建已关闭')
    } catch (error) {
      toast.error(error instanceof Error ? error.message : '脚本包设置保存失败')
    } finally {
      setSaving(false)
    }
  }

  const installRuntime = async () => {
    setAction('runtime')
    setAutomationProgress({ phase: 'starting', progress: 0, message: '准备安装自动化运行时…' })
    try {
      setAutomation(await installAutomationRuntime())
      toast.success('自动化运行时安装完成')
    } catch (error) {
      toast.error(error instanceof Error ? error.message : '安装失败')
    } finally {
      setAction('none')
    }
  }

  const probe = async () => {
    try {
      const result = await automationProbeSystemNode(nodePath)
      setNodeProbe(result)
      result.ok ? toast.success(`检测到 Node ${result.version}`) : toast.warning('未检测到可用系统 Node')
    } catch (error) {
      toast.error(error instanceof Error ? error.message : '检测失败')
    }
  }

  const selfCheck = async () => {
    try {
      const result = await automationRuntimeSelfCheck()
      setRuntimeCheck(result)
      result.ok ? toast.success('运行时自检通过') : toast.warning('运行时自检未通过')
    } catch (error) {
      toast.error(error instanceof Error ? error.message : '自检失败')
    }
  }

  const saveBrowserRuntime = async (next: BrowserSettings, message = '浏览器诊断与指纹默认设置已保存，新启动实例生效') => {
    setSaving(true)
    try {
      const normalized: BrowserSettings = {
        ...next,
        diagnosticsMode: normalizeDiagnosticsMode(next.diagnosticsMode),
      }
      await saveBrowserSettings(normalized)
      setBrowserSettings(normalized)
      toast.success(message)
    } catch (error) {
      toast.error(error instanceof Error ? error.message : '浏览器设置保存失败')
    } finally {
      setSaving(false)
    }
  }

  const saveLaunch = async () => {
    if (!launch) return
    setSaving(true)
    try {
      setLaunch(await saveLaunchServerSettings(launch.preferredPort))
      toast.success('Launch API 端口已保存')
    } catch (error) {
      toast.error(error instanceof Error ? error.message : '保存失败')
    } finally {
      setSaving(false)
    }
  }

  if (loading || !settings || !automation || !launch) {
    return <div className="bp-content"><div className="bp-empty"><strong>正在加载设置</strong></div></div>
  }

  return (
    <div className="bp-content">
      <section className="bp-hero">
        <div>
          <h1>系统设置</h1>
          <p>管理 8 套暖冷配色工坊、自动化运行时、备份入口与高级运行参数。</p>
        </div>
        <div className="bp-kpi-strip">
          <div className="bp-kpi-pill"><span>当前主题</span><strong>{themeConfigs.find((item) => item.id === theme)?.name || theme}</strong></div>
          <div className={`bp-kpi-pill${automation.settings.enabled ? ' sage' : ''}`}><span>自动化</span><strong>{automation.settings.enabled ? '开启' : '关闭'}</strong></div>
          <div className="bp-kpi-pill"><span>运行时</span><strong>{automation.status.ready ? '已就绪' : automation.status.installed ? '已安装' : '未安装'}</strong></div>
          <div className="bp-kpi-pill"><span>Launch API</span><strong>{launch.ready ? `:${launch.port}` : '未就绪'}</strong></div>
        </div>
      </section>
      <div className="bp-tabs" role="tablist">
        {([['general', '通用与外观'], ['automation', '自动化与 API'], ['backup', '备份与系统'], ['advanced', '高级参数']] as [Tab, string][]).map(([value, label]) => (
          <button type="button" className={tab === value ? 'active' : ''} key={value} onClick={() => setTab(value)}>{label}</button>
        ))}
      </div>

      {tab === 'general' ? (
        <section className="bp-surface fish-module-section fish-form-grid">
          <div className="bp-surface fish-module-section-head">
            <div><strong>应用与外观</strong><span>保存在本地应用设置中。</span></div>
            <button className="bp-btn primary" disabled={saving} onClick={() => void saveGeneral()}><FloppyDisk size={15} weight="duotone" />{saving ? '保存中' : '保存'}</button>
          </div>
          <div className="fish-form-grid two">
            <label className="fish-field"><span>应用名称</span><input className="fish-input" value={settings.appName} onChange={(event) => setSettings({ ...settings, appName: event.target.value })} /></label>
            <label className="fish-field"><span>语言</span><select className="fish-select" value={settings.language} onChange={(event) => setSettings({ ...settings, language: event.target.value })}><option value="zh-CN">简体中文</option><option value="en-US">English</option></select></label>
          </div>
          <label className="fish-field"><span>应用描述</span><textarea className="fish-textarea compact" rows={3} value={settings.appDescription} onChange={(event) => setSettings({ ...settings, appDescription: event.target.value })} /></label>
          <div className="fish-field" style={{ gap: 12 }}>
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 10 }}>
              <span style={{ fontSize: 13.5, fontWeight: 640, color: 'var(--text)' }}>主题与配色工坊（8 套暖冷主题）</span>
              <span className="bp-pill accent">{themeConfigs.find((item) => item.id === theme)?.name}</span>
            </div>

            <div style={{ display: 'grid', gap: 14 }}>
              <div>
                <div style={{ fontSize: 11.5, fontWeight: 650, color: 'var(--muted)', marginBottom: 8 }}>暖色系 · Warm Palettes</div>
                <div className="bp-pal-grid">
                  {themeConfigs.filter((item) => item.family === 'warm').map((item) => (
                    <button
                      type="button"
                      key={item.id}
                      className={`bp-pal-card${theme === item.id ? ' active' : ''}`}
                      onClick={() => {
                        setTheme(item.id as ThemeType)
                        setSettings((prev) => (prev ? { ...prev, theme: item.id as ThemeType } : prev))
                      }}
                    >
                      <div className="bp-pal-preview" style={{ background: item.swatches[0] }}>
                        <span
                          style={{
                            fontSize: 10.5,
                            fontWeight: 650,
                            padding: '2px 7px',
                            borderRadius: 999,
                            background: item.swatches[1],
                            color: item.mode === 'dark' ? '#f4efe9' : '#221f1d',
                            border: '1px solid rgba(128,128,128,.22)',
                          }}
                        >
                          {item.mode === 'dark' ? '深色' : '浅色'}
                        </span>
                        <div className="bp-pal-chips">
                          {item.swatches.map((color, idx) => (
                            <span key={`${item.id}-${idx}`} style={{ background: color }} />
                          ))}
                        </div>
                      </div>
                      <div style={{ display: 'grid', gap: 2 }}>
                        <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 6 }}>
                          <strong style={{ fontSize: 13, color: 'var(--text)' }}>{item.name}</strong>
                          <small className="mono" style={{ fontSize: 10.5, color: 'var(--muted)' }}>{item.enName}</small>
                        </div>
                        <span style={{ fontSize: 11.5, color: 'var(--text-2)', lineHeight: 1.45 }}>{item.description}</span>
                      </div>
                    </button>
                  ))}
                </div>
              </div>

              <div>
                <div style={{ fontSize: 11.5, fontWeight: 650, color: 'var(--muted)', marginBottom: 8 }}>冷色系 · Cool Palettes</div>
                <div className="bp-pal-grid">
                  {themeConfigs.filter((item) => item.family === 'cool').map((item) => (
                    <button
                      type="button"
                      key={item.id}
                      className={`bp-pal-card${theme === item.id ? ' active' : ''}`}
                      onClick={() => {
                        setTheme(item.id as ThemeType)
                        setSettings((prev) => (prev ? { ...prev, theme: item.id as ThemeType } : prev))
                      }}
                    >
                      <div className="bp-pal-preview" style={{ background: item.swatches[0] }}>
                        <span
                          style={{
                            fontSize: 10.5,
                            fontWeight: 650,
                            padding: '2px 7px',
                            borderRadius: 999,
                            background: item.swatches[1],
                            color: item.mode === 'dark' ? '#eef2f8' : '#18202c',
                            border: '1px solid rgba(128,128,128,.22)',
                          }}
                        >
                          {item.mode === 'dark' ? '深色' : '浅色'}
                        </span>
                        <div className="bp-pal-chips">
                          {item.swatches.map((color, idx) => (
                            <span key={`${item.id}-${idx}`} style={{ background: color }} />
                          ))}
                        </div>
                      </div>
                      <div style={{ display: 'grid', gap: 2 }}>
                        <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 6 }}>
                          <strong style={{ fontSize: 13, color: 'var(--text)' }}>{item.name}</strong>
                          <small className="mono" style={{ fontSize: 10.5, color: 'var(--muted)' }}>{item.enName}</small>
                        </div>
                        <span style={{ fontSize: 11.5, color: 'var(--text-2)', lineHeight: 1.45 }}>{item.description}</span>
                      </div>
                    </button>
                  ))}
                </div>
              </div>
            </div>
          </div>
          <div className="fish-setting-row">
            <div>
              <strong>点击关闭按钮时</strong>
              <span>控制点击窗口关闭按钮的行为；若之前在退出弹窗勾选了「不再提醒」，可在此随时修改或改回每次询问。</span>
            </div>
            <select
              className="fish-select"
              style={{ width: 240, flexShrink: 0 }}
              aria-label="点击关闭按钮时的行为"
              value={closeBehavior}
              onChange={(event) => {
                const next = event.target.value as CloseBehaviorPreference
                setCloseBehavior(next)
                setCloseBehaviorPreference(next)
                const label = CLOSE_BEHAVIOR_OPTIONS.find((item) => item.value === next)?.label || next
                toast.success(`关闭行为已更新为：${label}`)
              }}
            >
              {CLOSE_BEHAVIOR_OPTIONS.map((option) => (
                <option key={option.value} value={option.value}>
                  {option.label}
                </option>
              ))}
            </select>
          </div>
          <div className="fish-setting-row"><div><strong>通知</strong><span>显示应用通知与异常提醒。</span></div><FishSwitch checked={settings.enableNotifications} onChange={(value) => setSettings({ ...settings, enableNotifications: value })} /></div>
          <div className="fish-setting-row"><div><strong>自动保存</strong><span>允许编辑页周期性保存草稿。</span></div><FishSwitch checked={settings.enableAutoSave} onChange={(value) => setSettings({ ...settings, enableAutoSave: value })} /></div>
          {settings.enableAutoSave ? <label className="fish-field"><span>自动保存间隔（秒）</span><input className="fish-input" type="number" min={5} value={settings.autoSaveInterval} onChange={(event) => setSettings({ ...settings, autoSaveInterval: Number(event.target.value) || 30 })} /></label> : null}
          <button className="bp-btn" onClick={() => setResetSettingsOpen(true)}>恢复默认设置</button>
        </section>
      ) : null}

      {tab === 'automation' ? (
        <section className="bp-surface fish-module-section fish-form-grid">
          <div className="fish-setting-row"><div><strong>启用自动化</strong><span>允许 Playwright CDP / Launch API 脚本运行。</span></div><FishSwitch checked={automation.settings.enabled} onChange={(value) => void saveAutomation({ enabled: value })} /></div>
          <div className="fish-setting-row"><div><strong>默认无头模式</strong><span>脚本未单独声明时使用 headless。</span></div><FishSwitch checked={automation.settings.headlessDefault} onChange={(value) => void saveAutomation({ headless: value })} /></div>
          <div className="fish-form-grid two">
            <label className="fish-field"><span>Node 来源</span><select className="fish-select" value={automation.settings.nodeSource} onChange={(event) => setAutomation({ ...automation, settings: { ...automation.settings, nodeSource: event.target.value } })}><option value="auto">自动</option><option value="system">系统 Node</option><option value="bundled">内置 Node</option></select></label>
            <label className="fish-field"><span>系统 Node 路径</span><input className="fish-input" value={nodePath} onChange={(event) => setNodePath(event.target.value)} placeholder="node.exe 或目录" /></label>
          </div>
          <div className="fish-setting-row"><div><strong>允许 TypeScript 构建</strong><span>导入脚本包时允许 TS 编译。</span></div><FishSwitch checked={automation.settings.allowTypeScriptBuild} onChange={(value) => void saveTypeScriptBuild(value)} /></div>
          <div className="fish-inline-actions">
            <button className="bp-btn primary" disabled={saving} onClick={() => void saveRuntime(automation.settings.nodeSource as AutomationNodeSource)}><FloppyDisk size={15} weight="duotone" />保存运行时设置</button>
            <button className="bp-btn" onClick={() => void probe()}><ArrowsClockwise size={15} weight="regular" />检测系统 Node</button>
            <button className="bp-btn" onClick={() => void selfCheck()}><ShieldCheck size={15} weight="duotone" />运行时自检</button>
            <button className="bp-btn" disabled={action === 'runtime'} onClick={() => void installRuntime()}><DownloadSimple size={15} weight="duotone" />{action === 'runtime' ? '安装中' : '安装运行时'}</button>
          </div>
          {nodeProbe ? <div className={`fish-inline-note${nodeProbe.ok ? ' success' : ' danger'}`}>{nodeProbe.ok ? `${nodeProbe.path} · ${nodeProbe.version}` : '系统 Node 不可用'}</div> : null}
          {runtimeCheck ? <div className={`fish-inline-note${runtimeCheck.ok ? ' success' : ' danger'}`}>{runtimeCheck.ok ? `Node ${runtimeCheck.nodeVersion} · Playwright ${runtimeCheck.playwrightVersion}` : '自动化运行时自检未通过'}</div> : null}
          {automationProgress ? <Progress progress={automationProgress.progress} message={automationProgress.message} /> : null}
          <div className="bp-surface fish-module-section">
            <div className="bp-surface fish-module-section-head"><div><strong>Launch API</strong><span>{launch.baseUrl}</span></div></div>
            <div className="fish-form-grid two">
              <label className="fish-field"><span>Host</span><input className="fish-input" readOnly value={launch.host} /></label>
              <label className="fish-field"><span>首选端口</span><input className="fish-input" type="number" min={1} max={65535} value={launch.preferredPort} onChange={(event) => setLaunch({ ...launch, preferredPort: Number(event.target.value) || 19876 })} /></label>
            </div>
            <button className="bp-btn" disabled={saving} onClick={() => void saveLaunch()}>保存端口</button>
            <div className="fish-setting-row">
              <div><strong>MCP Server</strong><span>{launch.mcp.enabled ? `${launch.mcp.toolCount} 个工具 · 复用 Launch API 鉴权` : '未启用'}</span></div>
              <span className="fish-inline-note success">{launch.mcp.path || '/mcp'}</span>
            </div>
            <label className="fish-field"><span>MCP URL</span><input className="fish-input" readOnly value={launch.mcp.url} /></label>
          </div>
        </section>
      ) : null}

      {tab === 'backup' ? (
        <section className="bp-surface fish-module-section fish-form-grid">
          <div className="bp-surface fish-module-section-head">
            <div><strong>备份与恢复</strong><span>最新上游已经提供独立备份中心，统一管理本地、OpenList、S3、定时备份、恢复历史和冲突处理。</span></div>
          </div>
          <div className="fish-setting-row">
            <div><strong>打开备份中心</strong><span>避免在设置页维护第二套备份状态和导入流程。</span></div>
            <button className="bp-btn primary" type="button" onClick={() => navigate('/system/backup')}>进入备份中心</button>
          </div>
        </section>
      ) : null}

      {tab === 'advanced' ? (
        <>
          <section className="bp-surface fish-module-section fish-form-grid">
            <div className="bp-surface fish-module-section-head">
              <div><strong>浏览器诊断与指纹噪声</strong><span>保存在 config.yaml 中，修改后对新启动的浏览器实例生效，不会中断运行中的实例。</span></div>
            </div>
            {browserSettings ? (
              <>
                <div className="fish-setting-row">
                  <div>
                    <strong>常驻 CDP 诊断模式</strong>
                    <span>轻量模式仅监控页面目标，避免高频短命 Worker 产生大量 CDP 附加与超时开销。</span>
                  </div>
                  <select
                    className="fish-select"
                    style={{ width: 260, flexShrink: 0 }}
                    aria-label="常驻 CDP 诊断模式"
                    disabled={saving}
                    value={normalizeDiagnosticsMode(browserSettings.diagnosticsMode)}
                    onChange={(event) => {
                      const mode = normalizeDiagnosticsMode(event.target.value)
                      void saveBrowserRuntime({ ...browserSettings, diagnosticsMode: mode }, 'CDP 诊断模式已保存，新启动实例生效')
                    }}
                  >
                    {DIAGNOSTICS_MODE_OPTIONS.map((option) => (
                      <option key={option.value} value={option.value}>{option.label}</option>
                    ))}
                  </select>
                </div>
                <div className="fish-setting-row">
                  <div>
                    <strong>全局默认 Canvas 噪声</strong>
                    <span>控制默认指纹参数中的 Canvas ImageData 噪声；关闭后写入显式禁用，单实例可在指纹编辑页单独覆盖。</span>
                  </div>
                  <FishSwitch
                    checked={readNoiseFlagEnabled(browserSettings.defaultFingerprintArgs, CANVAS_NOISE_FLAGS)}
                    label="全局默认 Canvas 噪声"
                    onChange={(checked) => {
                      if (saving) return
                      const defaultFingerprintArgs = updateNoiseFlagArgs(browserSettings.defaultFingerprintArgs, CANVAS_NOISE_FLAGS, checked)
                      void saveBrowserRuntime(
                        { ...browserSettings, defaultFingerprintArgs },
                        checked ? '已开启全局默认 Canvas 噪声（新启动实例生效）' : '已关闭全局默认 Canvas 噪声（新启动实例生效）',
                      )
                    }}
                  />
                </div>
                <div className="fish-setting-row">
                  <div>
                    <strong>全局默认 ClientRects 噪声</strong>
                    <span>控制默认指纹参数中的 ClientRects 噪声；排查重度页面渲染卡顿时可先关闭对照，单实例可单独覆盖。</span>
                  </div>
                  <FishSwitch
                    checked={readNoiseFlagEnabled(browserSettings.defaultFingerprintArgs, CLIENT_RECTS_NOISE_FLAGS)}
                    label="全局默认 ClientRects 噪声"
                    onChange={(checked) => {
                      if (saving) return
                      const defaultFingerprintArgs = updateNoiseFlagArgs(browserSettings.defaultFingerprintArgs, CLIENT_RECTS_NOISE_FLAGS, checked)
                      void saveBrowserRuntime(
                        { ...browserSettings, defaultFingerprintArgs },
                        checked ? '已开启全局默认 ClientRects 噪声（新启动实例生效）' : '已关闭全局默认 ClientRects 噪声（新启动实例生效）',
                      )
                    }}
                  />
                </div>
              </>
            ) : null}
          </section>

          <section className="bp-surface fish-module-section fish-form-grid">
            <div className="bp-surface fish-module-section-head">
              <div><strong>高级运行参数</strong><span>这些设置主要影响应用自身资源与日志策略。</span></div>
              <button className="bp-btn primary" disabled={saving} onClick={() => void saveGeneral()}><FloppyDisk size={15} weight="duotone" />保存</button>
            </div>
            <div className="fish-form-grid two">
              <label className="fish-field"><span>最大上传 MB</span><input className="fish-input" type="number" min={1} value={settings.maxUploadSize} onChange={(event) => setSettings({ ...settings, maxUploadSize: Number(event.target.value) || 10 })} /></label>
              <label className="fish-field"><span>Session Timeout 分钟</span><input className="fish-input" type="number" min={1} value={settings.sessionTimeout} onChange={(event) => setSettings({ ...settings, sessionTimeout: Number(event.target.value) || 30 })} /></label>
              <label className="fish-field"><span>日志级别</span><select className="fish-select" value={settings.logLevel} onChange={(event) => setSettings({ ...settings, logLevel: event.target.value as AppSettings['logLevel'] })}><option value="debug">debug</option><option value="info">info</option><option value="warn">warn</option><option value="error">error</option></select></label>
              <label className="fish-field"><span>最大内存 MB</span><input className="fish-input" type="number" min={128} value={settings.maxMemoryMB} onChange={(event) => setSettings({ ...settings, maxMemoryMB: Number(event.target.value) || 1024 })} /></label>
              <label className="fish-field"><span>GC Percent</span><input className="fish-input" type="number" min={10} value={settings.gcPercent} onChange={(event) => setSettings({ ...settings, gcPercent: Number(event.target.value) || 100 })} /></label>
            </div>
            <div className="fish-setting-row"><div><strong>缓存</strong><span>启用应用级缓存。</span></div><FishSwitch checked={settings.cacheEnabled} onChange={(value) => setSettings({ ...settings, cacheEnabled: value })} /></div>
          </section>
        </>
      ) : null}

      <FishConfirm
        open={resetSettingsOpen}
        title="恢复默认设置"
        content="将恢复通用设置，并重置自动化、备份渠道/本地凭据和 Launch Server；不会删除浏览器实例、代理或内核数据。"
        confirmText="恢复默认"
        danger
        onClose={() => setResetSettingsOpen(false)}
        onConfirm={() => void resetGeneral()}
      />
    </div>
  )
}

function Progress({ progress, message }: { progress: number; message: string }) {
  const normalized = Math.max(0, Math.min(100, progress))
  return <div className="fish-progress-card"><div><strong>{message}</strong><span>{normalized}%</span></div><div className="fish-progress-line"><span style={{ width: `${normalized}%` }} /></div></div>
}
