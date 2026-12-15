import { useEffect, useMemo, useRef, useState } from 'react'
import { ArrowsClockwise, DownloadSimple, MagnifyingGlass, SlidersHorizontal, Trash } from './AppIcons'
import { FishSwitch } from './FishFormPrimitives'
import './fish-modules.css'
import { useAppLogs } from '../../modules/browser/hooks/useAppLogs'

const COVERAGE_LABELS: Record<string, string> = {
  cause: '根因状态',
  os: 'Windows 系统证据',
  kernel_output: '内核错误输出',
  timeline: '时间线覆盖',
  persistence: '故障包持久化',
  collection: '证据收集状态',
}
const LEVELS = ['ALL', 'DEBUG', 'INFO', 'WARN', 'ERROR']

export function FishLogsPage() {
  const [profile, setProfile] = useState('')
  const [run, setRun] = useState('')
  const [incidentID, setIncidentID] = useState('')
  const { logs, incidents, incident, loading, load, clear, error, status, exporting, exportMessage, exportDiagnostics } =
    useAppLogs(profile, run, incidentID)

  const [level, setLevel] = useState('ALL')
  const [component, setComponent] = useState('ALL')
  const [method, setMethod] = useState('ALL')
  const [quick, setQuick] = useState('ALL')
  const [keyword, setKeyword] = useState('')
  const [fieldKeyword, setFieldKeyword] = useState('')
  const [durationMin, setDurationMin] = useState('')
  const [timeFrom, setTimeFrom] = useState('')
  const [timeTo, setTimeTo] = useState('')
  const [autoScroll, setAutoScroll] = useState(false)
  const [filtersOpen, setFiltersOpen] = useState(false)

  const box = useRef<HTMLDivElement>(null)
  const initial = useRef(false)

  const filtered = useMemo(
    () =>
      logs.filter((entry) => {
        const fields = entry.fields || {}
        const m = String(fields.method || '')
        const duration = Number(fields.duration_ms || fields.durationMs || 0)
        const fieldText = JSON.stringify(fields).toLowerCase()
        const q = keyword.trim().toLowerCase()
        const fq = fieldKeyword.trim().toLowerCase()
        if (profile && String(fields.profile_id || '') !== profile) return false
        if (run && String(fields.run_id || '') !== run) return false
        if (level !== 'ALL' && entry.level !== level) return false
        if (component !== 'ALL' && entry.component !== component) return false
        if (method !== 'ALL' && m !== method) return false
        if (quick === 'ERRORS' && entry.level !== 'ERROR') return false
        if (quick === 'SLOW' && duration < 1000) return false
        if (quick === 'FRONTEND' && entry.component !== 'Frontend') return false
        if (quick === 'BACKEND' && entry.component === 'Frontend') return false
        if (durationMin && duration < Number(durationMin)) return false
        if (timeFrom && entry.time < timeFrom.replace('T', ' ')) return false
        if (timeTo && entry.time > timeTo.replace('T', ' ')) return false
        if (q && !`${entry.message} ${entry.component} ${m} ${fieldText}`.toLowerCase().includes(q)) return false
        if (fq && !fieldText.includes(fq)) return false
        return true
      }),
    [logs, profile, run, level, component, method, quick, keyword, fieldKeyword, durationMin, timeFrom, timeTo],
  )

  useEffect(() => {
    if (autoScroll && box.current) box.current.scrollTop = box.current.scrollHeight
  }, [filtered, autoScroll])

  useEffect(() => {
    if (!initial.current && !loading && logs.length && box.current) {
      initial.current = true
      box.current.scrollTop = box.current.scrollHeight
    }
  }, [loading, logs.length])

  const components = Array.from(new Set(logs.map((x) => x.component).filter(Boolean))).sort()
  const methods = Array.from(new Set(logs.map((x) => String(x.fields?.method || '')).filter(Boolean))).sort()
  const reset = () => {
    setLevel('ALL'); setComponent('ALL'); setMethod('ALL'); setQuick('ALL')
    setKeyword(''); setFieldKeyword(''); setDurationMin(''); setTimeFrom(''); setTimeTo('')
    setProfile(''); setRun(''); setIncidentID('')
  }

  const profiles = Array.from(new Set([...logs.map((x) => String(x.fields?.profile_id || '')), ...incidents.map((x) => x.profile_id)])).filter(Boolean).sort()
  const runs = Array.from(
    new Set([
      ...logs.filter((x) => !profile || x.fields?.profile_id === profile).map((x) => String(x.fields?.run_id || '')),
      ...incidents.filter((x) => !profile || x.profile_id === profile).map((x) => x.run_id),
    ]),
  )
    .filter(Boolean)
    .sort()
    .reverse()

  const errorCount = logs.filter((x) => x.level === 'ERROR').length
  const warnCount = logs.filter((x) => x.level === 'WARN').length

  return (
    <div className="bp-content">
      <section className="bp-hero">
        <div>
          <h1>
            运行日志
            <em>{filtered.length}</em>
          </h1>
          <p>排查实例启动、代理桥接、内核崩溃的原始事实记录与结构化故障诊断包。</p>
        </div>
        <div className="bp-kpi-strip">
          <div className="bp-kpi-pill"><span>日志总数</span><strong>{logs.length}</strong></div>
          <div className="bp-kpi-pill"><span>当前筛选</span><strong>{filtered.length}</strong></div>
          <div className={`bp-kpi-pill${errorCount ? ' danger' : ''}`}><span>ERROR</span><strong>{errorCount}</strong></div>
          <div className="bp-kpi-pill"><span>WARN</span><strong>{warnCount}</strong></div>
          <button className="bp-btn" type="button" disabled={loading} onClick={() => void load()}>
            <ArrowsClockwise size={15} weight="regular" />{loading ? '刷新中…' : '刷新'}
          </button>
        </div>
      </section>

      {error ? <div className="bp-banner danger" role="alert" style={{ marginBottom: 12 }}>{error}</div> : null}
      {status.error ? (
        <div className="bp-banner warn" role="alert" style={{ marginBottom: 12 }}>
          日志持久化不可用：{status.error}。当前内存日志仍可查看和导出。
        </div>
      ) : null}
      {exportMessage ? <div className="bp-banner sage" role="status" style={{ marginBottom: 12 }}>{exportMessage}</div> : null}

      <section className="bp-surface" style={{ marginBottom: 14 }}>
        <div className="bp-surface-head">
          <div className="bp-surface-head-title">
            <strong>故障与运行上下文筛选</strong>
            <span className="mono">
              日志文件：{status.path || '未启用'} · 队列丢弃：{status.dropped_noncritical || '0'} · 待写入：{status.queue_length || '0'}
            </span>
          </div>
          <span className="bp-pill">清空仅清内存，不删磁盘与故障包</span>
        </div>
        <div className="bp-surface-body">
          <div className="bp-grid-3">
            <label className="fish-field">
              <span>环境 ID</span>
              <select className="fish-select" value={profile} onChange={(e) => { setProfile(e.target.value); setRun(''); setIncidentID('') }}>
                <option value="">全部环境</option>
                {profiles.map((x) => <option key={x}>{x}</option>)}
              </select>
            </label>
            <label className="fish-field">
              <span>运行批次 / run_id</span>
              <select className="fish-select" value={run} onChange={(e) => { setRun(e.target.value); setIncidentID('') }}>
                <option value="">全部运行</option>
                {runs.map((x) => <option key={x}>{x}</option>)}
              </select>
            </label>
            <label className="fish-field">
              <span>故障记录（最多保留 20 次）</span>
              <select
                className="fish-select"
                value={incidentID}
                onChange={(e) => {
                  const found = incidents.find((x) => x.incident_id === e.target.value)
                  setIncidentID(e.target.value)
                  if (found) {
                    setProfile(found.profile_id)
                    setRun(found.run_id)
                  }
                }}
              >
                <option value="">查看运行日志</option>
                {incidents
                  .filter((x) => !profile || x.profile_id === profile)
                  .filter((x) => !run || x.run_id === run)
                  .slice()
                  .reverse()
                  .map((x) => (
                    <option value={x.incident_id} key={x.incident_id}>{x.occurred_at} · {x.event}</option>
                  ))}
              </select>
            </label>
          </div>

          {incident ? (
            <details className="bp-drawer-card" open>
              <summary style={{ cursor: 'pointer', fontWeight: 640, fontSize: 13 }}>
                故障事实与采集覆盖 · {incident.status === 'complete' ? '收集完成' : incident.status === 'interrupted' ? '采集中断（已保留部分证据）' : '收集中'}
              </summary>
              <div className="bp-kv-grid" style={{ marginTop: 10 }}>
                {Object.entries(incident.coverage || {}).map(([key, value]) => (
                  <div className="bp-kv-tile" key={key}>
                    <span>{COVERAGE_LABELS[key] || key}</span>
                    <strong>{String(value)}</strong>
                  </div>
                ))}
              </div>
              <details style={{ marginTop: 10 }}>
                <summary style={{ cursor: 'pointer', fontSize: 12, color: 'var(--text-2)' }}>查看进程、资源和系统证据 JSON</summary>
                <pre className="bp-code-block" style={{ marginTop: 8 }}>
                  {JSON.stringify({ facts: incident.facts, snapshot: incident.snapshot, resources: incident.resources, system_evidence: incident.system_evidence }, null, 2)}
                </pre>
              </details>
            </details>
          ) : null}
        </div>
      </section>

      <div className="bp-filter-bar">
        <label className="bp-search">
          <MagnifyingGlass size={15} weight="regular" />
          <input value={keyword} onChange={(e) => setKeyword(e.target.value)} placeholder="搜索日志消息、组件、方法名或 JSON 字段…" />
        </label>
        <button className={`bp-btn${filtersOpen ? ' soft' : ''}`} type="button" onClick={() => setFiltersOpen((v) => !v)}>
          <SlidersHorizontal size={15} weight={filtersOpen ? 'duotone' : 'regular'} />高级筛选
        </button>
        <span className="fish-spacer" />
        <div style={{ display: 'inline-flex', alignItems: 'center', gap: 8 }}>
          <span style={{ fontSize: 12, color: 'var(--text-2)' }}>自动滚动</span>
          <FishSwitch checked={autoScroll} onChange={setAutoScroll} />
        </div>
        <button className="bp-btn" type="button" disabled={exporting} onClick={() => void exportDiagnostics()}>
          <DownloadSimple size={15} weight="duotone" />
          {exporting ? '导出中…' : incidentID ? '导出选定故障' : '导出诊断包'}
        </button>
        <button className="bp-btn danger" type="button" onClick={() => void clear()}>
          <Trash size={15} weight="duotone" />清空
        </button>
      </div>

      {filtersOpen ? (
        <section className="bp-surface" style={{ marginBottom: 14 }}>
          <div className="bp-surface-body">
            <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
              {LEVELS.map((x) => (
                <button type="button" className={`bp-chip${level === x ? ' active' : ''}`} key={x} onClick={() => setLevel(x)}>
                  {x}
                </button>
              ))}
              {([['ALL', '全部'], ['ERRORS', '只看异常'], ['SLOW', '慢调用'], ['FRONTEND', '前端操作'], ['BACKEND', '后端组件']] as const).map(([v, l]) => (
                <button
                  type="button"
                  className={`bp-chip${quick === v ? ' active' : ''}`}
                  key={v}
                  onClick={() => { setQuick(v); if (v === 'ERRORS') setLevel('ALL') }}
                >
                  {l}
                </button>
              ))}
            </div>
            <div className="bp-grid-3">
              <label className="fish-field"><span>组件</span><select className="fish-select" value={component} onChange={(e) => setComponent(e.target.value)}><option value="ALL">全部组件</option>{components.map((x) => <option key={x}>{x}</option>)}</select></label>
              <label className="fish-field"><span>方法</span><select className="fish-select" value={method} onChange={(e) => setMethod(e.target.value)}><option value="ALL">全部方法</option>{methods.map((x) => <option key={x}>{x}</option>)}</select></label>
              <label className="fish-field"><span>字段搜索</span><input className="fish-input" value={fieldKeyword} onChange={(e) => setFieldKeyword(e.target.value)} /></label>
              <label className="fish-field"><span>最小耗时 ms</span><input className="fish-input" type="number" min={0} value={durationMin} onChange={(e) => setDurationMin(e.target.value)} /></label>
              <label className="fish-field"><span>起始时间</span><input className="fish-input" type="datetime-local" value={timeFrom} onChange={(e) => setTimeFrom(e.target.value)} /></label>
              <label className="fish-field"><span>结束时间</span><input className="fish-input" type="datetime-local" value={timeTo} onChange={(e) => setTimeTo(e.target.value)} /></label>
            </div>
            <div>
              <button className="bp-btn sm" type="button" onClick={reset}>重置筛选</button>
            </div>
          </div>
        </section>
      ) : null}

      <section className="bp-surface">
        <div className="bp-log-row head">
          <span>时间</span>
          <span>级别</span>
          <span>组件</span>
          <span>消息与字段</span>
        </div>
        <div style={{ maxHeight: '62vh', overflow: 'auto' }} ref={box}>
          {filtered.length ? (
            filtered.map((entry, i) => (
              <div className="bp-log-row" key={String(entry.fields?.event_id || `${entry.time}-${i}`)}>
                <span className="mono" style={{ fontSize: 11.5, color: 'var(--muted)' }}>{entry.time}</span>
                <span className={`bp-pill mono${entry.level === 'ERROR' ? ' danger' : entry.level === 'WARN' ? ' warn' : entry.level === 'INFO' ? ' sage' : ''}`}>
                  {entry.level}
                </span>
                <span className="bp-code" style={{ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>{entry.component}</span>
                <div style={{ minWidth: 0 }}>
                  <div style={{ color: 'var(--text)', wordBreak: 'break-word' }}>{entry.message}</div>
                  {entry.fields && Object.keys(entry.fields).length ? (
                    <details style={{ marginTop: 6 }}>
                      <summary style={{ cursor: 'pointer', fontSize: 11.5, color: 'var(--muted)' }}>
                        {String(entry.fields.event || '查看结构化字段')} · 序号 {String(entry.fields.event_seq || '未知')}
                      </summary>
                      <pre className="bp-code-block" style={{ marginTop: 6 }}>{JSON.stringify(entry.fields, null, 2)}</pre>
                    </details>
                  ) : null}
                </div>
              </div>
            ))
          ) : (
            <div style={{ padding: '40px 20px', textAlign: 'center', color: 'var(--muted)' }}>
              <strong style={{ display: 'block', color: 'var(--text)', marginBottom: 4 }}>暂无匹配日志</strong>
              <span>运行应用或放宽筛选条件后，实时日志会显示在这里。</span>
            </div>
          )}
        </div>
      </section>
    </div>
  )
}
