import { get, post } from './api'

export interface DesktopDiagnostics {
  timestamp: number
  log_dir: string
  app_log: string
  python_log: string
  python_engine: 'ok' | 'down' | 'unknown'
  go_gateway?: 'ok'
}

export function getDiagnostics(): Promise<DesktopDiagnostics> {
  return get<DesktopDiagnostics>('/system/diagnostics')
}

export function restartDesktopServices(): Promise<void> {
  return post<void>('/desktop/services/restart')
}

export function getDesktopRestartState(): Promise<'pending' | 'ready' | 'failed'> {
  return get('/desktop/services/status')
}

export function openDesktopRecovery(): void {
  const platform = sessionStorage.getItem('alchemy_desktop_platform')
  if (platform === 'darwin') window.location.assign('wails://wails/')
  if (platform === 'windows') window.location.assign('http://wails.localhost/')
}
