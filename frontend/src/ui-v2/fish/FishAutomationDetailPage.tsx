import { useEffect, useState } from 'react'
import { useNavigate, useParams, useSearchParams } from 'react-router-dom'
import { ArrowLeft, ArrowsClockwise, DownloadSimple, FloppyDisk, FlowArrow, Play, Trash } from './AppIcons'
import { toast } from '../../shared/components'
import { useLaunchContext } from '../../modules/browser/hooks/useLaunchContext'
import {
  deleteAutomationScript,
  exportAutomationScriptDirectory,
  exportAutomationScriptTemplate,
  exportAutomationScriptZip,
  invokeAutomationScriptPublicApi,
  refreshAutomationScript,
  runAutomationScript,
  saveAutomationScript,
} from '../../modules/browser/automationScriptApi'
import {
  AUTOMATION_SCRIPT_STATUS_OPTIONS,
  AUTOMATION_SCRIPT_TARGET_MODE_OPTIONS,
  AUTOMATION_SCRIPT_TYPE_OPTIONS,
  getAutomationScriptStatusLabel,
  getAutomationScriptTypeLabel,
  type AutomationScriptPublicAPIConfig,
  type AutomationScriptStatus,
  type AutomationScriptTargetMode,
  type AutomationScriptType,
} from '../../modules/browser/automationScripts'
import {
  formatScriptSource,
  formatTargetModeLabel,
  parseSelectorTerms,
  validatePublicAPIConfig,
  validateTargetConfig,
} from '../../modules/browser/pages/automationScriptDetail/helpers'
import { useAutomationScriptDetailState } from '../../modules/browser/pages/automationScriptDetail/useAutomationScriptDetailState'
import { FishConfirm, FishSwitch } from './FishFormPrimitives'
import { FishAutomationRunModal } from './FishAutomationModals'
import './fish-modules.css'

type Tab = 'basic' | 'target' | 'script' | 'api' | 'debug'

