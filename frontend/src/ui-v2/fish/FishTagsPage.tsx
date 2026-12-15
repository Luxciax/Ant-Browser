import { useEffect, useMemo, useState } from 'react'
import { MagnifyingGlass, Plus, Tag, X } from './AppIcons'
import { toast } from '../../shared/components'
import type { BrowserProfile } from '../../modules/browser/types'
import { batchRemoveProfileTags, batchSetProfileTags, fetchBrowserProfiles, renameBrowserTag } from '../../modules/browser/api'
import './fish-modules.css'

export function FishTagsPage() {
  const [profiles, setProfiles] = useState<BrowserProfile[]>([])
  const [loading, setLoading] = useState(true)
  const [selectedTag, setSelectedTag] = useState<string | null>(null)
  const [selectedIds, setSelectedIds] = useState<Set<string>>(new Set())
  const [pendingTags, setPendingTags] = useState<string[]>([])
  const [newTag, setNewTag] = useState('')
  const [batchAdd, setBatchAdd] = useState('')
  const [batchRemove, setBatchRemove] = useState('')
  const [keyword, setKeyword] = useState('')
  const [saving, setSaving] = useState(false)
  const [renameTarget, setRenameTarget] = useState('')
  const [renameValue, setRenameValue] = useState('')

  const load = async () => {
    setLoading(true)
    try {
      const data = await fetchBrowserProfiles()
      setProfiles(data)
      const used = new Set<string>()
      data.forEach((p) => p.tags?.forEach((t) => used.add(t)))
      setPendingTags((current) => current.filter((t) => !used.has(t)))
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => { void load() }, [])
  useEffect(() => setSelectedIds(new Set()), [selectedTag])

  const allTags = useMemo(() => {
    const set = new Set<string>()
    profiles.forEach((p) => p.tags?.forEach((t) => set.add(t)))
    pendingTags.forEach((t) => set.add(t))
    return Array.from(set).sort()
  }, [profiles, pendingTags])

  const counts = useMemo(() => {
    const map: Record<string, number> = {}
    profiles.forEach((p) => p.tags?.forEach((t) => { map[t] = (map[t] || 0) + 1 }))
    return map
  }, [profiles])

  const shown = useMemo(
    () =>
      profiles.filter(
        (p) =>
          (selectedTag === null || p.tags?.includes(selectedTag)) &&
          (!keyword.trim() || `${p.profileName} ${p.profileId} ${(p.tags || []).join(' ')}`.toLowerCase().includes(keyword.trim().toLowerCase())),
      ),
    [profiles, selectedTag, keyword],
  )

  const toggle = (id: string) =>
    setSelectedIds((current) => {
      const next = new Set(current)
      next.has(id) ? next.delete(id) : next.add(id)
      return next
    })

  const create = () => {
    const t = newTag.trim()
    if (t && !allTags.includes(t)) {
      setPendingTags((c) => [...c, t])
      setSelectedTag(t)
    }
    setNewTag('')
  }

  const addTags = async () => {
    const tags = batchAdd.split(/[,，\s]+/).map((x) => x.trim()).filter(Boolean)
    if (!tags.length || !selectedIds.size) return
    setSaving(true)
    try {
      await batchSetProfileTags(Array.from(selectedIds), tags, false)
      toast.success(`已为 ${selectedIds.size} 个实例添加标签`)
      setBatchAdd('')
      await load()
    } catch (e) {
      toast.error(e instanceof Error ? e.message : '操作失败')
    } finally {
      setSaving(false)
    }
  }

  const removeTag = async () => {
    if (!batchRemove || !selectedIds.size) return
    setSaving(true)
    try {
      await batchRemoveProfileTags(Array.from(selectedIds), [batchRemove])
      toast.success(`已从 ${selectedIds.size} 个实例移除标签`)
      setBatchRemove('')
      await load()
    } catch (e) {
      toast.error(e instanceof Error ? e.message : '操作失败')
    } finally {
      setSaving(false)
    }
  }

  const rename = async () => {
    const next = renameValue.trim()
    if (!renameTarget || !next || next === renameTarget) {
      setRenameTarget('')
      return
    }
    if (allTags.includes(next)) {
      toast.error('标签名称已存在')
      return
    }
    setSaving(true)
    try {
      await renameBrowserTag(renameTarget, next)
      setPendingTags((c) => c.map((t) => (t === renameTarget ? next : t)))
      if (selectedTag === renameTarget) setSelectedTag(next)
      toast.success('标签重命名成功')
      setRenameTarget('')
      await load()
    } catch (e) {
      toast.error(e instanceof Error ? e.message : '重命名失败')
    } finally {
      setSaving(false)
    }
  }

  return (
    <div className="bp-content">
      <section className="bp-hero">
        <div>
          <h1>
            分组与标签
            <em>{allTags.length}</em>
          </h1>
          <p>按业务维度组织标签，支持右键重命名标签与多选实例批量打标 / 移标。</p>
        </div>
        <div className="bp-kpi-strip">
          <div className="bp-kpi-pill"><span>全部实例</span><strong>{profiles.length}</strong></div>
          <div className="bp-kpi-pill"><span>标签数</span><strong>{allTags.length}</strong></div>
          <div className="bp-kpi-pill"><span>当前筛选</span><strong>{shown.length}</strong></div>
          <div style={{ display: 'flex', gap: 6, alignItems: 'center' }}>
            <input
              className="fish-input"
              style={{ height: 34, width: 168, borderRadius: 10 }}
              value={newTag}
              onChange={(e) => setNewTag(e.target.value)}
              onKeyDown={(e) => { if (e.key === 'Enter') create() }}
              placeholder="输入新标签名…"
            />
            <button className="bp-btn primary" type="button" onClick={create}>
              <Plus size={14} weight="bold" />创建
            </button>
          </div>
        </div>
      </section>

      <div className="bp-split">
        <aside className="bp-side-card">
          <div className="bp-side-label">标签索引（右键重命名）</div>
          <button type="button" className={`bp-side-item${selectedTag === null ? ' active' : ''}`} onClick={() => setSelectedTag(null)}>
            <Tag size={16} weight={selectedTag === null ? 'duotone' : 'regular'} />
            <span>全部实例</span>
            <span className="bp-side-count">{profiles.length}</span>
          </button>
          {allTags.map((tag) => (
            <button
              type="button"
              key={tag}
              className={`bp-side-item${selectedTag === tag ? ' active' : ''}`}
              onClick={() => setSelectedTag(tag)}
              onContextMenu={(e) => { e.preventDefault(); setRenameTarget(tag); setRenameValue(tag) }}
            >
              <Tag size={16} weight={selectedTag === tag ? 'duotone' : 'regular'} />
              <span style={{ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>{tag}</span>
              <span className="bp-side-count">{counts[tag] || 0}</span>
            </button>
          ))}
          {renameTarget ? (
            <div className="bp-drawer-card" style={{ marginTop: 8 }}>
              <h4>重命名「{renameTarget}」</h4>
              <input
                className="fish-input"
                autoFocus
                value={renameValue}
                onChange={(e) => setRenameValue(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === 'Enter') void rename()
                  if (e.key === 'Escape') setRenameTarget('')
                }}
              />
              <div style={{ display: 'flex', gap: 6 }}>
                <button className="bp-btn sm primary" type="button" onClick={() => void rename()}>保存</button>
                <button className="bp-btn sm" type="button" onClick={() => setRenameTarget('')}>取消</button>
              </div>
            </div>
          ) : null}
        </aside>

        <div style={{ minWidth: 0, display: 'grid', gap: 14 }}>
          <div className="bp-filter-bar" style={{ marginBottom: 0 }}>
            <label className="bp-search">
              <MagnifyingGlass size={15} weight="regular" />
              <input value={keyword} onChange={(e) => setKeyword(e.target.value)} placeholder="搜索实例名称、ID 或标签…" />
            </label>
            <span className="fish-spacer" />
            {shown.length ? (
              <button
                className="bp-btn sm"
                type="button"
                onClick={() => setSelectedIds(new Set(selectedIds.size === shown.length ? [] : shown.map((p) => p.profileId)))}
              >
                {selectedIds.size === shown.length ? '取消全选' : '全选当前'}
              </button>
            ) : null}
          </div>

          {selectedIds.size ? (
            <div className="bp-banner" style={{ background: 'var(--surface)', borderColor: 'var(--accent)' }}>
              <span className="bp-pill accent">已选 {selectedIds.size} 个实例</span>
              <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap', flex: 1, alignItems: 'center' }}>
                <input
                  className="fish-input"
                  style={{ height: 32, maxWidth: 220 }}
                  value={batchAdd}
                  onChange={(e) => setBatchAdd(e.target.value)}
                  placeholder="添加标签（逗号分隔）"
                />
                <button className="bp-btn sm primary" type="button" disabled={saving || !batchAdd.trim()} onClick={() => void addTags()}>
                  <Plus size={14} />批量添加
                </button>
                <select className="fish-select" style={{ height: 32, maxWidth: 180 }} value={batchRemove} onChange={(e) => setBatchRemove(e.target.value)}>
                  <option value="">选择移除标签…</option>
                  {allTags.map((t) => <option key={t}>{t}</option>)}
                </select>
                <button className="bp-btn sm danger" type="button" disabled={saving || !batchRemove} onClick={() => void removeTag()}>
                  移除
                </button>
              </div>
              <button className="bp-icon-btn sm" type="button" onClick={() => setSelectedIds(new Set())}>
                <X size={14} />
              </button>
            </div>
          ) : null}

          {loading ? (
            <div className="bp-empty"><strong>正在读取实例</strong><span>加载实例与标签映射…</span></div>
          ) : shown.length === 0 ? (
            <div className="bp-empty"><strong>暂无匹配实例</strong><span>调整标签筛选或搜索条件后再试。</span></div>
          ) : (
            <section className="bp-surface">
              <div className="bp-surface-body no-pad">
                {shown.map((p) => (
                  <div className="bp-list-row" key={p.profileId} style={{ cursor: 'pointer' }} onClick={() => toggle(p.profileId)}>
                    <input
                      className="fish-check"
                      type="checkbox"
                      checked={selectedIds.has(p.profileId)}
                      onChange={() => toggle(p.profileId)}
                      onClick={(e) => e.stopPropagation()}
                    />
                    <div className="bp-list-main">
                      <strong>{p.profileName}</strong>
                      <small className="mono">{p.profileId}</small>
                    </div>
                    <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap', justifyContent: 'flex-end' }}>
                      {p.tags?.length
                        ? p.tags.map((t) => (
                            <span className={`bp-pill${t === selectedTag ? ' accent' : ''}`} key={t}>{t}</span>
                          ))
                        : <span className="bp-pill">无标签</span>}
                    </div>
                    <span className={`bp-pill${p.running ? ' sage' : ''}`}>{p.running ? '运行中' : '已停止'}</span>
                  </div>
                ))}
              </div>
            </section>
          )}
        </div>
      </div>
    </div>
  )
}
