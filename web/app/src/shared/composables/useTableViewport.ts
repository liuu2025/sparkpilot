import { onMounted, onBeforeUnmount } from 'vue'

// Desktop main tables may grow to show more rows before they start scrolling.
// Their content still determines the actual height, so short lists do not gain blank space.
export function useTableViewport() {
  let observer: MutationObserver | undefined,
    resize: ResizeObserver | undefined,
    frame = 0
  function measure() {
    cancelAnimationFrame(frame)
    frame = requestAnimationFrame(() => {
      document.querySelectorAll<HTMLElement>('.table-scroll').forEach((table) => {
        const panel = table.closest('.records-panel')
        const footer = panel?.querySelector('.pagination')?.getBoundingClientRect().height || 74
        const available = window.innerHeight - table.getBoundingClientRect().top - footer - 24
        const compact = panel?.hasAttribute('data-compact-table')
        const room = compact
          ? Math.max(220, available)
          : Math.min(820, Math.max(600, window.innerHeight * 0.65, available))
        table.style.setProperty('--table-room', room + 'px')
      })
    })
  }
  onMounted(() => {
    const root = document.querySelector('main')
    if (!root) return
    observer = new MutationObserver(measure)
    observer.observe(root, { childList: true, subtree: true })
    resize = new ResizeObserver(measure)
    resize.observe(root)
    window.addEventListener('resize', measure)
    measure()
  })
  onBeforeUnmount(() => {
    observer?.disconnect()
    resize?.disconnect()
    window.removeEventListener('resize', measure)
    cancelAnimationFrame(frame)
  })
}
