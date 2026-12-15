import { useCallback, useEffect, useState } from 'react'
import {
  ArrowsClockwise,
  ArrowSquareOut,
  Clock,
  DotsThree,
  DownloadSimple,
  GearSix,
  Plus,
  PuzzlePiece,
  Trash,
  UploadSimple,
} from './AppIcons'
import { toast } from '../../shared/components'
import type { BrowserExtension, BrowserExtensionLookupResult, BrowserExtensionSearchResult, BrowserProxy } from '../../modules/browser/types'
import { fetchBrowserProxies } from '../../modules/browser/api'
import { deleteBrowserExtension, fetchBrowserExtensions, getBrowserExtensionManualInstallGuide, installBrowserExtension, installBrowserExtensionLocalDirectory, installBrowserExtensionLocalFile, installBrowserExtensionManualDownloadFile, listBrowserExtensionManualDownloadFiles, lookupBrowserExtension, openBrowserExtensionManualDownloadDir, searchBrowserExtensions, setBrowserExtensionDefaultInstall, setBrowserExtensionEnabled, type BrowserExtensionManualDownloadFile, type BrowserExtensionManualInstallGuide } from '../../modules/browser/api/extensions'
import { EXTENSION_HISTORY_LIMIT, buildChromeWebStoreQueryURL, createExtensionHistoryRecord, extensionUpdateHint, formatExtensionSource, getExtensionManifestMeta, getExtensionUpdateSource, isBrowserExtensionLookupQuery, loadExtensionDownloadProxyPreference, loadExtensionHistory, saveExtensionDownloadProxyPreference, saveExtensionHistory, type ExtensionHistoryRecord } from '../../modules/browser/pages/extensionManagementUtils'
import { FishConfirm, FishSwitch } from './FishFormPrimitives'
import { FishExtensionFilesModal, FishExtensionHistoryModal, FishExtensionInstallModal, FishExtensionProfileLimitModal } from './FishExtensionModals'
import { FishFloatingMenu } from './FishFloatingMenu'
import './fish-modules.css'

