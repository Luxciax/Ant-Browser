import { useEffect, useState } from 'react'
import { ArrowsClockwise, ArrowSquareOut, EnvelopeSimple, GithubLogo, GlobeHemisphereWest, MapPin } from './AppIcons'
import type { ProfilePageData } from '../../modules/profile/types'
import { createDefaultProfilePageData, loadProfilePageData } from '../../modules/profile/api'
import './fish-modules.css'

function open(url?: string) {
  if (url) window.open(url, '_blank', 'noopener,noreferrer')
}

export function FishProfilePage() {
  const [data, setData] = useState<ProfilePageData>(() => createDefaultProfilePageData())
  const [loading, setLoading] = useState(false)

  const load = async () => {
    setLoading(true)
    try {
      setData(await loadProfilePageData())
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => { void load() }, [])
  const { author, project, meta } = data

  return (
    <div className="bp-content">
      <section className="bp-hero">
        <div>
          <h1>{project.name}</h1>
          <p>{project.introText}</p>
        </div>
        <div className="bp-kpi-strip">
          <div className="bp-kpi-pill"><span>资料来源</span><strong>{meta.source === 'remote' ? '远程' : '本地'}</strong></div>
          <div className="bp-kpi-pill"><span>技术栈</span><strong>{project.techStack.length}</strong></div>
          <button className="bp-btn" type="button" disabled={loading} onClick={() => void load()}>
            <ArrowsClockwise size={15} weight="regular" />{loading ? '刷新中…' : '刷新资料'}
          </button>
        </div>
      </section>

      {meta.message ? <div className="bp-banner" style={{ marginBottom: 14 }}>{meta.message}</div> : null}

      <div className="bp-grid-2" style={{ marginBottom: 14 }}>
        <section className="bp-surface">
          <div className="bp-surface-head">
            <div className="bp-surface-head-title">
              <strong>{author.name} · {author.title}</strong>
              <span>项目维护与作者资料</span>
            </div>
            <span className="bp-pill"><MapPin size={13} weight="duotone" />{author.location}</span>
          </div>
          <div className="bp-surface-body">
            <div style={{ display: 'flex', gap: 14, alignItems: 'flex-start' }}>
              <div className="bp-emblem t1" style={{ width: 52, height: 52, borderRadius: 14, fontSize: 18 }}>
                {author.initial}
              </div>
              <p style={{ margin: 0, color: 'var(--text-2)', lineHeight: 1.65 }}>{author.bio}</p>
            </div>
            <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
              {author.skills.map((skill) => <span className="bp-code" key={skill}>{skill}</span>)}
            </div>
            <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
              {author.email ? <button className="bp-btn sm" type="button" onClick={() => open(`mailto:${author.email}`)}><EnvelopeSimple size={14} weight="duotone" />邮件</button> : null}
              {author.website ? <button className="bp-btn sm" type="button" onClick={() => open(author.website)}><GlobeHemisphereWest size={14} weight="duotone" />网站</button> : null}
              {author.github ? <button className="bp-btn sm" type="button" onClick={() => open(author.github)}><GithubLogo size={14} weight="duotone" />GitHub</button> : null}
            </div>
          </div>
        </section>

        <section className="bp-surface">
          <div className="bp-surface-head">
            <div className="bp-surface-head-title">
              <strong>{project.introBadge}</strong>
              <span>项目技术架构与相关入口</span>
            </div>
          </div>
          <div className="bp-surface-body">
            <p style={{ margin: 0, color: 'var(--text-2)', lineHeight: 1.65 }}>{project.description}</p>
            <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
              {project.techStack.map((item) => <span className="bp-pill" key={item}>{item}</span>)}
            </div>
            <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
              {project.actions.map((action) => (
                <button className="bp-btn sm primary" type="button" key={action.label} onClick={() => open(action.href)}>
                  <ArrowSquareOut size={14} weight="regular" />{action.label}
                </button>
              ))}
            </div>
          </div>
        </section>
      </div>

      <section className="bp-surface">
        <div className="bp-surface-head">
          <div className="bp-surface-head-title">
            <strong>公开渠道</strong>
            <span>社区讨论与更新发布频道</span>
          </div>
        </div>
        <div className="bp-surface-body no-pad">
          {author.channels.map((channel) => (
            <button
              className="bp-list-row"
              style={{ width: '100%', textAlign: 'left' }}
              type="button"
              key={channel.name}
              onClick={() => open(channel.href)}
            >
              <GlobeHemisphereWest size={16} weight="duotone" style={{ color: 'var(--muted)' }} />
              <div className="bp-list-main">
                <strong>{channel.name}</strong>
                <small>{channel.description} · {channel.detail}</small>
              </div>
              {channel.href ? <ArrowSquareOut size={15} style={{ color: 'var(--muted)' }} /> : null}
            </button>
          ))}
        </div>
      </section>
    </div>
  )
}
