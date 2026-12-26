import { describe, expect, it, vi } from 'vitest'
import { createBodyScrollLock } from './bodyScrollLock'

function createFakeDOM(initialScrollY = 0) {
  const htmlClasses = new Set<string>()
  const bodyClasses = new Set<string>()
  const bodyStyle: Record<string, string> = {
    position: '',
    top: '',
    left: '',
    right: '',
    width: '',
  }
  const scrollTo = vi.fn()
  const makeClassList = (set: Set<string>) => ({
    add: (name: string) => set.add(name),
    remove: (name: string) => set.delete(name),
    contains: (name: string) => set.has(name),
  })
  vi.stubGlobal('document', {
    documentElement: { classList: makeClassList(htmlClasses) },
    body: { classList: makeClassList(bodyClasses), style: bodyStyle },
  })
  vi.stubGlobal('window', {
    scrollY: initialScrollY,
    pageYOffset: initialScrollY,
    scrollTo,
  })
  return { htmlClasses, bodyClasses, bodyStyle, scrollTo }
}

describe('createBodyScrollLock', () => {
  it('locks html/body with fixed offset and restores scroll on unlock', () => {
    const dom = createFakeDOM(320)
    const lock = createBodyScrollLock()

    lock.lock()
    lock.lock() // idempotent
    expect(dom.htmlClasses.has('modal-open')).toBe(true)
    expect(dom.bodyClasses.has('modal-open')).toBe(true)
    expect(dom.bodyStyle.position).toBe('fixed')
    expect(dom.bodyStyle.top).toBe('-320px')

    lock.unlock()
    expect(dom.htmlClasses.has('modal-open')).toBe(false)
    expect(dom.bodyClasses.has('modal-open')).toBe(false)
    expect(dom.bodyStyle.position).toBe('')
    expect(dom.scrollTo).toHaveBeenCalledWith(0, 320)
  })

  it('keeps scroll locked until all stacked modals unlock', () => {
    const dom = createFakeDOM(180)
    const outer = createBodyScrollLock()
    const inner = createBodyScrollLock()

    outer.lock()
    inner.lock()
    inner.unlock()
    inner.unlock() // extra unlock must not underflow
    expect(dom.bodyClasses.has('modal-open')).toBe(true)
    expect(dom.bodyStyle.position).toBe('fixed')

    outer.unlock()
    expect(dom.bodyClasses.has('modal-open')).toBe(false)
    expect(dom.scrollTo).toHaveBeenCalledWith(0, 180)
  })
})
