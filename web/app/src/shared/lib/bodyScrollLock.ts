let lockCount = 0
let savedScrollY = 0
let previousStyles: {
  position: string
  top: string
  left: string
  right: string
  width: string
} | null = null

function applyLock() {
  savedScrollY = window.scrollY || window.pageYOffset || 0
  previousStyles = {
    position: document.body.style.position,
    top: document.body.style.top,
    left: document.body.style.left,
    right: document.body.style.right,
    width: document.body.style.width,
  }
  document.documentElement.classList.add('modal-open')
  document.body.classList.add('modal-open')
  document.body.style.position = 'fixed'
  document.body.style.top = `-${savedScrollY}px`
  document.body.style.left = '0'
  document.body.style.right = '0'
  document.body.style.width = '100%'
}

function releaseLock() {
  document.documentElement.classList.remove('modal-open')
  document.body.classList.remove('modal-open')
  if (previousStyles) {
    document.body.style.position = previousStyles.position
    document.body.style.top = previousStyles.top
    document.body.style.left = previousStyles.left
    document.body.style.right = previousStyles.right
    document.body.style.width = previousStyles.width
    previousStyles = null
  }
  const restoreY = savedScrollY
  savedScrollY = 0
  if (typeof window.scrollTo === 'function') {
    window.scrollTo(0, restoreY)
  }
}

export function createBodyScrollLock() {
  let active = false
  return {
    lock() {
      if (active) return
      active = true
      if (lockCount === 0) applyLock()
      lockCount++
    },
    unlock() {
      if (!active) return
      active = false
      lockCount = Math.max(0, lockCount - 1)
      if (lockCount === 0) releaseLock()
    },
  }
}