export function FishAutomationDetailPage() {
  const { scriptId = '' } = useParams()
  const nav = useNavigate()
  const [searchParams, setSearchParams] = useSearchParams()
  const state = useAutomationScriptDetailState(scriptId)
  const { launchBaseUrl, apiAuth } = useLaunchContext()
  const [tab, setTabState] = useState<Tab>((searchParams.get('tab') as Tab) || 'basic')
  const [deleteOpen, setDeleteOpen] = useState(false)
  const [apiKey, setApiKey] = useState('')
  const [apiBody, setApiBody] = useState('')
  const [apiResult, setApiResult] = useState('')
  const [apiBusy, setApiBusy] = useState(false)

  const d = state.draft

  const setTab = (value: Tab) => {
    setTabState(value)
    const next = new URLSearchParams(searchParams)
    next.set('tab', value)
    setSearchParams(next, { replace: true })
  }

  useEffect(() => {
    const q = searchParams.get('tab') as Tab | null
    if (q && ['basic', 'target', 'script', 'api', 'debug'].includes(q)) setTabState(q)
  }, [searchParams])

  const updatePublic = (patch: Partial<AutomationScriptPublicAPIConfig>) => {
    if (d) state.updatePublicAPI({ ...d.publicAPI, ...patch })
  }

  const selectorText = d
    ? `${d.targetConfig.selector.code}\n${d.targetConfig.selector.profileId}\n${d.targetConfig.selector.profileName}`
    : ''

  const save = async () => {
    if (!d) return
    if (!d.name.trim()) { toast.error('请输入脚本名称'); return }
    if (!d.scriptText.trim()) { toast.error('脚本内容不能为空'); return }
    const targetError = validateTargetConfig(d.targetConfig)
    if (targetError) { toast.error(targetError); return }
    const apiError = validatePublicAPIConfig(d.publicAPI)
    if (apiError) { toast.error(apiError); return }
    state.setBusyAction('save')
    try {
      const saved = await saveAutomationScript({ ...d, updatedAt: new Date().toISOString() })
      state.setDraft(saved)
      state.setDirty(false)
      toast.success('脚本已保存')
    } catch (e) {
      toast.error(e instanceof Error ? e.message : '保存失败')
    } finally {
      state.setBusyAction('none')
    }
  }

  const del = async () => {
    if (!d) return
    state.setBusyAction('delete')
    try {
      await deleteAutomationScript(d.id)
      toast.success('脚本已删除')
      nav('/browser/automation')
    } catch (e) {
      toast.error(e instanceof Error ? e.message : '删除失败')
    } finally {
      state.setBusyAction('none')
    }
  }

  const refresh = async () => {
    if (!d) return
    if (state.dirty) { toast.warning('请先保存或放弃当前修改'); return }
    state.setBusyAction('refresh')
    try {
      const next = await refreshAutomationScript(d.id)
      state.setDraft(next)
      toast.success('已从来源刷新')
    } catch (e) {
      toast.error(e instanceof Error ? e.message : '刷新失败')
    } finally {
      state.setBusyAction('none')
    }
  }

  const exportOne = async (mode: 'json' | 'zip' | 'dir') => {
    if (!d) return
    state.setBusyAction('export')
    try {
      const result =
        mode === 'json'
          ? await exportAutomationScriptTemplate(d.id, d)
          : mode === 'zip'
            ? await exportAutomationScriptZip(d.id)
            : await exportAutomationScriptDirectory(d.id)
      if (!result.cancelled) toast.success(result.message || '已导出')
    } catch (e) {
      toast.error(e instanceof Error ? e.message : '导出失败')
    } finally {
      state.setBusyAction('none')
    }
  }

  const testApi = async () => {
    if (!d) return
    setApiBusy(true)
    try {
      const url = `${launchBaseUrl.replace(/\/$/, '')}${d.publicAPI.path}`
      const result = await invokeAutomationScriptPublicApi({
        url,
        method: d.publicAPI.method,
        bodyText: apiBody || d.publicAPI.requestBodyText,
        apiKey,
        authHeader: apiAuth.header || 'X-Ant-Api-Key',
        timeoutMs: d.publicAPI.timeoutMs,
      })
      setApiResult(`${result.status} ${result.statusText}\n${result.bodyText}`)
    } catch (e) {
      setApiResult(e instanceof Error ? e.message : '调用失败')
    } finally {
      setApiBusy(false)
    }
  }

  if (state.loading) {
    return (
      <div className="bp-content">
        <div className="bp-empty"><strong>正在加载脚本</strong><span>读取脚本定义与目标配置…</span></div>
      </div>
    )
  }

  if (!d || state.notFound) {
    return (
      <div className="bp-content">
        <div className="bp-empty">
          <strong>脚本不存在</strong>
          <span>该脚本可能已被删除，请返回自动化任务列表。</span>
          <button className="bp-btn" type="button" style={{ marginTop: 10 }} onClick={() => nav('/browser/automation')}>
            <ArrowLeft size={14} />返回自动化任务
          </button>
        </div>
      </div>
    )
  }

  const statusPill = d.status === 'ready' ? 'sage' : d.status === 'disabled' ? 'danger' : ''

  return (
    <div className="bp-content">
      <section className="bp-hero">
        <div>
          <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
            <h1>{d.name}</h1>
            <span className={`bp-pill${statusPill ? ` ${statusPill}` : ''}`}>{getAutomationScriptStatusLabel(d.status)}</span>
            <span className="bp-pill">{getAutomationScriptTypeLabel(d.type)}</span>
            {state.dirty ? <span className="bp-pill accent">未保存修改</span> : null}
          </div>
          <p>{d.description || formatScriptSource(d)}</p>
        </div>
        <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
          <button className="bp-btn" type="button" onClick={() => nav('/browser/automation')}>
            <ArrowLeft size={15} weight="regular" />返回
          </button>
          <button className="bp-btn" type="button" disabled={d.status === 'disabled'} onClick={() => state.setRunModalOpen(true)}>
            <Play size={14} weight="duotone" />运行
          </button>
          <button className="bp-btn primary" type="button" disabled={state.busyAction !== 'none'} onClick={() => void save()}>
            <FloppyDisk size={15} weight="duotone" />{state.busyAction === 'save' ? '保存中…' : '保存'}
          </button>
        </div>
      </section>

      <div className="bp-tabs" role="tablist">
        {([['basic', '基础信息'], ['target', '目标实例'], ['script', '脚本与参数'], ['api', 'Public API'], ['debug', '调试与导出']] as [Tab, string][]).map(([v, l]) => (
          <button type="button" className={tab === v ? 'active' : ''} key={v} onClick={() => setTab(v)}>{l}</button>
        ))}
      </div>

      {tab === 'basic' ? (
        <section className="bp-surface">
          <div className="bp-surface-head">
            <div className="bp-surface-head-title">
              <strong>基础信息</strong>
              <span>定义脚本名称、执行引擎、状态与入口文件。</span>
            </div>
          </div>
          <div className="bp-surface-body">
            <div className="fish-form-grid two">
              <label className="fish-field"><span>名称</span><input className="fish-input" value={d.name} onChange={(e) => state.updateDraft({ name: e.target.value })} /></label>
              <label className="fish-field">
                <span>脚本类型</span>
                <select className="fish-select" value={d.type} onChange={(e) => state.updateDraft({ type: e.target.value as AutomationScriptType })}>
                  {AUTOMATION_SCRIPT_TYPE_OPTIONS.map((o) => <option key={o.value} value={o.value}>{o.label}</option>)}
                </select>
              </label>
              <label className="fish-field">
                <span>状态</span>
                <select className="fish-select" value={d.status} onChange={(e) => state.updateDraft({ status: e.target.value as AutomationScriptStatus })}>
                  {AUTOMATION_SCRIPT_STATUS_OPTIONS.map((o) => <option key={o.value} value={o.value}>{o.label}</option>)}
                </select>
              </label>
              <label className="fish-field"><span>入口文件</span><input className="fish-input mono" value={d.entryFile} onChange={(e) => state.updateDraft({ entryFile: e.target.value })} /></label>
            </div>
            <label className="fish-field"><span>描述</span><textarea className="fish-textarea compact" rows={3} value={d.description} onChange={(e) => state.updateDraft({ description: e.target.value })} /></label>
            <label className="fish-field"><span>标签（逗号分隔）</span><input className="fish-input" value={d.tags.join(', ')} onChange={(e) => state.updateDraft({ tags: e.target.value.split(/[,，]/).map((x) => x.trim()).filter(Boolean) })} /></label>
            <label className="fish-field"><span>备注</span><textarea className="fish-textarea" rows={5} value={d.notes} onChange={(e) => state.updateDraft({ notes: e.target.value })} /></label>
            <div className="bp-banner">来源：{formatScriptSource(d)}</div>
          </div>
        </section>
      ) : null}

      {tab === 'target' ? (
        <section className="bp-surface">
          <div className="bp-surface-head">
            <div className="bp-surface-head-title">
              <strong>目标环境选择策略</strong>
              <span>{formatTargetModeLabel(d.targetConfig.mode)}</span>
            </div>
          </div>
          <div className="bp-surface-body">
            <label className="fish-field">
              <span>目标模式</span>
              <select className="fish-select" value={d.targetConfig.mode} onChange={(e) => state.updateTargetConfig({ mode: e.target.value as AutomationScriptTargetMode })}>
                {AUTOMATION_SCRIPT_TARGET_MODE_OPTIONS.map((o) => <option key={o.value} value={o.value}>{o.label}</option>)}
              </select>
            </label>
            {d.targetConfig.mode === 'manual' ? (
              <label className="fish-field">
                <span>运行时 Selector JSON</span>
                <textarea className="fish-textarea mono" rows={10} value={d.selectorText} onChange={(e) => state.updateDraft({ selectorText: e.target.value })} />
              </label>
            ) : (
              <>
                <div className="fish-form-grid two">
                  <label className="fish-field"><span>Launch Code</span><input className="fish-input mono" value={d.targetConfig.selector.code} onChange={(e) => state.updateTargetSelector('selector', { code: e.target.value })} /></label>
                  <label className="fish-field"><span>Profile ID</span><input className="fish-input mono" value={d.targetConfig.selector.profileId} onChange={(e) => state.updateTargetSelector('selector', { profileId: e.target.value })} /></label>
                  <label className="fish-field"><span>Profile Name</span><input className="fish-input" value={d.targetConfig.selector.profileName} onChange={(e) => state.updateTargetSelector('selector', { profileName: e.target.value })} /></label>
                  <label className="fish-field">
                    <span>分组</span>
                    <select className="fish-select" value={d.targetConfig.selector.groupId} onChange={(e) => state.updateTargetSelector('selector', { groupId: e.target.value })}>
                      <option value="">不限分组</option>
                      {state.groups.map((g) => <option key={g.groupId} value={g.groupId}>{g.groupName}</option>)}
                    </select>
                  </label>
                </div>
                <div className="fish-form-grid two">
                  <label className="fish-field"><span>Keywords（每行一个）</span><textarea className="fish-textarea compact" rows={4} value={d.targetConfig.selector.keywords.join('\n')} onChange={(e) => state.updateTargetSelector('selector', { keywords: parseSelectorTerms(e.target.value) })} /></label>
                  <label className="fish-field"><span>Tags（每行一个）</span><textarea className="fish-textarea compact" rows={4} value={d.targetConfig.selector.tags.join('\n')} onChange={(e) => state.updateTargetSelector('selector', { tags: parseSelectorTerms(e.target.value) })} /></label>
                </div>
                {d.targetConfig.mode === 'create' ? (
                  <label className="fish-field"><span>新实例名称模板</span><input className="fish-input" value={d.targetConfig.createNameTemplate} onChange={(e) => state.updateTargetConfig({ createNameTemplate: e.target.value })} /></label>
                ) : null}
              </>
            )}
            <div className="bp-banner">匹配提示：<span className="mono">{selectorText.replace(/\n+/g, ' · ') || '运行时传入'}</span></div>
          </div>
        </section>
      ) : null}

      {tab === 'script' ? (
        <section className="bp-surface">
          <div className="bp-surface-head">
            <div className="bp-surface-head-title">
              <strong>脚本代码与运行参数</strong>
              <span>编辑默认参数 JSON、Selector JSON 与脚本正文。</span>
            </div>
          </div>
          <div className="bp-surface-body">
            <div className="fish-form-grid two">
              <label className="fish-field"><span>参数 JSON</span><textarea className="fish-textarea fish-editor mono" rows={14} value={d.paramsText} onChange={(e) => state.updateDraft({ paramsText: e.target.value })} /></label>
              <label className="fish-field"><span>Selector JSON（手动模式）</span><textarea className="fish-textarea fish-editor mono" rows={14} value={d.selectorText} onChange={(e) => state.updateDraft({ selectorText: e.target.value })} /></label>
            </div>
            <label className="fish-field"><span>脚本正文</span><textarea className="fish-textarea fish-editor mono" rows={22} value={d.scriptText} onChange={(e) => state.updateDraft({ scriptText: e.target.value })} /></label>
          </div>
        </section>
      ) : null}

      {tab === 'api' ? (
        <div style={{ display: 'grid', gap: 14 }}>
          <section className="bp-surface">
            <div className="bp-surface-head">
              <div className="bp-surface-head-title">
                <strong>Public API 暴露配置</strong>
                <span>启用后脚本可通过 Launch API HTTP Hook 独立调用。</span>
              </div>
              <FishSwitch checked={d.publicAPI.enabled} onChange={(v) => updatePublic({ enabled: v })} />
            </div>
            <div className="bp-surface-body">
              <div className="fish-form-grid two">
                <label className="fish-field"><span>路径</span><input className="fish-input mono" value={d.publicAPI.path} onChange={(e) => updatePublic({ path: e.target.value })} /></label>
                <label className="fish-field"><span>超时 ms</span><input className="fish-input mono" type="number" value={d.publicAPI.timeoutMs} onChange={(e) => updatePublic({ timeoutMs: Number(e.target.value) || 300000 })} /></label>
                <label className="fish-field">
                  <span>请求模式</span>
                  <select className="fish-select" value={d.publicAPI.requestMode} onChange={(e) => updatePublic({ requestMode: e.target.value as AutomationScriptPublicAPIConfig['requestMode'] })}>
                    <option value="standard">Standard</option>
                    <option value="params-only">Params only</option>
                  </select>
                </label>
                <label className="fish-field">
                  <span>响应模式</span>
                  <select className="fish-select" value={d.publicAPI.responseMode} onChange={(e) => updatePublic({ responseMode: e.target.value as AutomationScriptPublicAPIConfig['responseMode'] })}>
                    <option value="envelope">Envelope</option>
                    <option value="result-only">Result only</option>
                  </select>
                </label>
              </div>
              <div className="fish-form-grid two">
                <label className="fish-field"><span>请求体模板</span><textarea className="fish-textarea mono" rows={8} value={d.publicAPI.requestBodyText} onChange={(e) => updatePublic({ requestBodyText: e.target.value })} /></label>
                <label className="fish-field"><span>响应体模板</span><textarea className="fish-textarea mono" rows={8} value={d.publicAPI.responseBodyText} onChange={(e) => updatePublic({ responseBodyText: e.target.value })} /></label>
              </div>
            </div>
          </section>

          <section className="bp-surface">
            <div className="bp-surface-head">
              <div className="bp-surface-head-title">
                <strong>在线接口调试</strong>
                <span className="mono">{launchBaseUrl}{d.publicAPI.path}</span>
              </div>
              <button className="bp-btn sm primary" type="button" disabled={apiBusy || !d.publicAPI.enabled} onClick={() => void testApi()}>
                {apiBusy ? '调用中…' : '发送请求'}
              </button>
            </div>
            <div className="bp-surface-body">
              <label className="fish-field"><span>API Key</span><input className="fish-input mono" value={apiKey} onChange={(e) => setApiKey(e.target.value)} placeholder={apiAuth.enabled ? '需要鉴权 Key' : '当前未启用鉴权'} /></label>
              <label className="fish-field"><span>请求 JSON</span><textarea className="fish-textarea mono" rows={7} value={apiBody} onChange={(e) => setApiBody(e.target.value)} placeholder={d.publicAPI.requestBodyText} /></label>
              {apiResult ? <pre className="bp-code-block">{apiResult}</pre> : null}
            </div>
          </section>
        </div>
      ) : null}

      {tab === 'debug' ? (
        <section className="bp-surface">
          <div className="bp-surface-head">
            <div className="bp-surface-head-title">
              <strong>来源管理、导出与元数据</strong>
              <span>{formatScriptSource(d)}</span>
            </div>
          </div>
          <div className="bp-surface-body">
            <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
              <button className="bp-btn" type="button" disabled={state.busyAction !== 'none'} onClick={() => void refresh()}><ArrowsClockwise size={15} weight="regular" />刷新来源</button>
              <button className="bp-btn" type="button" onClick={() => void exportOne('json')}><DownloadSimple size={15} weight="duotone" />导出 JSON</button>
              <button className="bp-btn" type="button" onClick={() => void exportOne('zip')}><DownloadSimple size={15} weight="duotone" />导出 ZIP</button>
              <button className="bp-btn" type="button" onClick={() => void exportOne('dir')}><DownloadSimple size={15} weight="duotone" />导出目录</button>
              <span className="fish-spacer" />
              <button className="bp-btn danger" type="button" onClick={() => setDeleteOpen(true)}><Trash size={15} weight="duotone" />删除脚本</button>
            </div>
            <div className="bp-kv-grid">
              <div className="bp-kv-tile">
                <span><FlowArrow size={13} weight="duotone" style={{ display: 'inline', marginRight: 4, verticalAlign: -2 }} />脚本 ID</span>
                <strong>{d.id}</strong>
              </div>
              <div className="bp-kv-tile">
                <span>最后更新时间</span>
                <strong>{d.updatedAt || '—'}</strong>
              </div>
            </div>
          </div>
        </section>
      ) : null}

      <FishAutomationRunModal script={state.runModalOpen ? d : null} onClose={() => state.setRunModalOpen(false)} onRun={(input) => runAutomationScript(input)} />
      <FishConfirm open={deleteOpen} title="删除自动化脚本" content={`确定删除“${d.name}”吗？此操作不可恢复。`} confirmText="删除" danger busy={state.busyAction === 'delete'} onClose={() => setDeleteOpen(false)} onConfirm={() => void del()} />
    </div>
  )
}
