import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { Link, useLocation } from 'react-router-dom'
import {
  Bell,
  BookOpenText,
  BookmarkSimple,
  BrandMarkIcon,
  ChartBar,
  CloudArrowUp,
  Cpu,
  DotsThree,
  Fingerprint,
  FlowArrow,
  GearSix,
  Info,
  MagnifyingGlass,
  MoonStars,
  Palette,
  Plus,
  PuzzlePiece,
  Robot,
  ShareNetwork,
  ShieldCheck,
  SquaresFour,
  Sun,
  Tag,
  TerminalWindow,
  Trash,
  type PhosphorIcon,
} from './AppIcons'
import { projectConfig } from '../../config'
import { themeConfigs, useTheme } from '../../shared/theme'
import { useNotificationStore } from '../../store/notificationStore'
import { fetchBrowserProfiles } from '../../modules/browser/api'
import { normalizeBrowserRuntimeState } from '../../modules/browser/utils/runtimeState'
import './fish-shell.css'
import './fish.css'
import './fish-remaining.css'
import './fish-b-plus.css'

type RailItem = {
  label: string
  path: string
  icon: PhosphorIcon
  match?: (pathname: string) => boolean
}

const primaryRailItems: RailItem[] = [
  {
    label: '环境矩阵',
    path: '/browser/list',
    icon: SquaresFour,
    match: (p) =>
      p === '/browser/list' ||
      p.startsWith('/browser/edit/') ||
      p.startsWith('/browser/detail/') ||
      p.startsWith('/browser/copy/'),
  },
  {
    label: '设备档案库',
    path: '/browser/templates',
    icon: Fingerprint,
  },
  {
    label: '代理池',
    path: '/browser/proxy-pool',
    icon: ShareNetwork,
  },
  {
    label: '内核管理',
    path: '/browser/cores',
    icon: Cpu,
  },
  {
    label: '扩展中心',
    path: '/browser/extensions',
    icon: PuzzlePiece,
  },
]

const automationRailItems: RailItem[] = [
  {
    label: '自动化任务',
    path: '/browser/automation',
    icon: Robot,
    match: (p) => p === '/browser/automation' || p.startsWith('/browser/automation/'),
  },
  {
    label: '工作流 / RPA',
    path: '/browser/workflows',
    icon: FlowArrow,
  },
  {
    label: '运行日志',
    path: '/browser/logs',
    icon: TerminalWindow,
  },
]

const moreToolItems: RailItem[] = [
  { label: '分组与标签', path: '/browser/tags', icon: Tag },
  { label: '默认书签', path: '/browser/bookmarks', icon: BookmarkSimple },
  { label: '控制中心', path: '/system/control', icon: ShieldCheck },
  { label: '备份中心', path: '/system/backup', icon: CloudArrowUp, match: (p) => p.startsWith('/system/backup') },
  { label: '通知中心', path: '/notifications', icon: Bell },
  { label: '使用文档', path: '/system/docs', icon: BookOpenText },
  { label: '数据看板', path: '/charts', icon: ChartBar },
  { label: '项目信息', path: '/profile', icon: Info },
]

function resolvePageTitle(path: string): string {
  if (path.startsWith('/browser/edit/')) return path.endsWith('/new') ? '新建环境' : '编辑环境'
  if (path.startsWith('/browser/detail/')) return '实例详情'
  if (path.startsWith('/browser/copy/')) return '复制环境'
  if (path === '/browser/templates') return '设备档案库'
  if (path === '/browser/proxy-pool') return '代理池'
  if (path === '/browser/cores') return '内核管理'
  if (path === '/browser/tags') return '分组与标签'
  if (path === '/browser/extensions') return '扩展中心'
  if (path === '/browser/bookmarks') return '默认书签'
  if (path === '/browser/workflows') return '工作流 / RPA'
  if (path === '/browser/automation') return '自动化任务'
  if (path.startsWith('/browser/automation/')) return '自动化脚本'
  if (path === '/browser/logs') return '运行日志'
  if (path === '/system/control') return '控制中心'
  if (path === '/system/backup/s3') return 'S3 对象存储配置'
  if (path === '/system/backup') return '备份中心'
  if (path === '/system/docs') return '使用文档'
  if (path === '/notifications') return '通知中心'
  if (path === '/settings') return '系统设置'
  if (path === '/profile') return '项目信息'
  if (path === '/charts') return '数据看板'
  return '环境矩阵'
}

interface FishShellProps {
  children: ReactNode
  onOpenQuickLaunch: () => void
}

