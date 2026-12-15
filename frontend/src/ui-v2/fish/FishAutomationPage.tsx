import { useMemo, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import {
  ArrowsClockwise,
  CheckSquare,
  Clock,
  DotsThree,
  DownloadSimple,
  MagnifyingGlass,
  Play,
  Plus,
  Robot,
  UploadSimple,
} from './AppIcons'
import { toast } from '../../shared/components'
import {
  createAutomationScriptDraft,
  getAutomationScriptStatusLabel,
  getAutomationScriptTypeLabel,
  type AutomationScriptRecord,
  type AutomationScriptType,
} from '../../modules/browser/automationScripts'
import {
  exportAutomationScriptsBatchZip,
  importAutomationScriptFromGit,
  importAutomationScriptFromLocalDirectory,
  importAutomationScriptFromLocalFile,
  runAutomationScript,
  saveAutomationScript,
} from '../../modules/browser/automationScriptApi'
import { useAutomationPageData } from '../../modules/browser/pages/useAutomationPageData'
import { FishAutomationHistoryModal, FishAutomationImportModal, FishAutomationRunModal } from './FishAutomationModals'
import './fish-modules.css'

export function FishAutomationPage() {
  const nav = useNavigate()
  const { scripts, setScripts, profiles, loading, refreshing, handleRefresh } = useAutomationPageData()
  const [keyword, setKeyword] = useState('')
  const [selection, setSelection] = useState(false)
  const [selected, setSelected] = useState<Set<string>>(new Set())
  const [createOpen, setCreateOpen] = useState(false)
  const [createType, setCreateType] = useState<AutomationScriptType>('playwright-cdp')
  const [createName, setCreateName] = useState('')
  const [importOpen, setImportOpen] = useState(false)
  const [runScript, setRunScript] = useState<AutomationScriptRecord | null>(null)
  const [historyOpen, setHistoryOpen] = useState(false)
  const [menuId, setMenuId] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const filtered = useMemo(() => {
    const q = keyword.trim().toLowerCase()
    return scripts.filter((s) => !q || `${s.name} ${s.id} ${s.description} ${s.tags.join(' ')}`.toLowerCase().includes(q))
  }, [scripts, keyword])
  const ready = scripts.filter((s) => s.status === 'ready').length
  const api = scripts.filter((s) => s.publicAPI.enabled).length

  const create = async () => {
    const draft = createAutomationScriptDraft(createType)
    draft.name = createName.trim() || draft.name
    setBusy(true)
    try {
      const saved = await saveAutomationScript(draft)
      setScripts((c) => [saved, ...c.filter((x) => x.id !== saved.id)])
      setCreateOpen(false)
      setCreateName('')
      nav(`/browser/automation/${saved.id}`)
    } catch (e) {
      toast.error(e instanceof Error ? e.message : '创建失败')
    } finally {
      setBusy(false)
    }
  }

  const merge = (incoming: AutomationScriptRecord) =>
    setScripts((c) => [incoming, ...c.filter((x) => x.id !== incoming.id)])

  const importLocal = async (mode: 'file' | 'directory') => {
    setBusy(true)
    try {
      const item = mode === 'file' ? await importAutomationScriptFromLocalFile() : await importAutomationScriptFromLocalDirectory()
      merge(item)
      toast.success(`已导入：${item.name}`)
      setImportOpen(false)
    } catch (e) {
      toast.error(e instanceof Error ? e.message : '导入失败')
    } finally {
      setBusy(false)
    }
  }

  const importGit = async (url: string, ref: string, path: string) => {
    setBusy(true)
    try {
      const item = await importAutomationScriptFromGit(url, ref, path)
      merge(item)
      toast.success(`已导入：${item.name}`)
      setImportOpen(false)
    } catch (e) {
      toast.error(e instanceof Error ? e.message : 'Git 导入失败')
    } finally {
      setBusy(false)
    }
  }

  const exportBatch = async () => {
    if (!selected.size) return
    setBusy(true)
    try {
      const result = await exportAutomationScriptsBatchZip(Array.from(selected))
      if (!result.cancelled) toast.success(result.message || '脚本已导出')
    } catch (e) {
      toast.error(e instanceof Error ? e.message : '导出失败')
    } finally {
      setBusy(false)
    }
  }

  const toggle = (id: string) =>
    setSelected((c) => {
      const n = new Set(c)
      n.has(id) ? n.delete(id) : n.add(id)
      return n
    })

  return (
    <div className="bp-content" onClick={() => setMenuId(null)}>
      <section className="bp-hero">
        <div>
          <h1>
            自动化任务
            <em>{filtered.length}</em>
          </h1>
          <p>管理 Playwright CDP 与 Launch API 脚本、目标环境调度与对外 Public API 暴露。</p>
        </div>
        <div className="bp-kpi-strip">
          <div className="bp-kpi-pill"><span>脚本总数</span><strong>{scripts.length}</strong></div>
          <div className="bp-kpi-pill sage"><span>可运行</span><strong>{ready}</strong></div>
          <div className="bp-kpi-pill"><span>Public API</span><strong>{api}</strong></div>
          <div className="bp-kpi-pill"><span>实例环境</span><strong>{profiles.length}</strong></div>
          <button className="bp-btn primary" type="button" onClick={() => setCreateOpen(true)}>
            <Plus size={14} weight="bold" />
            新建脚本
          </button>
        </div>
      </section>

      <div className="bp-filter-bar">
        <label className="bp-search">
          <MagnifyingGlass size={15} weight="regular" />
          <input value={keyword} onChange={(e) => setKeyword(e.target.value)} placeholder="搜索脚本名称、ID、描述或标签…" />
        </label>
        <button className="bp-btn" type="button" onClick={() => setImportOpen(true)}>
          <UploadSimple size={15} weight="duotone" />导入脚本
        </button>
        <button className="bp-btn" type="button" onClick={() => setHistoryOpen(true)}>
          <Clock size={15} weight="duotone" />运行历史
        </button>
        <button className="bp-icon-btn" type="button" title="刷新" disabled={refreshing} onClick={() => void handleRefresh()}>
          <ArrowsClockwise size={15} weight="regular" />
        </button>
        <span className="fish-spacer" />
        {selection ? (
          <>
            <span className="bp-pill accent">已选 {selected.size}</span>
            {selected.size ? (
              <button className="bp-btn sm" type="button" disabled={busy} onClick={() => void exportBatch()}>
                <DownloadSimple size={14} weight="duotone" />导出 ZIP
              </button>
            ) : null}
            <button className="bp-btn sm" type="button" onClick={() => { setSelection(false); setSelected(new Set()) }}>完成</button>
          </>
        ) : (
          <button className="bp-btn" type="button" onClick={() => setSelection(true)}>
            <CheckSquare size={15} weight="duotone" />批量导出
          </button>
        )}
      </div>

      {loading ? (
        <div className="bp-empty">
          <strong>正在读取自动化脚本</strong>
          <span>正在加载本地脚本仓库与运行历史…</span>
        </div>
      ) : filtered.length === 0 ? (
        <div className="bp-empty">
          <strong>没有匹配的自动化脚本</strong>
          <span>点击右上角「新建脚本」，或从本地文件、目录、Git 仓库导入脚本包。</span>
        </div>
      ) : (
        <div className="bp-deck">
          {filtered.map((script, idx) => {
            const tone = `t${(idx % 3) + 1}`
            const isSelected = selected.has(script.id)
            const statusPill = script.status === 'ready' ? 'sage' : script.status === 'disabled' ? 'danger' : ''
            return (
              <article
                key={script.id}
                className={`bp-id-card${isSelected ? ' selected' : ''}`}
                onClick={() => (selection ? toggle(script.id) : nav(`/browser/automation/${script.id}`))}
              >
                <div className="bp-id-top">
                  {selection ? (
                    <input
                      className="fish-check"
                      type="checkbox"
                      checked={isSelected}
                      onChange={() => toggle(script.id)}
                      onClick={(e) => e.stopPropagation()}
                    />
                  ) : null}
                  <div className={`bp-emblem ${tone}`}>
                    <Robot size={18} weight="duotone" />
                    <span className={`bp-emblem-dot${script.status === 'ready' ? ' running' : script.status === 'disabled' ? ' error' : ''}`} />
                  </div>
                  <div className="bp-id-title-wrap">
                    <div className="bp-id-title-row">
                      <strong title={script.name}>{script.name}</strong>
                      <span className={`bp-pill${statusPill ? ` ${statusPill}` : ''}`}>{getAutomationScriptStatusLabel(script.status)}</span>
                    </div>
                    <div className="bp-id-sub">
                      <span className="mono">{script.id}</span>
                    </div>
                  </div>
                </div>

                <div className="bp-spec">
                  <div className="bp-spec-r">
                    <span>执行模式</span>
                    <strong>{getAutomationScriptTypeLabel(script.type)}</strong>
                  </div>
                  <div className="bp-spec-r">
                    <span>说明</span>
                    <strong title={script.description}>{script.description || '无描述'}</strong>
                  </div>
                  <div className="bp-spec-r">
                    <span>Public API</span>
                    <strong>{script.publicAPI.enabled ? '已开启' : '未开启'}</strong>
                  </div>
                </div>

                <div className="bp-card-foot" onClick={(e) => e.stopPropagation()}>
                  {script.publicAPI.enabled ? <span className="bp-pill accent">Public API</span> : null}
                  {script.tags.slice(0, 2).map((t) => <span className="bp-code" key={t}>{t}</span>)}
                  <span className="fish-spacer" />
                  <button
                    className="bp-btn sm primary"
                    type="button"
                    disabled={script.status === 'disabled'}
                    onClick={() => setRunScript(script)}
                  >
                    <Play size={13} weight="fill" />运行
                  </button>
                  <button className="bp-btn sm" type="button" onClick={() => nav(`/browser/automation/${script.id}`)}>
                    编辑
                  </button>
                  <div className="bp-popover-wrap">
                    <button
                      className="bp-icon-btn sm"
                      type="button"
                      onClick={() => setMenuId(menuId === script.id ? null : script.id)}
                    >
                      <DotsThree size={17} weight="bold" />
                    </button>
                    {menuId === script.id ? (
                      <div className="bp-popover" style={{ minWidth: 150 }}>
                        <button className="bp-popover-btn" type="button" onClick={() => { nav(`/browser/automation/${script.id}?tab=api`); setMenuId(null) }}>
                          Public API 配置
                        </button>
                        <button className="bp-popover-btn" type="button" onClick={() => { nav(`/browser/automation/${script.id}?tab=debug`); setMenuId(null) }}>
                          调试与导出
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

      {createOpen ? (
        <div className="fish-modal-backdrop" onMouseDown={(e) => { if (e.currentTarget === e.target) setCreateOpen(false) }}>
          <div className="fish-modal">
            <div className="fish-modal-head"><strong>新建自动化脚本</strong></div>
            <div className="fish-modal-body">
              <div className="fish-form-grid">
                <label className="fish-field">
                  <span>脚本类型</span>
                  <select className="fish-select" value={createType} onChange={(e) => setCreateType(e.target.value as AutomationScriptType)}>
                    <option value="playwright-cdp">Playwright CDP</option>
                    <option value="launch-api">Launch API</option>
                  </select>
                </label>
                <label className="fish-field">
                  <span>名称</span>
                  <input className="fish-input" value={createName} onChange={(e) => setCreateName(e.target.value)} placeholder="留空使用默认名称" />
                </label>
              </div>
            </div>
            <div className="fish-modal-foot">
              <button className="fish-btn" type="button" onClick={() => setCreateOpen(false)}>取消</button>
              <button className="fish-btn primary" type="button" disabled={busy} onClick={() => void create()}>
                {busy ? '创建中' : '创建并编辑'}
              </button>
            </div>
          </div>
        </div>
      ) : null}

      <FishAutomationImportModal open={importOpen} busy={busy} onLocal={(m) => void importLocal(m)} onGit={(u, r, p) => void importGit(u, r, p)} onClose={() => setImportOpen(false)} />
      <FishAutomationRunModal
        script={runScript}
        onClose={() => setRunScript(null)}
        onRun={async (input) => {
          const result = await runAutomationScript(input)
          result.status === 'success' ? toast.success(result.summary || '执行完成') : toast.error(result.error || result.summary || '执行失败')
          return result
        }}
      />
      <FishAutomationHistoryModal open={historyOpen} onClose={() => setHistoryOpen(false)} />
    </div>
  )
}
