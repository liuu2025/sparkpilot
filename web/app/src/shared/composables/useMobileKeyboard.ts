import { onMounted, onBeforeUnmount } from 'vue'

export function useMobileKeyboard() {
  let baseline = 0
  function focused() {
    baseline = Math.max(window.innerHeight, window.visualViewport?.height || 0)
  }
  function update() {
    const editing = document.activeElement?.matches('input,textarea,[contenteditable=true]')
    const height = window.visualViewport?.height || window.innerHeight
    document.documentElement.toggleAttribute(
      'data-keyboard',
      Boolean(editing && baseline - height > 150),
    )
  }
  function blurred() {
    document.documentElement.removeAttribute('data-keyboard')
  }
  onMounted(() => {
    document.addEventListener('focusin', focused)
    document.addEventListener('focusout', blurred)
    window.visualViewport?.addEventListener('resize', update)
  })
  onBeforeUnmount(() => {
    document.removeEventListener('focusin', focused)
    document.removeEventListener('focusout', blurred)
    window.visualViewport?.removeEventListener('resize', update)
    blurred()
  })
}