export function FishShell({ children, onOpenQuickLaunch }: FishShellProps) {
  const location = useLocation()
  const { theme, themeConfig, isDark, setTheme, cycleTheme } = useTheme()
  const [notificationsOpen, setNotificationsOpen] = useState(false)
  const [themePopoverOpen, setThemePopoverOpen] = useState(false)
  const [moreMenuOpen, setMoreMenuOpen] = useState(false)
  const [moreMenuTop, setMoreMenuTop] = useState(280)
  const [runningCount, setRunningCount] = useState(0)

  const notificationRef = useRef<HTMLDivElement>(null)
  const themePopRef = useRef<HTMLDivElement>(null)
  const moreRef = useRef<HTMLDivElement>(null)

  const { notifications, markAsRead, markAllAsRead, clearNotifications } = useNotificationStore()
  const unreadCount = notifications.filter((item) => !item.read).length

  const path = location.pathname
  const pageTitle = resolvePageTitle(path)
  const isEditRoute = path.startsWith('/browser/edit/')
  const showCreateEnvironment = path.startsWith('/browser/') && !isEditRoute

  const warmThemes = useMemo(() => themeConfigs.filter((item) => item.family === 'warm'), [])
  const coolThemes = useMemo(() => themeConfigs.filter((item) => item.family === 'cool'), [])

  const isMoreActive = useMemo(
    () =>
      moreToolItems.some((item) =>
        item.match ? item.match(path) : path === item.path || path.startsWith(`${item.path}/`),
      ),
    [path],
  )

  useEffect(() => {
    setMoreMenuOpen(false)
    setNotificationsOpen(false)
    setThemePopoverOpen(false)
  }, [path])

  useEffect(() => {
    const onPointerDown = (event: MouseEvent) => {
      const target = event.target as Node
      if (notificationRef.current && !notificationRef.current.contains(target)) {
        setNotificationsOpen(false)
      }
      if (themePopRef.current && !themePopRef.current.contains(target)) {
        setThemePopoverOpen(false)
      }
      if (moreRef.current && !moreRef.current.contains(target)) {
        setMoreMenuOpen(false)
      }
    }
    document.addEventListener('mousedown', onPointerDown)
    return () => document.removeEventListener('mousedown', onPointerDown)
  }, [])

  useEffect(() => {
    let active = true
    const refreshRunning = async () => {
      try {
        const list = await fetchBrowserProfiles()
        if (!active) return
        const count = list.filter((p) => normalizeBrowserRuntimeState(p) === 'running').length
        setRunningCount(count)
      } catch {
        // ignore in preview or offline mode
      }
    }

    void refreshRunning()
    const timer = window.setInterval(() => void refreshRunning(), 15_000)

    const runtime = (window as Window & {
      runtime?: { EventsOn?: (name: string, cb: () => void) => (() => void) | void }
    }).runtime
    const offStarted = runtime?.EventsOn?.('browser:instance:started', () => void refreshRunning())
    const offStopped = runtime?.EventsOn?.('browser:instance:stopped', () => void refreshRunning())
    const offCrashed = runtime?.EventsOn?.('browser:instance:crashed', () => void refreshRunning())

    return () => {
      active = false
      window.clearInterval(timer)
      if (typeof offStarted === 'function') offStarted()
      if (typeof offStopped === 'function') offStopped()
      if (typeof offCrashed === 'function') offCrashed()
    }
  }, [])

  const isItemActive = (item: RailItem) =>
    item.match ? item.match(path) : path === item.path || path.startsWith(`${item.path}/`)

  return (
    <div className="ui-v2 fish-ui">
      <div className="bp-app">
        {/* 方案 B+ · 64px 极细图标侧栏（Phosphor Duotone 柔和双色体系） */}
        <aside className="bp-rail" aria-label="主导航">
          <Link className="bp-brand-orb" to="/browser/list" title={`${projectConfig.name} · 回到环境矩阵`}>
            <BrandMarkIcon size={20} />
          </Link>

          <nav className="bp-rail-nav">
            {primaryRailItems.map((item) => {
              const Icon = item.icon
              const active = isItemActive(item)
              return (
                <Link
                  key={item.path}
                  to={item.path}
                  data-tip={item.label}
                  aria-label={item.label}
                  className={`bp-dock-btn${active ? ' active' : ''}`}
                >
                  <Icon size={19} weight={active ? 'duotone' : 'regular'} />
                </Link>
              )
            })}

            <div className="bp-rail-sep" />

            {automationRailItems.map((item) => {
              const Icon = item.icon
              const active = isItemActive(item)
              return (
                <Link
                  key={item.path}
                  to={item.path}
                  data-tip={item.label}
                  aria-label={item.label}
                  className={`bp-dock-btn${active ? ' active' : ''}`}
                >
                  <Icon size={19} weight={active ? 'duotone' : 'regular'} />
                </Link>
              )
            })}

            <div className="bp-rail-pop-wrap" ref={moreRef}>
              <button
                type="button"
                data-tip={moreMenuOpen ? undefined : '更多工具'}
                aria-label="更多工具"
                className={`bp-dock-btn${isMoreActive || moreMenuOpen ? ' active' : ''}`}
                onClick={(event) => {
                  const rect = event.currentTarget.getBoundingClientRect()
                  setMoreMenuTop(Math.min(rect.top, window.innerHeight - 330))
                  setMoreMenuOpen((open) => !open)
                }}
              >
                <DotsThree size={21} weight="bold" />
                {unreadCount > 0 ? <span className="bp-dock-badge">{unreadCount > 9 ? '9+' : unreadCount}</span> : null}
              </button>

              {moreMenuOpen ? (
                <div className="bp-rail-popover" style={{ top: moreMenuTop }}>
                  <div className="bp-rail-popover-title">更多工具与系统</div>
                  {moreToolItems.map((item) => {
                    const Icon = item.icon
                    const active = isItemActive(item)
                    return (
                      <Link
                        key={item.path}
                        to={item.path}
                        className={`bp-rail-popover-item${active ? ' active' : ''}`}
                      >
                        <Icon size={16} weight={active ? 'duotone' : 'regular'} />
                        <span>{item.label}</span>
                      </Link>
                    )
                  })}
                </div>
              ) : null}
            </div>
          </nav>

          <div className="bp-rail-foot">
            <Link
              to="/browser/list"
              className={`bp-live-badge${runningCount === 0 ? ' idle' : ''}`}
              title={runningCount > 0 ? `当前 ${runningCount} 个实例运行中` : '暂无运行中实例'}
            >
              <i />
              {runningCount}
            </Link>
            <button
              type="button"
              className="bp-dock-btn"
              data-tip={`切换主题（当前：${themeConfig.name}）`}
              aria-label="轮换主题配色"
              onClick={cycleTheme}
            >
              {isDark ? <Sun size={18} weight="duotone" /> : <MoonStars size={18} weight="duotone" />}
            </button>
            <Link
              to="/settings"
              data-tip="系统设置"
              aria-label="系统设置"
              className={`bp-dock-btn${path === '/settings' ? ' active' : ''}`}
            >
              <GearSix size={19} weight={path === '/settings' ? 'duotone' : 'regular'} />
            </Link>
          </div>
        </aside>

        {/* 主内容区 */}
        <main className="bp-main">
          <header className="bp-topbar">
            <span className="bp-brand-name">{projectConfig.name}</span>
            <span className="bp-route-pill">
              <i />
              {pageTitle}
            </span>

            {/* 方案 B+ · 8 套暖冷配色直切栏 */}
            <div className="bp-palette-bar" role="group" aria-label="暖冷配色切换">
              <span className="bp-pal-group">暖</span>
              {warmThemes.map((item) => (
                <button
                  key={item.id}
                  type="button"
                  title={`${item.name} · ${item.enName}`}
                  className={`bp-swatch-btn${theme === item.id ? ' active' : ''}`}
                  onClick={() => setTheme(item.id)}
                >
                  <span className="bp-sw-dot" style={{ background: item.swatches[0] }}>
                    <i style={{ background: item.swatches[2] }} />
                  </span>
                  <span className="bp-sw-label">{item.name}</span>
                </button>
              ))}
              <span className="bp-pal-sep" />
              <span className="bp-pal-group">冷</span>
              {coolThemes.map((item) => (
                <button
                  key={item.id}
                  type="button"
                  title={`${item.name} · ${item.enName}`}
                  className={`bp-swatch-btn${theme === item.id ? ' active' : ''}`}
                  onClick={() => setTheme(item.id)}
                >
                  <span className="bp-sw-dot" style={{ background: item.swatches[0] }}>
                    <i style={{ background: item.swatches[2] }} />
                  </span>
                  <span className="bp-sw-label">{item.name}</span>
                </button>
              ))}
            </div>

            <div className="bp-top-actions">
              <div className="fish-notification-wrap" ref={themePopRef}>
                <button
                  type="button"
                  className="bp-palette-compact-btn"
                  onClick={() => setThemePopoverOpen((open) => !open)}
                >
                  <Palette size={15} weight="duotone" />
                  <span>{themeConfig.name}</span>
                </button>
                {themePopoverOpen ? (
                  <div className="bp-theme-popover">
                    <div className="bp-theme-pop-group">
                      <div className="bp-theme-pop-label">
                        <span>暖色系 Warm</span>
                        <span>4 套</span>
                      </div>
                      <div className="bp-theme-pop-grid">
                        {warmThemes.map((item) => (
                          <button
                            key={item.id}
                            type="button"
                            className={`bp-theme-tile${theme === item.id ? ' active' : ''}`}
                            onClick={() => {
                              setTheme(item.id)
                              setThemePopoverOpen(false)
                            }}
                          >
                            <span className="bp-sw-dot" style={{ background: item.swatches[0] }}>
                              <i style={{ background: item.swatches[2] }} />
                            </span>
                            <span className="bp-theme-tile-meta">
                              <strong>{item.name}</strong>
                              <small>{item.mode === 'dark' ? '深色' : '浅色'}</small>
                            </span>
                          </button>
                        ))}
                      </div>
                    </div>
                    <div className="bp-theme-pop-group">
                      <div className="bp-theme-pop-label">
                        <span>冷色系 Cool</span>
                        <span>4 套</span>
                      </div>
                      <div className="bp-theme-pop-grid">
                        {coolThemes.map((item) => (
                          <button
                            key={item.id}
                            type="button"
                            className={`bp-theme-tile${theme === item.id ? ' active' : ''}`}
                            onClick={() => {
                              setTheme(item.id)
                              setThemePopoverOpen(false)
                            }}
                          >
                            <span className="bp-sw-dot" style={{ background: item.swatches[0] }}>
                              <i style={{ background: item.swatches[2] }} />
                            </span>
                            <span className="bp-theme-tile-meta">
                              <strong>{item.name}</strong>
                              <small>{item.mode === 'dark' ? '深色' : '浅色'}</small>
                            </span>
                          </button>
                        ))}
                      </div>
                    </div>
                  </div>
                ) : null}
              </div>

              <button
                type="button"
                className="bp-cmd-btn"
                title="快速启动环境 (Ctrl+K)"
                onClick={onOpenQuickLaunch}
              >
                <MagnifyingGlass size={15} weight="regular" />
                <span>快速启动</span>
                <kbd>Ctrl K</kbd>
              </button>

              <div className="fish-notification-wrap" ref={notificationRef}>
                <button
                  className="bp-circle-btn"
                  type="button"
                  title="异常与通知"
                  aria-label="异常与通知"
                  onClick={() => setNotificationsOpen((value) => !value)}
                >
                  <Bell size={16} weight={unreadCount > 0 ? 'duotone' : 'regular'} />
                </button>
                {unreadCount > 0 ? (
                  <span className="fish-notification-count">{unreadCount > 9 ? '9+' : unreadCount}</span>
                ) : null}
                {notificationsOpen ? (
                  <div className="fish-popover">
                    <div className="fish-popover-head">
                      <strong>异常与通知</strong>
                      <span className="fish-spacer" />
                      {unreadCount > 0 ? (
                        <button className="fish-mini-btn" type="button" onClick={markAllAsRead}>
                          全部已读
                        </button>
                      ) : null}
                      {notifications.length > 0 ? (
                        <button
                          className="fish-mini-icon"
                          type="button"
                          title="清空通知"
                          onClick={clearNotifications}
                        >
                          <Trash size={15} weight="regular" />
                        </button>
                      ) : null}
                    </div>
                    <div className="fish-popover-list">
                      {notifications.length === 0 ? (
                        <div className="fish-empty compact">
                          <strong>暂无通知</strong>
                          <span>新的异常和系统事件会显示在这里。</span>
                        </div>
                      ) : (
                        notifications.slice(0, 10).map((item) => (
                          <button
                            className="fish-notification"
                            type="button"
                            key={item.id}
                            onClick={() => markAsRead(item.id)}
                          >
                            <Bell size={15} weight="duotone" />
                            <span>
                              <strong>{item.title}</strong>
                              <small>{item.message}</small>
                            </span>
                          </button>
                        ))
                      )}
                    </div>
                    <div style={{ padding: '8px 10px 4px', borderTop: '1px solid var(--line)' }}>
                      <Link
                        to="/notifications"
                        className="bp-btn sm"
                        style={{ width: '100%', justifyContent: 'center' }}
                      >
                        打开通知中心
                      </Link>
                    </div>
                  </div>
                ) : null}
              </div>

              {showCreateEnvironment ? (
                <Link className="bp-primary-btn" to="/browser/edit/new">
                  <Plus size={14} weight="bold" />
                  <span>新建环境</span>
                </Link>
              ) : null}
            </div>
          </header>

          {children}
        </main>
      </div>
    </div>
  )
}
