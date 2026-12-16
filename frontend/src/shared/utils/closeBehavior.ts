export type CloseBehaviorPreference = 'ask' | 'minimize' | 'quit-app-only' | 'quit-all'

const CLOSE_BEHAVIOR_STORAGE_KEY = 'ant-browser:close-behavior'
const CLOSE_BEHAVIOR_EVENT = 'ant-browser:close-behavior-changed'

const VALID_PREFERENCES = new Set<CloseBehaviorPreference>([
  'ask',
  'minimize',
  'quit-app-only',
  'quit-all',
])

export const CLOSE_BEHAVIOR_OPTIONS: Array<{
  value: CloseBehaviorPreference
  label: string
  description: string
}> = [
  { value: 'ask', label: '每次关闭时询问（默认）', description: '弹出确认窗口，自由选择托盘最小化或退出方式' },
  { value: 'minimize', label: '直接最小化到托盘', description: '隐藏主窗口到系统托盘，保持浏览器后台运行' },
  { value: 'quit-app-only', label: '直接仅退出应用', description: '退出主控程序，保留已打开的浏览器实例' },
  { value: 'quit-all', label: '直接退出应用与浏览器', description: '关闭所有运行中实例并完全退出程序' },
]

export function getCloseBehaviorPreference(): CloseBehaviorPreference {
  try {
    const raw = window.localStorage.getItem(CLOSE_BEHAVIOR_STORAGE_KEY)
    if (raw && VALID_PREFERENCES.has(raw as CloseBehaviorPreference)) {
      return raw as CloseBehaviorPreference
    }
  } catch {
    // ignore storage errors
  }
  return 'ask'
}

export function setCloseBehaviorPreference(value: CloseBehaviorPreference): void {
  const safeValue: CloseBehaviorPreference = VALID_PREFERENCES.has(value) ? value : 'ask'
  try {
    window.localStorage.setItem(CLOSE_BEHAVIOR_STORAGE_KEY, safeValue)
  } catch {
    // ignore storage errors
  }
  window.dispatchEvent(new CustomEvent<CloseBehaviorPreference>(CLOSE_BEHAVIOR_EVENT, { detail: safeValue }))
}

export function subscribeCloseBehaviorPreference(
  listener: (value: CloseBehaviorPreference) => void,
): () => void {
  const handler = (event: Event) => {
    const custom = event as CustomEvent<CloseBehaviorPreference>
    listener(custom.detail || getCloseBehaviorPreference())
  }
  window.addEventListener(CLOSE_BEHAVIOR_EVENT, handler)
  return () => window.removeEventListener(CLOSE_BEHAVIOR_EVENT, handler)
}
