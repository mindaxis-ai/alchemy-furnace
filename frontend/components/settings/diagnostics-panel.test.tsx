import { cleanup, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { getDesktopRestartState, restartDesktopServices } from '@/services/diagnosticsService'
import { DiagnosticsPanel } from '@/components/settings/diagnostics-panel'
import { PROMPT_DEBUG_STORAGE_KEY } from '@/lib/prompt-debug-pref'

vi.mock('next-intl', () => ({ useTranslations: () => (key: string) => key }))
vi.mock('@/services/api', () => ({ isDesktop: () => true }))
vi.mock('@/services/diagnosticsService', () => ({
  getDiagnostics: vi.fn().mockResolvedValue({
    timestamp: 1,
    log_dir: '/logs',
    app_log: '/logs/app.log',
    python_log: '/logs/python.log',
    python_engine: 'ok',
    go_gateway: 'ok',
  }),
  getDesktopRestartState: vi.fn().mockResolvedValue('ready'),
  restartDesktopServices: vi.fn().mockResolvedValue(undefined),
  openDesktopRecovery: vi.fn(),
}))
vi.mock('@/lib/diagnostics/recent-api-failures', () => ({ listApiFailures: () => [] }))

describe('DiagnosticsPanel prompt debug control', () => {
  beforeEach(() => {
    const values = new Map<string, string>()
    Object.defineProperty(window, 'localStorage', {
      configurable: true,
      value: {
        getItem: (key: string) => values.get(key) ?? null,
        setItem: (key: string, value: string) => values.set(key, value),
        removeItem: (key: string) => values.delete(key),
        clear: () => values.clear(),
      },
    })
  })
  afterEach(() => cleanup())

  it('keeps restart disabled while waiting and confirms both services are available', async () => {
    const user = userEvent.setup()
    render(<DiagnosticsPanel />)

    const restart = await screen.findByRole('button', { name: 'restart' })
    await user.click(restart)
    expect(screen.getByRole('button', { name: 'restarting' })).toBeDisabled()
    expect(restartDesktopServices).toHaveBeenCalledTimes(1)
    expect(await screen.findByText('restarted', {}, { timeout: 3000 })).toBeVisible()
    expect(getDesktopRestartState).toHaveBeenCalled()
    expect(screen.getAllByText('running')).toHaveLength(2)
  })

  it('lets users show and hide run records and remembers the choice', async () => {
    const user = userEvent.setup()
    const view = render(<DiagnosticsPanel />)

    const toggle = await screen.findByRole('switch', { name: 'runLogLabel' })
    expect(toggle).toHaveAttribute('aria-checked', 'false')
    await user.click(toggle)
    expect(toggle).toHaveAttribute('aria-checked', 'true')

    view.unmount()
    render(<DiagnosticsPanel />)
    const persisted = await screen.findByRole('switch', { name: 'runLogLabel' })
    expect(persisted).toHaveAttribute('aria-checked', 'true')
    await user.click(persisted)
    expect(persisted).toHaveAttribute('aria-checked', 'false')
  })

  it('starts off and persists the opt-in toggle', async () => {
    const user = userEvent.setup()
    render(<DiagnosticsPanel />)

    const toggle = await waitFor(() => screen.getByRole('switch', { name: 'promptDebugLabel' }))
    expect(toggle).toHaveAttribute('aria-checked', 'false')
    expect(toggle.querySelector('span')).toHaveClass('left-0.5', 'h-5', 'w-5')

    await user.click(toggle)

    expect(toggle).toHaveAttribute('aria-checked', 'true')
    expect(window.localStorage.getItem(PROMPT_DEBUG_STORAGE_KEY)).toBe('true')
  })
})
