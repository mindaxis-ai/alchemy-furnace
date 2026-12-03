'use client'

import type { ReactNode } from 'react'

export function AgentCapabilitySection({ icon, title, description, actions, children }: {
  icon: ReactNode
  title: string
  description: string
  actions?: ReactNode
  children: ReactNode
}) {
  return (
    <section className="dao-card mb-6 p-5">
      <div className="flex flex-wrap items-start justify-between gap-x-4 gap-y-3">
        <div className="min-w-0">
          <h2 className="flex items-center gap-2 font-serif text-base font-bold text-gold">
            <span aria-hidden className="shrink-0 text-sage [&_svg]:size-4">{icon}</span>
            {title}
          </h2>
          <p className="mt-1 text-sm leading-relaxed text-muted-foreground">{description}</p>
        </div>
        {actions && <div className="flex flex-wrap items-center gap-2">{actions}</div>}
      </div>
      {children}
    </section>
  )
}

export function AgentCapabilitySwitch({ label, checked, disabled, onChange }: {
  label: string
  checked: boolean
  disabled?: boolean
  onChange: (checked: boolean) => void
}) {
  return (
    <button type="button" role="switch" aria-label={label} aria-checked={checked} disabled={disabled}
      onClick={() => onChange(!checked)}
      className="inline-flex shrink-0 items-center gap-2 rounded-full text-xs text-muted-foreground focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-ring disabled:opacity-50">
      <span className={`flex h-5 w-9 items-center rounded-full border px-0.5 motion-safe:transition-colors ${checked ? 'border-sage/50 bg-sage/30' : 'border-border bg-muted'}`}>
        <span className={`size-3.5 rounded-full motion-safe:transition-transform ${checked ? 'translate-x-4 bg-sage' : 'bg-muted-foreground/60'}`} />
      </span>
    </button>
  )
}
