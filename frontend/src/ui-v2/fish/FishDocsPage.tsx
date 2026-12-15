import { Fragment, useEffect, useMemo, useState, type ReactNode } from 'react'
import { BookOpenText, CaretLeft, CaretRight, Copy, MagnifyingGlass } from './AppIcons'
import { toast } from '../../shared/components'
import { useLaunchContext } from '../../modules/browser/hooks/useLaunchContext'
import { DOC_GROUPS, findDocById, getAdjacentDocs, getDefaultDoc, renderDocWithLaunchContext } from '../../modules/browser/pages/launchApiDocs/catalog'
import {
  STRUCTURED_API_ENDPOINT_DOC_MAP,
  STRUCTURED_API_SECTION_DOC_MAP,
  getStructuredApiSectionEndpoints,
  isStructuredApiDocId,
  isStructuredApiEndpointDocId,
} from '../../modules/browser/pages/launchApiDocs/structuredApiDocs'
import './fish-modules.css'

function inline(text: string): ReactNode[] {
  const parts = text.split(/(`[^`]+`|\*\*[^*]+\*\*)/g)
  return parts.map((part, i) =>
    part.startsWith('`') && part.endsWith('`') ? (
      <code className="bp-code" key={i}>{part.slice(1, -1)}</code>
    ) : part.startsWith('**') && part.endsWith('**') ? (
      <strong key={i}>{part.slice(2, -2)}</strong>
    ) : (
      <Fragment key={i}>{part}</Fragment>
    ),
  )
}

function Markdown({ text }: { text: string }) {
  const lines = text.replace(/\r/g, '').split('\n')
  const out: ReactNode[] = []
  let codeLines: string[] | null = null
  let list: string[] = []
  const flushList = () => {
    if (list.length) {
      out.push(<ul key={`l-${out.length}`}>{list.map((x, i) => <li key={i}>{inline(x)}</li>)}</ul>)
      list = []
    }
  }
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i]
    if (line.startsWith('```')) {
      if (codeLines !== null) {
        out.push(<pre className="bp-code-block" key={`c-${i}`}><code>{codeLines.join('\n')}</code></pre>)
        codeLines = null
      } else {
        flushList()
        codeLines = []
      }
      continue
    }
    if (codeLines !== null) { codeLines.push(line); continue }
    if (/^[-*] /.test(line)) { list.push(line.slice(2)); continue }
    flushList()
    if (line.startsWith('### ')) out.push(<h3 key={i}>{inline(line.slice(4))}</h3>)
    else if (line.startsWith('## ')) out.push(<h2 key={i}>{inline(line.slice(3))}</h2>)
    else if (line.startsWith('# ')) out.push(<h1 key={i}>{inline(line.slice(2))}</h1>)
    else if (line.startsWith('> ')) out.push(<blockquote key={i}>{inline(line.slice(2))}</blockquote>)
    else if (line.trim()) out.push(<p key={i}>{inline(line)}</p>)
  }
  flushList()
  if (codeLines !== null) out.push(<pre className="bp-code-block" key="tail"><code>{codeLines.join('\n')}</code></pre>)
  return <div className="fish-doc-markdown">{out}</div>
}

