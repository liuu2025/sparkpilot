const positions = new Map<string, { window: number; table: number }>()
let restoring = ''
export function savePosition(path: string) {
  positions.set(path, {
    window: window.scrollY,
    table: document.querySelector('[data-scroll-container]')?.scrollTop || 0,
  })
}
export function prepareRestore(path: string) {
  restoring = path
}
export function restorePosition() {
  if (!restoring) return
  const value = positions.get(restoring)
  if (!value) {
    restoring = ''
    return
  }
  if (document.querySelector('.state-panel .spin')) return
  window.scrollTo({ top: value.window, behavior: 'instant' })
  const table = document.querySelector('[data-scroll-container]')
  if (table) table.scrollTop = value.table
  restoring = ''
}
