import { useCallback, useEffect, useMemo, useState } from 'react'
import { ArrowClockwise, ArrowsClockwise, Copy, Key, ShareNetwork, ShieldCheck, Trash } from './AppIcons'
import { toast } from '../../shared/components'
import type { BrowserNetworkObservation, BrowserSyncStatusV1, BrowserSystemIntegrationStatus, BrowserTrashItem } from '../../modules/browser/types'
import {
  cleanupBrowserTrash,
  getBrowserControlDiagnostics,
  getBrowserSyncStatus,
  getBrowserSystemIntegrationStatus,
  listBrowserTrash,
  observeHostNetwork,
  permanentlyDeleteBrowserTrash,
  restoreBrowserTrash,
  revokeBrowserLaunchAuth,
  rotateBrowserLaunchAuth,
  setBrowserProtocolRegistration,
} from '../../modules/browser/api'
import { fetchLaunchServerSettings } from '../../modules/settings/api'
import './fish-modules.css'

const allScopes=['environment-read','page-read','page-action','script','environment-admin','backup-credential-export']

export function FishControlCenterPage(){
  const [diagnostics,setDiagnostics]=useState<any>(null)
  const [sync,setSync]=useState<BrowserSyncStatusV1|null>(null)
  const [system,setSystem]=useState<BrowserSystemIntegrationStatus|null>(null)
  const [trash,setTrash]=useState<BrowserTrashItem[]>([])
  const [launch,setLaunch]=useState<any>(null)
  const [scopes,setScopes]=useState<string[]>(['environment-read','page-read','page-action','script','environment-admin'])
  const [newKey,setNewKey]=useState('')
  const [probeUrl,setProbeUrl]=useState('https://example.com')
  const [observation,setObservation]=useState<BrowserNetworkObservation|null>(null)
  const [busy,setBusy]=useState('')
  const load=useCallback(async()=>{try{
    const [d,s,sys,t,l]=await Promise.all([getBrowserControlDiagnostics(),getBrowserSyncStatus(),getBrowserSystemIntegrationStatus(),listBrowserTrash(),fetchLaunchServerSettings()])
    setDiagnostics(d);setSync(s);setSystem(sys);setTrash(t||[]);setLaunch(l)
    const configured=(d as any)?.launchServer?.apiAuth?.scopes
    if(Array.isArray(configured)&&configured.length)setScopes(configured.includes('*')?allScopes:configured)
  }catch(e){toast.error(e instanceof Error?e.message:'控制中心加载失败')}},[])
  useEffect(()=>{void load()},[load])
  const auth=(diagnostics as any)?.launchServer?.apiAuth||{}
  const toggleScope=(scope:string)=>setScopes(current=>current.includes(scope)?current.filter(v=>v!==scope):[...current,scope])
  const rotate=async()=>{if(!scopes.length){toast.warning('至少选择一个权限');return}setBusy('auth');try{const r=await rotateBrowserLaunchAuth(scopes);setNewKey(r.apiKey);toast.success('API Key 已轮换，请立即保存新 Key');await load()}catch(e){toast.error(e instanceof Error?e.message:'轮换失败')}finally{setBusy('')}}
  const revoke=async()=>{setBusy('auth');try{await revokeBrowserLaunchAuth();setNewKey('');toast.success('API 鉴权已撤销');await load()}catch(e){toast.error(e instanceof Error?e.message:'撤销失败')}finally{setBusy('')}}
  const runProbe=async()=>{setBusy('probe');try{const v=await observeHostNetwork(probeUrl);setObservation(v);toast.success('网络观测已完成')}catch(e:any){toast.error(e?.message||'网络观测失败')}finally{setBusy('')}}
  const restore=async(id:string)=>{setBusy(id);try{await restoreBrowserTrash(id);toast.success('实例已恢复');await load()}catch(e){toast.error(e instanceof Error?e.message:'恢复失败')}finally{setBusy('')}}
  const remove=async(id:string)=>{setBusy(id);try{await permanentlyDeleteBrowserTrash(id);toast.success('实例已永久删除');await load()}catch(e){toast.error(e instanceof Error?e.message:'删除失败')}finally{setBusy('')}}
  const toggleProtocol=async()=>{if(!system)return;setBusy('system');try{setSystem(await setBrowserProtocolRegistration(!system.registered));toast.success(system.registered?'协议注册已移除':'antbrowser:// 已注册')}catch(e){toast.error(e instanceof Error?e.message:'系统集成更新失败')}finally{setBusy('')}}
  const tlsSummary=useMemo(()=>observation?[`HTTP ${observation.httpProtocol||'—'}`,String((observation.tls as any)?.version||'TLS —'),String((observation.tls as any)?.negotiatedProtocol||'ALPN —')].join(' · '):'',[observation])
  return (
    <div className="bp-content">
      <section className="bp-hero">
        <div>
          <h1>控制中心</h1>
          <p>统一管理 Launch API / MCP 鉴权密钥、系统协议集成、公网网络证据观测与实例回收站。</p>
        </div>
        <div className="bp-kpi-strip">
          <div className="bp-kpi-pill"><span>Launch API</span><strong>{launch?.ready ? `:${launch.port}` : '未就绪'}</strong></div>
          <div className={`bp-kpi-pill${diagnostics?.secretStoreReady ? ' sage' : ''}`}><span>SecretStore</span><strong>{diagnostics?.secretStoreReady ? 'Ready' : 'Unavailable'}</strong></div>
          <div className="bp-kpi-pill"><span>批量任务</span><strong>{diagnostics?.batchOperationCount ?? 0}</strong></div>
          <div className="bp-kpi-pill"><span>回收站</span><strong>{trash.length}</strong></div>
          <button className="bp-btn" type="button" onClick={() => void load()}><ArrowsClockwise size={15} weight="regular" />刷新</button>
        </div>
      </section>

      <div className="bp-grid-2" style={{ marginBottom: 14 }}>
        <section className="bp-surface">
          <div className="bp-surface-head">
            <div className="bp-surface-head-title">
              <strong>API / MCP 鉴权</strong>
              <span>HTTP Launch API 与 MCP Server 共用能力范围控制。</span>
            </div>
            <span className={`bp-pill${auth.enabled ? ' sage' : ''}`}><ShieldCheck size={14} weight="duotone" />{auth.enabled ? '已启用' : '未启用'}</span>
          </div>
          <div className="bp-surface-body">
            <div className="bp-kv-grid">
              <div className="bp-kv-tile"><span>鉴权状态</span><strong>{auth.enabled ? '已启用' : '未启用'}</strong></div>
              <div className="bp-kv-tile"><span>Header 名称</span><strong>{auth.header || 'X-Ant-API-Key'}</strong></div>
            </div>
            <div className="fish-scope-grid">
              {allScopes.map((scope) => (
                <label key={scope} className="fish-scope-item">
                  <input type="checkbox" checked={scopes.includes(scope)} onChange={() => toggleScope(scope)} />
                  <span className="mono">{scope}</span>
                </label>
              ))}
            </div>
            <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
              <button className="bp-btn primary" type="button" disabled={busy === 'auth'} onClick={() => void rotate()}>
                <ArrowClockwise size={15} weight="regular" />轮换 Key
              </button>
              {auth.enabled ? (
                <button className="bp-btn danger" type="button" disabled={busy === 'auth'} onClick={() => void revoke()}>
                  <Key size={15} weight="duotone" />撤销鉴权
                </button>
              ) : null}
            </div>
            {newKey ? (
              <div className="bp-banner sage">
                <div>
                  <strong style={{ display: 'block', marginBottom: 2 }}>新 API Key（仅本次展示，请妥善保存）</strong>
                  <code className="bp-code">{newKey}</code>
                </div>
                <button className="bp-btn sm" type="button" onClick={() => void navigator.clipboard.writeText(newKey)}>
                  <Copy size={13} />复制
                </button>
              </div>
            ) : null}
          </div>
        </section>

        <section className="bp-surface">
          <div className="bp-surface-head">
            <div className="bp-surface-head-title">
              <strong>系统集成与同步状态</strong>
              <span>系统协议默认关闭；同步显式复用备份通道。</span>
            </div>
          </div>
          <div className="bp-surface-body">
            <div className="bp-kv-grid">
              <div className="bp-kv-tile"><span>同步模式</span><strong>{sync?.mode || '—'}</strong></div>
              <div className="bp-kv-tile"><span>实时双向</span><strong>{sync?.bidirectional ? '是' : '否'}</strong></div>
              <div className="bp-kv-tile"><span>{system?.protocol || 'antbrowser'}://</span><strong>{system?.registered ? '已注册' : '未注册'}</strong></div>
              <div className="bp-kv-tile"><span>系统支持</span><strong>{system?.supported ? '支持' : '不支持'}</strong></div>
            </div>
            <div className="bp-kv-tile">
              <span>本地备份目录</span>
              <strong>{sync?.localDirectory || '未配置'}</strong>
            </div>
            <div>
              <button className="bp-btn" type="button" disabled={!system?.supported || busy === 'system'} onClick={() => void toggleProtocol()}>
                {system?.registered ? '注销 URL 协议' : '注册 URL 协议'}
              </button>
            </div>
          </div>
        </section>
      </div>

      <section className="bp-surface" style={{ marginBottom: 14 }}>
        <div className="bp-surface-head">
          <div className="bp-surface-head-title">
            <strong>网络证据观测</strong>
            <span>仅观测公开目标；私网、回环或重定向至内网地址会被自动拒绝。</span>
          </div>
          <ShareNetwork size={18} weight="duotone" style={{ color: 'var(--muted)' }} />
        </div>
        <div className="bp-surface-body">
          <div className="fish-inline-control">
            <input className="fish-input mono" value={probeUrl} onChange={(e) => setProbeUrl(e.target.value)} placeholder="https://example.com" />
            <button className="bp-btn primary" type="button" disabled={busy === 'probe'} onClick={() => void runProbe()}>
              {busy === 'probe' ? '观测中…' : '开始观测'}
            </button>
          </div>
          {observation ? (
            <div style={{ display: 'grid', gap: 10 }}>
              <div className="bp-kv-grid">
                <div className="bp-kv-tile"><span>结果</span><strong>{observation.ok ? 'OK' : 'Failed'}</strong></div>
                <div className="bp-kv-tile"><span>耗时</span><strong>{observation.totalMs} ms</strong></div>
                <div className="bp-kv-tile"><span>协议</span><strong>{observation.httpProtocol || '—'}</strong></div>
                <div className="bp-kv-tile"><span>证据 ID</span><strong>{observation.id.slice(0, 8)}</strong></div>
              </div>
              <div className="bp-banner">{tlsSummary}</div>
              <pre className="bp-code-block">
                {JSON.stringify({ dns: observation.dns, connection: observation.connection, tls: observation.tls, ja3: observation.ja3, ja4: observation.ja4, quic: observation.quic, http3: observation.http3 }, null, 2)}
              </pre>
            </div>
          ) : null}
        </div>
      </section>

      <section className="bp-surface">
        <div className="bp-surface-head">
          <div className="bp-surface-head-title">
            <strong>实例回收站</strong>
            <span>软删除实例默认保留 72 小时，可一键恢复或彻底清理。</span>
          </div>
          <button
            className="bp-btn sm"
            type="button"
            onClick={async () => {
              try {
                await cleanupBrowserTrash()
                toast.success('已清理过期项')
                await load()
              } catch (e) {
                toast.error(e instanceof Error ? e.message : '清理失败')
              }
            }}
          >
            清理过期项
          </button>
        </div>
        <div className="bp-surface-body no-pad">
          {trash.length ? (
            trash.map((item) => (
              <div className="bp-list-row" key={item.profileId}>
                <Trash size={16} weight="duotone" style={{ color: 'var(--muted)' }} />
                <div className="bp-list-main">
                  <strong>{item.profileName}</strong>
                  <small className="mono">{item.profileId} · 删除于 {item.deletedAt || '—'}</small>
                </div>
                <div style={{ display: 'flex', gap: 8 }}>
                  <button className="bp-btn sm" type="button" disabled={busy === item.profileId} onClick={() => void restore(item.profileId)}>恢复</button>
                  <button className="bp-btn sm danger" type="button" disabled={busy === item.profileId} onClick={() => void remove(item.profileId)}>永久删除</button>
                </div>
              </div>
            ))
          ) : (
            <div style={{ padding: '28px 18px', textAlign: 'center', color: 'var(--muted)' }}>
              <strong style={{ display: 'block', color: 'var(--text)', marginBottom: 4 }}>回收站为空</strong>
              <span style={{ fontSize: 12 }}>软删除的浏览器环境会暂存在这里。</span>
            </div>
          )}
        </div>
      </section>
    </div>
  )
}