export function FishDocsPage() {
  const { launchBaseUrl, apiAuth } = useLaunchContext()
  const initial = new URLSearchParams(location.search).get('doc') || getDefaultDoc().id
  const [docId, setDocId] = useState(findDocById(initial)?.id || getDefaultDoc().id)
  const [search, setSearch] = useState('')
  const active = findDocById(docId) || getDefaultDoc()
  const adjacent = getAdjacentDocs(active.id)

  useEffect(() => {
    const url = new URL(location.href)
    url.searchParams.set('doc', docId)
    history.replaceState(null, '', url)
  }, [docId])

  const groups = useMemo(
    () =>
      DOC_GROUPS.map((g) => ({
        ...g,
        items: g.items.filter((item) => !search.trim() || `${item.label} ${item.summary}`.toLowerCase().includes(search.trim().toLowerCase())),
      })).filter((g) => g.items.length),
    [search],
  )

  const content = renderDocWithLaunchContext(active.content, launchBaseUrl, apiAuth.header || 'X-Ant-Api-Key')
  const structured = isStructuredApiDocId(active.id) ? active.id : null

  return (
    <div className="bp-content">
      <section className="bp-hero">
        <div>
          <h1>{active.label}</h1>
          <p>{active.summary}</p>
        </div>
        <button
          className="bp-btn"
          type="button"
          onClick={() => {
            void navigator.clipboard?.writeText(location.href)
            toast.success('文档链接已复制')
          }}
        >
          <Copy size={15} weight="duotone" />复制链接
        </button>
      </section>

      <div className="bp-split">
        <aside className="bp-side-card">
          <label className="bp-search" style={{ minWidth: 0, height: 34, marginBottom: 6 }}>
            <MagnifyingGlass size={14} weight="regular" />
            <input value={search} onChange={(e) => setSearch(e.target.value)} placeholder="搜索文档…" />
          </label>
          {groups.map((group) => (
            <div key={group.id}>
              <div className="bp-side-label">{group.label}</div>
              {group.items.map((item) => (
                <button
                  type="button"
                  className={`bp-side-item${item.id === active.id ? ' active' : ''}`}
                  key={item.id}
                  onClick={() => setDocId(item.id)}
                >
                  <BookOpenText size={15} weight={item.id === active.id ? 'duotone' : 'regular'} />
                  <span style={{ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>{item.label}</span>
                </button>
              ))}
            </div>
          ))}
        </aside>

        <main style={{ minWidth: 0, display: 'grid', gap: 14 }}>
          <section className="bp-surface">
            <div className="bp-surface-body">
              {structured && structured in STRUCTURED_API_SECTION_DOC_MAP ? (
                <div style={{ display: 'grid', gap: 16 }}>
                  <div className="fish-doc-markdown" style={{ padding: 0 }}>
                    <h2 style={{ marginTop: 0 }}>{STRUCTURED_API_SECTION_DOC_MAP[structured as keyof typeof STRUCTURED_API_SECTION_DOC_MAP].title}</h2>
                    <p>{STRUCTURED_API_SECTION_DOC_MAP[structured as keyof typeof STRUCTURED_API_SECTION_DOC_MAP].intro}</p>
                    <ul>{STRUCTURED_API_SECTION_DOC_MAP[structured as keyof typeof STRUCTURED_API_SECTION_DOC_MAP].highlights.map((x) => <li key={x}>{x}</li>)}</ul>
                  </div>
                  <div className="bp-surface">
                    <div className="bp-surface-body no-pad">
                      {getStructuredApiSectionEndpoints(structured as any).map((endpoint) => (
                        <button
                          type="button"
                          className="bp-list-row"
                          style={{ width: '100%', textAlign: 'left' }}
                          key={endpoint.id}
                          onClick={() => setDocId(endpoint.id)}
                        >
                          <span className="bp-pill accent mono">{endpoint.method}</span>
                          <div className="bp-list-main">
                            <strong>{endpoint.label}</strong>
                            <small className="mono">{endpoint.path} · {endpoint.purpose}</small>
                          </div>
                          <CaretRight size={15} weight="bold" style={{ color: 'var(--muted)' }} />
                        </button>
                      ))}
                    </div>
                  </div>
                </div>
              ) : structured && isStructuredApiEndpointDocId(structured) ? (
                <EndpointDoc endpoint={STRUCTURED_API_ENDPOINT_DOC_MAP[structured]} />
              ) : (
                <Markdown text={content} />
              )}
            </div>
          </section>

          <div style={{ display: 'flex', justifyContent: 'space-between', gap: 10 }}>
            <button className="bp-btn" type="button" disabled={!adjacent.previous} onClick={() => adjacent.previous && setDocId(adjacent.previous.id)}>
              <CaretLeft size={14} weight="bold" />{adjacent.previous?.label || '上一页'}
            </button>
            <button className="bp-btn" type="button" disabled={!adjacent.next} onClick={() => adjacent.next && setDocId(adjacent.next.id)}>
              {adjacent.next?.label || '下一页'}<CaretRight size={14} weight="bold" />
            </button>
          </div>
        </main>
      </div>
    </div>
  )
}

function EndpointDoc({ endpoint }: { endpoint: (typeof STRUCTURED_API_ENDPOINT_DOC_MAP)[keyof typeof STRUCTURED_API_ENDPOINT_DOC_MAP] }) {
  return (
    <div className="fish-doc-markdown" style={{ padding: 0 }}>
      <div style={{ display: 'flex', gap: 8, alignItems: 'center', marginBottom: 10 }}>
        <span className="bp-pill accent mono">{endpoint.method}</span>
        <span className="bp-code">{endpoint.path}</span>
      </div>
      <h1 style={{ marginTop: 4 }}>{endpoint.label}</h1>
      <p>{endpoint.description}</p>
      <h2>参数字段</h2>
      {endpoint.fields.length ? (
        <div className="bp-table-wrap">
          <table className="bp-table" style={{ minWidth: 560 }}>
            <thead>
              <tr>
                <th>字段</th>
                <th>类型</th>
                <th>位置</th>
                <th>必填</th>
                <th>说明</th>
              </tr>
            </thead>
            <tbody>
              {endpoint.fields.map((f) => (
                <tr key={`${f.location}-${f.name}`} style={{ cursor: 'default' }}>
                  <td className="mono"><strong>{f.name}</strong></td>
                  <td className="mono">{f.type}</td>
                  <td><span className="bp-pill">{f.location}</span></td>
                  <td><span className={`bp-pill${f.required ? ' accent' : ''}`}>{f.required ? '必填' : '可选'}</span></td>
                  <td style={{ color: 'var(--text-2)' }}>{f.description}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : <p>无额外字段。</p>}
      {endpoint.requestExample ? (
        <>
          <h2>请求示例</h2>
          <pre className="bp-code-block">{endpoint.requestExample.code({ launchBaseUrl: 'http://127.0.0.1:19876', authHeader: 'X-Ant-Api-Key' })}</pre>
        </>
      ) : null}
      {endpoint.responseExample ? (
        <>
          <h2>响应示例</h2>
          <pre className="bp-code-block">{endpoint.responseExample.code({ launchBaseUrl: 'http://127.0.0.1:19876', authHeader: 'X-Ant-Api-Key' })}</pre>
        </>
      ) : null}
      {endpoint.notes.length ? (
        <>
          <h2>说明</h2>
          <ul>{endpoint.notes.map((x) => <li key={x}>{x}</li>)}</ul>
        </>
      ) : null}
    </div>
  )
}
