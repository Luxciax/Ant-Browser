import { Check } from 'lucide-react'
import clsx from 'clsx'
import { useTheme, themeConfigs } from '../theme'

interface ThemeSwitcherProps {
  className?: string
}

export function ThemeSwitcher({ className }: ThemeSwitcherProps) {
  const { theme, setTheme } = useTheme()

  return (
    <div className={clsx('space-y-4', className)}>
      <div className="grid grid-cols-2 sm:grid-cols-4 gap-3">
        {themeConfigs.map((config) => {
          const isActive = theme === config.id
          const [bg, surface, accent] = config.swatches

          return (
            <button
              key={config.id}
              type="button"
              onClick={() => setTheme(config.id)}
              className={clsx(
                'group relative flex flex-col items-center gap-2 p-2.5 rounded-xl border-2 transition-all duration-200',
                isActive
                  ? 'border-[var(--color-accent)] bg-[var(--color-accent-muted)]'
                  : 'border-[var(--color-border-default)] hover:border-[var(--color-border-strong)] bg-[var(--color-bg-surface)]'
              )}
              title={config.description}
            >
              <div
                className="w-full aspect-[4/3] rounded-lg overflow-hidden border border-black/10"
                style={{ backgroundColor: bg }}
              >
                <div className="w-1/5 h-full float-left" style={{ backgroundColor: surface }}>
                  <div className="w-2/3 h-1 mt-2 mx-auto rounded-full" style={{ backgroundColor: accent }} />
                  <div className="mt-2 mx-1 space-y-1">
                    <div className="h-0.5 rounded-full bg-black/10" />
                    <div className="h-0.5 rounded-full bg-black/10" />
                  </div>
                </div>
                <div className="p-1.5">
                  <div className="h-1 w-1/2 rounded-full bg-black/10 mb-1.5" />
                  <div className="grid grid-cols-2 gap-1">
                    <div className="h-3 rounded-sm" style={{ backgroundColor: surface }} />
                    <div className="h-3 rounded-sm" style={{ backgroundColor: surface }} />
                  </div>
                </div>
              </div>

              <span
                className={clsx(
                  'text-xs font-medium transition-colors',
                  isActive ? 'text-[var(--color-text-primary)]' : 'text-[var(--color-text-secondary)]'
                )}
              >
                {config.name}
              </span>

              {isActive && (
                <div className="absolute -top-1.5 -right-1.5 w-5 h-5 rounded-full bg-[var(--color-accent)] flex items-center justify-center shadow-sm">
                  <Check className="w-3 h-3 text-[var(--color-text-inverse)]" />
                </div>
              )}
            </button>
          )
        })}
      </div>

      <p className="text-xs text-[var(--color-text-muted)] text-center">
        {themeConfigs.find((c) => c.id === theme)?.description}
      </p>
    </div>
  )
}
