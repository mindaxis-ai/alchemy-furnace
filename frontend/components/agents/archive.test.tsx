import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { NextIntlClientProvider } from 'next-intl'
import { afterEach, expect, it, vi } from 'vitest'
import zh from '@/messages/zh-CN.json'
import { put } from '@/services/api'
import { ArchivePicker, ArchiveSettings } from './archive'

const endpoint = 'http://127.0.0.1:17831/mcp'
vi.mock('@/services/api', () => ({
  get: vi.fn(async () => ({ endpoint, online: true, libraries: [{ id: 1, name: 'A' }, { id: 2, name: 'B' }] })),
  put: vi.fn(),
}))
afterEach(() => { cleanup(); vi.clearAllMocks(); vi.restoreAllMocks() })

it('selects multiple libraries in the draft without updating an existing agent', async () => {
  const change = vi.fn()
  render(<NextIntlClientProvider locale="zh-CN" messages={zh} timeZone="UTC">
    <ArchivePicker onChange={change} />
  </NextIntlClientProvider>)
  fireEvent.click(await screen.findByLabelText('A'))
  fireEvent.click(screen.getByLabelText('B'))
  expect(change).toHaveBeenLastCalledWith({ endpoint, kb_ids: [1, 2] })
  expect(put).not.toHaveBeenCalled()
})

it('saves only the selected libraries for this agent', async () => {
  render(<NextIntlClientProvider locale="zh-CN" messages={zh} timeZone="UTC">
    <ArchivePicker agentId="test" initial={{ endpoint, kb_ids: [1, 2] }} />
  </NextIntlClientProvider>)
  fireEvent.click(await screen.findByLabelText('A'))
  fireEvent.click(screen.getByText(zh.archiveBinding.save))
  expect(await screen.findByText(zh.archiveBinding.saved)).toBeVisible()
  expect(put).toHaveBeenCalledWith('/agents/test/archive', { endpoint, kb_ids: [2] })
})

it('keeps the previous endpoint when disconnect is cancelled', async () => {
  vi.spyOn(window, 'confirm').mockReturnValue(false)
  render(<NextIntlClientProvider locale="zh-CN" messages={zh} timeZone="UTC">
    <ArchiveSettings />
  </NextIntlClientProvider>)
  fireEvent.click(await screen.findByText(zh.archiveBinding.disconnect))
  expect(window.confirm).toHaveBeenCalled()
  expect(put).not.toHaveBeenCalled()
})
