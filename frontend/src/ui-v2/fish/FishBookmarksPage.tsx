import { useEffect, useMemo, useState, type DragEvent } from 'react'
import { ArrowClockwise, ArrowsClockwise, BookmarkSimple, DotsSixVertical, FloppyDisk, Plus, Trash } from './AppIcons'
import { toast } from '../../shared/components'
import type { BrowserBookmark } from '../../modules/browser/types'
import { fetchBookmarks, resetBookmarks, saveBookmarks, syncBookmarksToProfiles } from '../../modules/browser/api'
import { FishConfirm, FishSwitch } from './FishFormPrimitives'
import './fish-modules.css'

const protectedUrl = 'ant://fingerprint-check'
const isProtected = (item: BrowserBookmark) => item.url.trim().toLowerCase() === protectedUrl

export function FishBookmarksPage() {
  const [items, setItems] = useState<BrowserBookmark[]>([])
  const [saving, setSaving] = useState(false)
  const [syncing, setSyncing] = useState(false)
  const [resetOpen, setResetOpen] = useState(false)
  const [syncOpen, setSyncOpen] = useState(false)
  const [dragIndex, setDragIndex] = useState<number | null>(null)
  useEffect(() => { void fetchBookmarks().then(setItems) }, [])
  const protectedCount = useMemo(() => items.filter(isProtected).length, [items])
  const startCount = useMemo(() => items.filter((item) => item.openOnStart).length, [items])
  const regularCount = items.length - protectedCount
  const update = (index: number, patch: Partial<BrowserBookmark>) => setItems((current) => current.map((item, i) => i === index ? { ...item, ...patch } : item))
  const add = () => setItems((current) => [...current, { name: '', url: '', openOnStart: false }])
  const remove = (index: number) => { if (!isProtected(items[index])) setItems((current) => current.filter((_, i) => i !== index)) }
  const save = async () => {
    if (items.some((item) => !item.name.trim() || !item.url.trim())) { toast.error('存在空的名称或 URL，请填写完整后保存'); return }
    setSaving(true)
    try {
      await saveBookmarks(items)
      const result = await syncBookmarksToProfiles()
      const parts = ['书签已保存']
      if (result.synced) parts.push(`同步 ${result.synced} 个实例`)
      if (result.skipped) parts.push(`跳过运行中 ${result.skipped} 个`)
      if (result.failed) parts.push(`失败 ${result.failed} 个`)
      result.failed || result.skipped ? toast.warning(parts.join('，')) : toast.success(parts.join('，'))
    } finally { setSaving(false) }
  }
  const sync = async () => {
    setSyncing(true)
    try {
      const result = await syncBookmarksToProfiles()
      const text = [`同步 ${result.synced} 个实例`, result.skipped ? `跳过 ${result.skipped}` : '', result.failed ? `失败 ${result.failed}` : ''].filter(Boolean).join('，')
      result.failed || result.skipped ? toast.warning(text) : toast.success(text)
      setSyncOpen(false)
    } catch (error) { toast.error(error instanceof Error ? error.message : '同步失败') } finally { setSyncing(false) }
  }
  const reset = async () => { await resetBookmarks(); setItems(await fetchBookmarks()); setResetOpen(false); toast.success('已恢复默认书签') }
  const dragOver = (event: DragEvent, index: number) => {
    event.preventDefault()
    if (dragIndex === null || dragIndex === index || isProtected(items[dragIndex]) || isProtected(items[index])) return
    setItems((current) => { const next = [...current]; const [moved] = next.splice(dragIndex, 1); next.splice(index, 0, moved); return next })
    setDragIndex(index)
  }
  return (
    <div className="bp-content">
      <section className="bp-hero">
        <div>
          <h1>
            默认书签
            <em>{items.length}</em>
          </h1>
          <p>配置新实例默认注入的书签列表、拖拽排序与启动自动打开行为，并可增量同步至现有实例。</p>
        </div>
        <div className="bp-kpi-strip">
          <div className="bp-kpi-pill"><span>全部书签</span><strong>{items.length}</strong></div>
          <div className="bp-kpi-pill"><span>内置保护</span><strong>{protectedCount}</strong></div>
          <div className="bp-kpi-pill"><span>自定义</span><strong>{regularCount}</strong></div>
          <div className="bp-kpi-pill sage"><span>启动打开</span><strong>{startCount}</strong></div>
          <button className="bp-btn primary" type="button" disabled={saving} onClick={() => void save()}>
            <FloppyDisk size={15} weight="duotone" />{saving ? '保存中…' : '保存书签'}
          </button>
        </div>
      </section>

      <div className="bp-filter-bar">
        <button className="bp-btn" type="button" onClick={add}>
          <Plus size={14} weight="bold" />添加书签
        </button>
        <button className="bp-btn" type="button" onClick={() => setSyncOpen(true)}>
          <ArrowsClockwise size={15} weight="regular" />手动同步到已有实例
        </button>
        <span className="fish-spacer" />
        <button className="bp-btn" type="button" onClick={() => setResetOpen(true)}>
          <ArrowClockwise size={15} weight="regular" />恢复默认
        </button>
      </div>

      <section className="bp-surface">
        <div className="bp-surface-head">
          <div className="bp-surface-head-title">
            <strong>书签条目（支持拖拽排序）</strong>
            <span>内置指纹检测页受保护不可删除，自定义条目可自由增删改。</span>
          </div>
        </div>
        <div className="bp-surface-body no-pad">
          {items.length === 0 ? (
            <div style={{ padding: 32, textAlign: 'center', color: 'var(--muted)' }}>暂无书签条目</div>
          ) : (
            items.map((item, index) => {
              const locked = isProtected(item)
              return (
                <div
                  className="bp-bookmark-item"
                  key={`${item.url}-${index}`}
                  draggable={!locked}
                  onDragStart={() => !locked && setDragIndex(index)}
                  onDragOver={(event) => dragOver(event, index)}
                  onDragEnd={() => setDragIndex(null)}
                >
                  <span style={{ color: locked ? 'var(--line-strong)' : 'var(--muted)', cursor: locked ? 'default' : 'grab', display: 'grid', placeItems: 'center' }}>
                    <DotsSixVertical size={16} weight="bold" />
                  </span>
                  <input
                    className="fish-input"
                    value={item.name}
                    readOnly={locked}
                    onChange={(event) => update(index, { name: event.target.value })}
                    placeholder="书签名称"
                  />
                  <input
                    className="fish-input mono"
                    value={item.url}
                    readOnly={locked}
                    onChange={(event) => update(index, { url: event.target.value })}
                    placeholder="https://..."
                  />
                  <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                    <FishSwitch checked={Boolean(item.openOnStart)} onChange={(checked) => update(index, { openOnStart: checked })} />
                    <span className={`bp-pill${item.openOnStart ? ' sage' : ''}`}>启动打开</span>
                  </div>
                  <button
                    className="bp-icon-btn sm"
                    type="button"
                    disabled={locked}
                    title={locked ? '内置书签不可删除' : '删除书签'}
                    onClick={() => remove(index)}
                  >
                    {locked ? <BookmarkSimple size={15} weight="duotone" /> : <Trash size={15} weight="duotone" />}
                  </button>
                </div>
              )
            })
          )}
        </div>
      </section>

      <FishConfirm open={resetOpen} title="恢复默认书签" content="将清除当前所有自定义书签并恢复内置默认列表。" confirmText="恢复默认" danger onClose={() => setResetOpen(false)} onConfirm={() => void reset()} />
      <FishConfirm open={syncOpen} title="同步已有实例" content="只会增量追加缺失的默认书签，不删除、改名或移动用户已有书签；运行中的实例会跳过。" confirmText={syncing ? '同步中' : '开始同步'} busy={syncing} onClose={() => setSyncOpen(false)} onConfirm={() => void sync()} />
    </div>
  )
}
