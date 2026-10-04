import { describe, it, expect } from 'vitest'
import {
  buildMessagePreview,
  formatMessageTime,
  sparkMessageTemplates,
  validateMessage,
  validateTimes,
} from './settings'
describe('daily minute schedules', () => {
  it('accepts one time and exactly two hours across midnight', () => {
    expect(validateTimes(['09:30'])).toBe('')
    expect(validateTimes(['23:00', '01:00'])).toBe('')
  })
  it('rejects short gaps, duplicates and more than two times', () => {
    expect(validateTimes(['23:30', '00:30'])).not.toBe('')
    expect(validateTimes(['09:00', '09:00'])).not.toBe('')
    expect(validateTimes(['01:00', '05:00', '09:00'])).not.toBe('')
  })
})

describe('message templates and preview', () => {
  const at = new Date('2026-10-02T10:30:00Z')

  it('keeps the approved template order', () => {
    expect(sparkMessageTemplates).toHaveLength(9)
    expect(sparkMessageTemplates[0]).toBe('续火花啦🔥')
    expect(sparkMessageTemplates[8]).toBe('保持联系，继续守护我们的小火花🔥')
  })

  it('formats Beijing time without an extra label', () => {
    expect(formatMessageTime('full', at)).toBe('2026-10-02 18:30')
    expect(formatMessageTime('compact', at)).toBe('10月2日 18:30')
    expect(buildMessagePreview('续火花啦🔥', 'full', at)).toBe(
      '续火花啦🔥\n2026-10-02 18:30',
    )
    expect(buildMessagePreview('续火花啦🔥', 'none', at)).toBe('续火花啦🔥')
  })

  it('requires a message body even when a time suffix is selected', () => {
    expect(validateMessage('')).not.toBe('')
    expect(validateMessage('  \n\t')).not.toBe('')
    expect(validateMessage('续火花啦🔥')).toBe('')
    expect(buildMessagePreview('', 'full', at)).toBe('')
    expect(buildMessagePreview('  \n', 'compact', at)).toBe('')
  })
})
