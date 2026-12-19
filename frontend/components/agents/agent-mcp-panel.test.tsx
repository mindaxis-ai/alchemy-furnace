import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { NextIntlClientProvider } from 'next-intl'
import { afterEach, expect, it, vi } from 'vitest'
import zh from '@/messages/zh-CN.json'
import en from '@/messages/en.json'
import { openExternalUrl } from '@/services/systemService'
import { put } from '@/services/api'
import { AgentMCPPanel } from './agent-mcp-panel'

vi.mock('@/services/api', () => ({ get: vi.fn(async () => ({ config: null })), put: vi.fn(), del: vi.fn() }))
vi.mock('@/services/systemService', () => ({ openExternalUrl: vi.fn() }))
afterEach(() => { cleanup(); vi.clearAllMocks() })

it.each([zh, en])('shows the archive guide without changing the connection', async messages => {
  const t = messages.agentMCP
  render(<NextIntlClientProvider locale={messages === zh ? 'zh-CN' : 'en'} messages={messages} timeZone="UTC">
    <AgentMCPPanel agentId="fixture" />
  </NextIntlClientProvider>)
  const input = screen.getByLabelText(t.endpoint)
  await waitFor(() => expect(input).toBeEnabled())
  fireEvent.change(input, { target: { value: 'http://127.0.0.1:17831/mcp/2' } })
  const button = screen.getByRole('button', { name: t.archive.name })
  expect(button).toHaveAttribute('aria-expanded', 'false')
  fireEvent.click(button)
  expect(screen.getByText(/archive_search.*archive_read/)).toBeVisible()
  expect(openExternalUrl).not.toHaveBeenCalled()
  vi.mocked(openExternalUrl).mockRejectedValueOnce(new Error('offline'))
  fireEvent.click(screen.getByRole('button', { name: t.archive.download }))
  const url = 'https://github.com/mindaxis-ai/the-archive/releases/latest'
  expect(openExternalUrl).toHaveBeenCalledWith(url)
  expect(await screen.findByRole('alert')).toHaveTextContent(url)
  fireEvent.click(button)
  expect(screen.queryByRole('alert')).toBeNull()
  expect(input).toHaveValue('http://127.0.0.1:17831/mcp/2')
  expect(put).not.toHaveBeenCalled()
})
