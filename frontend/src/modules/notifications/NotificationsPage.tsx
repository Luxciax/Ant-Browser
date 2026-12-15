import { useEffect, useMemo, useState } from 'react'
import { ArrowRight, Bell, Check, Trash } from '../../ui-v2/fish/AppIcons'
import { Link } from 'react-router-dom'
import { notificationSourceLabels, notificationVisuals } from '../../shared/notifications/presentation'
import { NotificationMessage } from '../../shared/notifications/NotificationMessage'
import { useNotificationStore, type Notification } from '../../store/notificationStore'

type NotificationFilter = 'all' | 'unread' | 'error' | 'warning'

const filters: Array<{ value: NotificationFilter; label: string }> = [
  { value: 'all', label: '全部' },
  { value: 'unread', label: '未读' },
  { value: 'error', label: '错误' },
  { value: 'warning', label: '警告' },
]

function matchesFilter(notification: Notification, filter: NotificationFilter) {
  if (filter === 'unread') return !notification.read
  if (filter === 'error' || filter === 'warning') return notification.type === filter
  return true
}

export function NotificationsPage() {
  const { notifications, markAsRead, markAllAsRead, clearNotifications } = useNotificationStore()
  const [filter, setFilter] = useState<NotificationFilter>('all')

  useEffect(() => {
    markAllAsRead()
  }, [markAllAsRead])

  const unreadCount = notifications.filter((notification) => !notification.read).length
  const filterCounts = useMemo(
    () => ({
      all: notifications.length,
      unread: unreadCount,
      error: notifications.filter((notification) => notification.type === 'error').length,
      warning: notifications.filter((notification) => notification.type === 'warning').length,
    }),
    [notifications, unreadCount],
  )
  const filteredNotifications = useMemo(
    () => notifications.filter((notification) => matchesFilter(notification, filter)),
    [filter, notifications],
  )

  return (
    <div className="bp-content">
      <section className="bp-hero">
        <div>
          <h1>
            通知中心
            <em>{notifications.length}</em>
          </h1>
          <p>集中查看运行时异常、代理桥接告警、备份回执与前端事件记录。</p>
        </div>
        <div className="bp-kpi-strip">
          <div className="bp-kpi-pill"><span>全部</span><strong>{filterCounts.all}</strong></div>
          <div className={`bp-kpi-pill${filterCounts.error ? ' danger' : ''}`}><span>错误</span><strong>{filterCounts.error}</strong></div>
          <div className="bp-kpi-pill"><span>警告</span><strong>{filterCounts.warning}</strong></div>
          {unreadCount > 0 ? (
            <button type="button" className="bp-btn" onClick={markAllAsRead}>
              <Check size={14} weight="bold" />全部已读
            </button>
          ) : null}
          {notifications.length > 0 ? (
            <button type="button" className="bp-btn danger" onClick={clearNotifications}>
              <Trash size={15} weight="duotone" />清空通知
            </button>
          ) : null}
        </div>
      </section>

      <div className="bp-tabs" role="tablist" aria-label="通知筛选">
        {filters.map((item) => {
          const isActive = filter === item.value
          return (
            <button
              key={item.value}
              type="button"
              role="tab"
              aria-selected={isActive}
              aria-controls="notifications-list"
              className={isActive ? 'active' : ''}
              onClick={() => setFilter(item.value)}
            >
              {item.label}
              <span className="mono" style={{ marginLeft: 6, fontSize: 11, opacity: 0.78 }}>
                {filterCounts[item.value]}
              </span>
            </button>
          )
        })}
      </div>

      <section id="notifications-list" aria-live="polite">
        {filteredNotifications.length === 0 ? (
          <div className="bp-empty">
            <Bell size={24} weight="duotone" style={{ color: 'var(--muted)', marginBottom: 4 }} />
            <strong>{notifications.length === 0 ? '暂无系统通知' : '当前筛选下没有通知'}</strong>
            <span>新的实例异常、代理中断或备份结果会实时汇总到这里。</span>
          </div>
        ) : (
          <div className="bp-surface">
            <div className="bp-surface-body no-pad">
              {filteredNotifications.map((notification) => {
                const visual = notificationVisuals[notification.type]
                const Icon = visual.icon
                const sourceLabel = notification.source ? notificationSourceLabels[notification.source] : '系统'
                const pillTone =
                  notification.type === 'error'
                    ? 'danger'
                    : notification.type === 'warning'
                      ? 'warn'
                      : notification.type === 'success'
                        ? 'sage'
                        : ''

                return (
                  <article className="bp-list-row" key={notification.id} style={{ alignItems: 'flex-start', padding: '14px 18px' }}>
                    <span className={`flex h-9 w-9 shrink-0 items-center justify-center rounded-xl ${visual.iconBackground}`}>
                      <Icon className={`h-4 w-4 ${visual.iconClass}`} />
                    </span>
                    <div style={{ minWidth: 0, flex: 1, display: 'grid', gap: 5 }}>
                      <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
                        {!notification.read ? (
                          <span aria-label="未读" style={{ width: 7, height: 7, borderRadius: '50%', background: 'var(--red)', flexShrink: 0 }} />
                        ) : null}
                        <strong style={{ fontSize: 13.5, color: 'var(--text)' }}>{notification.title}</strong>
                        <span className={`bp-pill${pillTone ? ` ${pillTone}` : ''}`}>{sourceLabel}</span>
                        <time className="mono" style={{ fontSize: 11.5, color: 'var(--muted)' }} dateTime={notification.createdAt}>
                          {notification.time}
                        </time>
                      </div>
                      <NotificationMessage
                        message={notification.message}
                        context={notification.message.includes('备份') || notification.message.includes('OpenList') || notification.message.includes('S3') ? 'backup' : 'generic'}
                        className="max-w-4xl text-[var(--text-2)]"
                      />
                      {notification.action?.type === 'navigate' ? (
                        <div style={{ marginTop: 4 }}>
                          <Link
                            to={notification.action.path}
                            onClick={() => markAsRead(notification.id)}
                            className="bp-btn sm"
                          >
                            {notification.action.label}
                            <ArrowRight size={13} />
                          </Link>
                        </div>
                      ) : null}
                    </div>
                    {!notification.read ? (
                      <button
                        type="button"
                        className="bp-btn sm"
                        onClick={() => markAsRead(notification.id)}
                        aria-label={`标记为已读：${notification.title}`}
                      >
                        <Check size={13} />标记已读
                      </button>
                    ) : null}
                  </article>
                )
              })}
            </div>
          </div>
        )}
      </section>
    </div>
  )
}