export function FishExtensionsPage(){
 const[items,setItems]=useState<BrowserExtension[]>([]),[proxies,setProxies]=useState<BrowserProxy[]>([]),[query,setQuery]=useState(''),[lookup,setLookup]=useState<BrowserExtensionLookupResult|null>(null),[searchResults,setSearchResults]=useState<BrowserExtensionSearchResult[]>([]),[loading,setLoading]=useState(true),[querying,setQuerying]=useState(false),[installing,setInstalling]=useState(false),[useProxy,setUseProxy]=useState(false),[proxyId,setProxyId]=useState(''),[installOpen,setInstallOpen]=useState(false),[history,setHistory]=useState<ExtensionHistoryRecord[]>([]),[historyOpen,setHistoryOpen]=useState(false),[files,setFiles]=useState<BrowserExtensionManualDownloadFile[]>([]),[filesOpen,setFilesOpen]=useState(false),[filesLoading,setFilesLoading]=useState(false),[importingFile,setImportingFile]=useState(''),[manualGuide,setManualGuide]=useState<BrowserExtensionManualInstallGuide|null>(null),[limitExtension,setLimitExtension]=useState<BrowserExtension|null>(null),[busyId,setBusyId]=useState(''),[deleteTarget,setDeleteTarget]=useState<BrowserExtension|null>(null),[menuId,setMenuId]=useState<string|null>(null)
 const [menuAnchor,setMenuAnchor]=useState<HTMLButtonElement|null>(null)
 const closeMenu=useCallback(()=>{setMenuId(null);setMenuAnchor(null)},[])
 const selectedProxy=proxies.find(p=>p.proxyId===proxyId),proxyConfig=useProxy?selectedProxy?.proxyConfig||'':'';const enabled=items.filter(x=>x.enabled).length,storeCount=items.filter(x=>/^https?:\/\//i.test(x.sourceUrl)).length
 const refresh=async()=>{setLoading(true);try{setItems(await fetchBrowserExtensions())}catch(e){toast.error(e instanceof Error?e.message:'加载插件失败')}finally{setLoading(false)}}
 useEffect(()=>{void refresh();setHistory(loadExtensionHistory());void fetchBrowserProxies().then(list=>{setProxies(list);const pref=loadExtensionDownloadProxyPreference(),direct=list.find(x=>x.proxyConfig==='direct://')?.proxyId||'',restored=list.find(x=>x.proxyId===pref.proxyId);if(pref.useProxy&&restored&&restored.proxyConfig!=='direct://'){setUseProxy(true);setProxyId(restored.proxyId)}else{setUseProxy(false);setProxyId(direct)}})},[])
 useEffect(()=>saveExtensionDownloadProxyPreference({useProxy,proxyId}),[useProxy,proxyId])
 const append=(record:Omit<ExtensionHistoryRecord,'id'|'createdAt'>)=>{const next=[createExtensionHistoryRecord(record),...history].slice(0,EXTENSION_HISTORY_LIMIT);setHistory(next);saveExtensionHistory(next)}
 const lookupById=async(value:string)=>{const result=await lookupBrowserExtension(value,proxyConfig,useProxy);setQuery(result.extensionId||value);setLookup(result);setSearchResults([]);append({action:'lookup',query:value,extensionId:result.extensionId||'',name:result.name||'',version:result.version||'',storeUrl:result.storeUrl||'',proxyLabel:useProxy?selectedProxy?.proxyName||proxyId:'直连',ok:result.installable,message:result.message||''});return result}
 const lookupNow=async()=>{const value=query.trim();if(!value){toast.warning('请输入插件名称、ID 或 Chrome Web Store 链接');return}if(useProxy&&!proxyConfig){toast.warning('请选择下载代理');return}setQuerying(true);try{if(!isBrowserExtensionLookupQuery(value)){setLookup(null);const results=await searchBrowserExtensions(value,proxyConfig,useProxy);setSearchResults(results);if(!results.length)toast.warning('Chrome Web Store 没有找到匹配扩展');return}await lookupById(value)}catch(e){setLookup(null);setSearchResults([]);toast.error(e instanceof Error?e.message:'查询失败')}finally{setQuerying(false)}}
 const pickSearchResult=async(item:BrowserExtensionSearchResult)=>{setQuerying(true);try{await lookupById(item.extensionId)}catch(e){setLookup(null);toast.error(e instanceof Error?e.message:'读取扩展信息失败')}finally{setQuerying(false)}}
 const install=async(target?:string)=>{const value=target||lookup?.extensionId||query.trim();if(!value)return;if(useProxy&&!proxyConfig){toast.warning('请选择下载代理');return}setInstalling(true);try{const result=await installBrowserExtension(value,proxyConfig,useProxy);append({action:'install',query:value,extensionId:result.extensionId,name:result.name,version:result.version,storeUrl:result.sourceUrl,proxyLabel:useProxy?selectedProxy?.proxyName||proxyId:'直连',ok:true,message:'安装成功'});toast.success(`已安装：${result.name||result.extensionId}`);await refresh();setInstallOpen(false)}catch(e){append({action:'install',query:value,extensionId:value,name:'',version:'',storeUrl:'',proxyLabel:useProxy?selectedProxy?.proxyName||proxyId:'直连',ok:false,message:e instanceof Error?e.message:'安装失败'});toast.error(e instanceof Error?e.message:'安装失败')}finally{setInstalling(false)}}
 const importLocal=async(mode:'file'|'directory')=>{try{const result=mode==='file'?await installBrowserExtensionLocalFile():await installBrowserExtensionLocalDirectory();append({action:'import',query:mode==='file'?'本地插件包':'本地插件目录',extensionId:result.extensionId,name:result.name,version:result.version,storeUrl:result.sourceUrl,proxyLabel:'本地',ok:true,message:'导入成功'});toast.success(`已导入：${result.name||result.extensionId}`);await refresh()}catch(e){toast.error(e instanceof Error?e.message:'导入失败')}}
 const scanFiles=async()=>{setFilesLoading(true);try{setFiles(await listBrowserExtensionManualDownloadFiles())}catch(e){toast.error(e instanceof Error?e.message:'扫描下载目录失败')}finally{setFilesLoading(false)}}
 const openFiles=async()=>{setFilesOpen(true);await scanFiles()};const openManual=async()=>{const target=lookup?.extensionId||query.trim();if(!target){toast.warning('先输入插件 ID');return}try{setManualGuide(await getBrowserExtensionManualInstallGuide(target));setFilesOpen(true);await scanFiles()}catch(e){toast.error(e instanceof Error?e.message:'生成手动安装信息失败')}}
 const importFile=async(file:string)=>{setImportingFile(file);try{const result=await installBrowserExtensionManualDownloadFile(file);append({action:'import',query:file,extensionId:result.extensionId,name:result.name,version:result.version,storeUrl:result.sourceUrl,proxyLabel:'手动下载目录',ok:true,message:'导入成功'});toast.success(`已导入：${result.name||result.extensionId}`);await refresh();await scanFiles()}catch(e){toast.error(e instanceof Error?e.message:'导入失败')}finally{setImportingFile('')}}
 const toggle=async(item:BrowserExtension)=>{setBusyId(item.extensionId);try{const next=await setBrowserExtensionEnabled(item.extensionId,!item.enabled);setItems(current=>current.map(x=>x.extensionId===next.extensionId?next:x))}catch(e){toast.error(e instanceof Error?e.message:'更新状态失败')}finally{setBusyId('')}}
 const toggleDefaultInstall=async(item:BrowserExtension)=>{setBusyId(item.extensionId);try{const next=await setBrowserExtensionDefaultInstall(item.extensionId,!item.defaultInstall);setItems(current=>current.map(x=>x.extensionId===next.extensionId?next:x));toast.success(next.defaultInstall?'已设为默认安装':'已取消默认安装')}catch(e){toast.error(e instanceof Error?e.message:'更新默认安装状态失败')}finally{setBusyId('')}}
 const update=async(item:BrowserExtension)=>{if(getExtensionUpdateSource(item)!=='webstore'){toast.warning(extensionUpdateHint(item));return}setBusyId(item.extensionId);try{await install(item.extensionId)}finally{setBusyId('')}}
 const confirmDelete=async()=>{if(!deleteTarget)return;setBusyId(deleteTarget.extensionId);try{await deleteBrowserExtension(deleteTarget.extensionId);setItems(c=>c.filter(x=>x.extensionId!==deleteTarget.extensionId));setDeleteTarget(null);toast.success('插件已删除')}catch(e){toast.error(e instanceof Error?e.message:'删除失败')}finally{setBusyId('')}}
  return (
    <div className="bp-content">
      <section className="bp-hero">
        <div>
          <h1>
            扩展中心
            <em>{items.length}</em>
          </h1>
          <p>安装 Chrome Web Store 扩展、导入本地插件包，并细粒度控制各环境的默认加载范围。</p>
        </div>
        <div className="bp-kpi-strip">
          <div className="bp-kpi-pill"><span>已安装</span><strong>{items.length}</strong></div>
          <div className="bp-kpi-pill sage"><span>已启用</span><strong>{enabled}</strong></div>
          <div className="bp-kpi-pill"><span>商店来源</span><strong>{storeCount}</strong></div>
          <div className="bp-kpi-pill"><span>历史记录</span><strong>{history.length}</strong></div>
          <button className="bp-btn primary" type="button" onClick={() => setInstallOpen(true)}>
            <Plus size={14} weight="bold" />
            安装扩展
          </button>
        </div>
      </section>

      <div className="bp-filter-bar">
        <button className="bp-btn" type="button" onClick={() => void importLocal('file')}>
          <UploadSimple size={15} weight="duotone" />导入插件包
        </button>
        <button className="bp-btn" type="button" onClick={() => void importLocal('directory')}>
          <UploadSimple size={15} weight="duotone" />导入本地目录
        </button>
        <button className="bp-btn" type="button" onClick={() => void openFiles()}>
          <DownloadSimple size={15} weight="duotone" />手动下载目录
        </button>
        <button className="bp-btn" type="button" onClick={() => setHistoryOpen(true)}>
          <Clock size={15} weight="duotone" />安装历史
        </button>
        <span className="fish-spacer" />
        <button className="bp-btn" type="button" disabled={loading} onClick={() => void refresh()}>
          <ArrowsClockwise size={15} weight="regular" />{loading ? '刷新中…' : '刷新'}
        </button>
      </div>

      {loading ? (
        <div className="bp-empty">
          <strong>正在读取扩展列表</strong>
          <span>正在扫描本地已安装的浏览器扩展…</span>
        </div>
      ) : items.length === 0 ? (
        <div className="bp-empty">
          <strong>还没有安装任何扩展</strong>
          <span>点击右上角「安装扩展」从 Chrome Web Store 安装，或导入本地 CRX/ZIP 插件包与目录。</span>
        </div>
      ) : (
        <div className="bp-deck">
          {items.map((item, idx) => {
            const meta = getExtensionManifestMeta(item)
            const updateSource = getExtensionUpdateSource(item)
            const tone = `t${(idx % 3) + 1}`
            return (
              <article className="bp-id-card" key={item.extensionId} style={{ cursor: 'default' }}>
                <div className="bp-id-top">
                  <div className={`bp-emblem ${tone}`}>
                    <PuzzlePiece size={18} weight="duotone" />
                    <span className={`bp-emblem-dot${item.enabled ? ' running' : ''}`} />
                  </div>
                  <div className="bp-id-title-wrap">
                    <div className="bp-id-title-row">
                      <strong title={item.name || item.extensionId}>{item.name || item.extensionId}</strong>
                      <span className={`bp-pill${item.enabled ? ' sage' : ''}`}>{item.enabled ? '已启用' : '已停用'}</span>
                    </div>
                    <div className="bp-id-sub">
                      <span className="mono">v{item.version || '—'}</span>
                      <span>·</span>
                      <span>MV{meta.manifestVersion || '—'}</span>
                      {item.defaultInstall ? (
                        <>
                          <span>·</span>
                          <span style={{ color: 'var(--accent-ink)', fontWeight: 600 }}>默认安装</span>
                        </>
                      ) : null}
                    </div>
                  </div>
                  <FishSwitch checked={item.enabled} onChange={() => void toggle(item)} />
                </div>

                <div className="bp-spec">
                  <div className="bp-spec-r">
                    <span>扩展 ID</span>
                    <strong className="mono" title={item.extensionId}>{item.extensionId}</strong>
                  </div>
                  <div className="bp-spec-r">
                    <span>来源</span>
                    <strong>{formatExtensionSource(item.sourceUrl)}</strong>
                  </div>
                  <div className="bp-spec-r">
                    <span>声明权限</span>
                    <strong title={meta.permissions.join(', ')}>
                      {meta.permissions.length ? meta.permissions.slice(0, 3).join(', ') + (meta.permissions.length > 3 ? ` +${meta.permissions.length - 3}` : '') : '无声明权限'}
                    </strong>
                  </div>
                </div>

                <div className="bp-card-foot">
                  <button className="bp-btn sm" type="button" onClick={() => setLimitExtension(item)}>
                    <GearSix size={14} weight="duotone" />限制实例
                  </button>
                  <button
                    className="bp-btn sm"
                    type="button"
                    disabled={busyId === item.extensionId}
                    onClick={() => void update(item)}
                  >
                    <ArrowsClockwise size={14} weight="regular" />{updateSource === 'webstore' ? '更新' : '说明'}
                  </button>
                  <span className="fish-spacer" />
                  <div className="fish-row-menu-wrap">
                    <button
                      className="bp-icon-btn sm"
                      type="button"
                      aria-label={`更多操作：${item.name || item.extensionId}`}
                      aria-haspopup="menu"
                      aria-expanded={menuId === item.extensionId}
                      onClick={(event) => {
                        if (menuId === item.extensionId) {
                          closeMenu()
                        } else {
                          setMenuAnchor(event.currentTarget)
                          setMenuId(item.extensionId)
                        }
                      }}
                    >
                      <DotsThree size={17} weight="bold" />
                    </button>
                    {menuId === item.extensionId && menuAnchor ? (
                      <FishFloatingMenu anchor={menuAnchor} onClose={closeMenu}>
                        <button role="menuitem" className="fish-menu-item" onClick={() => { setLimitExtension(item); closeMenu() }}>
                          <GearSix size={15} weight="duotone" />限制实例
                        </button>
                        <button role="menuitem" className="fish-menu-item" disabled={busyId === item.extensionId} onClick={() => { void toggleDefaultInstall(item); closeMenu() }}>
                          <GearSix size={15} weight="regular" />默认安装：{item.defaultInstall ? '开' : '关'}
                        </button>
                        <button role="menuitem" className="fish-menu-item" disabled={busyId === item.extensionId} onClick={() => { void update(item); closeMenu() }}>
                          <ArrowsClockwise size={15} weight="regular" />{updateSource === 'webstore' ? '检查更新' : '更新说明'}
                        </button>
                        {/^https?:\/\//i.test(item.sourceUrl || '') ? (
                          <button role="menuitem" className="fish-menu-item" onClick={() => { window.open(item.sourceUrl, '_blank', 'noopener,noreferrer'); closeMenu() }}>
                            <ArrowSquareOut size={15} weight="regular" />打开来源页
                          </button>
                        ) : null}
                        <button role="menuitem" className="fish-menu-item danger" onClick={() => { setDeleteTarget(item); closeMenu() }}>
                          <Trash size={15} weight="duotone" />删除扩展
                        </button>
                      </FishFloatingMenu>
                    ) : null}
                  </div>
                </div>
              </article>
            )
          })}
        </div>
      )}

      <FishExtensionInstallModal open={installOpen} query={query} lookup={lookup} searchResults={searchResults} querying={querying} installing={installing} proxies={proxies} useProxy={useProxy} proxyId={proxyId} onUseProxy={setUseProxy} onProxyId={setProxyId} onQuery={(value) => { setQuery(value); setLookup(null); setSearchResults([]) }} onLookup={() => void lookupNow()} onPickSearchResult={(item) => void pickSearchResult(item)} onStore={() => window.open(buildChromeWebStoreQueryURL(query), '_blank', 'noopener,noreferrer')} onManual={() => void openManual()} onInstall={() => void install()} onClose={() => setInstallOpen(false)} />
      <FishExtensionHistoryModal open={historyOpen} records={history} onPick={(r) => { setQuery(r.extensionId || r.query); setLookup(null); setSearchResults([]); setHistoryOpen(false); setInstallOpen(true) }} onClear={() => { setHistory([]); saveExtensionHistory([]); toast.success('历史已清空') }} onClose={() => setHistoryOpen(false)} />
      <FishExtensionFilesModal open={filesOpen} guide={manualGuide} files={files} loading={filesLoading} importingFile={importingFile} onOpenDir={() => void openBrowserExtensionManualDownloadDir()} onRefresh={() => void scanFiles()} onImport={(f) => void importFile(f)} onImportDirectory={() => void importLocal('directory')} onClose={() => { setFilesOpen(false); setManualGuide(null) }} />
      <FishExtensionProfileLimitModal extension={limitExtension} allExtensions={items} onClose={() => setLimitExtension(null)} />
      <FishConfirm open={Boolean(deleteTarget)} title="删除扩展" content={`确定删除“${deleteTarget?.name || deleteTarget?.extensionId || ''}”吗？`} confirmText="删除" danger busy={Boolean(busyId)} onClose={() => setDeleteTarget(null)} onConfirm={() => void confirmDelete()} />
    </div>
  )
}
