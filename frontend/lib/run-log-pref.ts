export const RUN_LOG_STORAGE_KEY = 'alchemy.runLog'
export const RUN_LOG_CHANGE_EVENT = 'alchemy:run-log-change'

export function getRunLogEnabled(): boolean {
  if (typeof window === 'undefined') return false
  try {
    return window.localStorage.getItem(RUN_LOG_STORAGE_KEY) === 'true'
  } catch {
    return false
  }
}

export function setRunLogEnabled(enabled: boolean): void {
  if (typeof window === 'undefined') return
  try {
    window.localStorage.setItem(RUN_LOG_STORAGE_KEY, String(enabled))
    window.dispatchEvent(new CustomEvent<boolean>(RUN_LOG_CHANGE_EVENT, { detail: enabled }))
  } catch {
    // localStorage 在隐私模式不可用时保持默认关闭。
  }
}

export function subscribeRunLog(onChange: () => void): () => void {
  const onStorage = (event: StorageEvent) => {
    if (event.key === RUN_LOG_STORAGE_KEY) onChange()
  }
  window.addEventListener('storage', onStorage)
  window.addEventListener(RUN_LOG_CHANGE_EVENT, onChange)
  return () => {
    window.removeEventListener('storage', onStorage)
    window.removeEventListener(RUN_LOG_CHANGE_EVENT, onChange)
  }
}

export const getDefaultRunLogEnabled = () => false
