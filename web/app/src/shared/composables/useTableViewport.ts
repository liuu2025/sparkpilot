import { onMounted, onBeforeUnmount } from 'vue'
// Desktop tables consume the remaining viewport; mobile cards scroll naturally.
export function useTableViewport() {
  let observer: MutationObserver | undefined,
    resize: ResizeObserver | undefined,
    frame = 0
  function measure() {
    cancelAnimationFrame(frame)
    frame = requestAnimationFrame(() => {
      document.querySelectorAll<HTMLElement>('.table-scroll').forEach((table) => {
        const footer =
          table.closest('.records-panel')?.querySelector('.pagination')?.getBoundingClientRect()
            .height || 74
        const room = Math.max(
          220,
          window.innerHeight - table.getBoundingClientRect().top - footer - 24,
        )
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
