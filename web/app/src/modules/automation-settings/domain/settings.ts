import type { components } from '@/shared/api/schema'
export type Settings = components['schemas']['AutomationSettings']
export type MessageTimeFormat = 'none' | 'full' | 'compact'

export const sparkMessageTemplates = [
  '续火花啦🔥',
  '今天也来续火花啦🔥',
  '每日一续，火花不熄🔥',
  '今日续火花打卡🔥',
  '滴——续上今天的火花🔥',
  '来续一下小火花，愿它一直亮着🔥',
  '续火花啦，愿你今天也有好心情🔥',
  '再忙也别忘了续火花，记得照顾好自己🔥',
  '保持联系，继续守护我们的小火花🔥',
] as const

function beijingParts(at: Date) {
  const parts = new Intl.DateTimeFormat('zh-CN', {
    timeZone: 'Asia/Shanghai',
    year: 'numeric',
    month: 'numeric',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
    hourCycle: 'h23',
  }).formatToParts(at)
  return Object.fromEntries(parts.map(({ type, value }) => [type, value]))
}

export function formatMessageTime(format: MessageTimeFormat, at: Date) {
  if (format === 'none') return ''
  const parts = beijingParts(at)
  if (format === 'compact') {
    return `${Number(parts.month)}月${Number(parts.day)}日 ${parts.hour}:${parts.minute}`
  }
  return `${parts.year}-${parts.month.padStart(2, '0')}-${parts.day.padStart(2, '0')} ${parts.hour}:${parts.minute}`
}

export function buildMessagePreview(message: string, format: MessageTimeFormat, at: Date) {
  if (!message.trim()) return ''
  const time = formatMessageTime(format, at)
  return time ? `${message}\n${time}` : message
}

export function validateMessage(message: string) {
  return message.trim() ? '' : '请填写自定义消息；附带时间不能单独作为发送内容'
}

export function validateTimes(times: string[]) {
  if (times.length > 2) return '最多设置两个发送时间'
  if (times.some((t) => !/^([01]\d|2[0-3]):[0-5]\d$/.test(t))) return '请填写完整的发送时间'
  if (times.length === 2) {
    const minutes = times.map((t) => Number(t.slice(0, 2)) * 60 + Number(t.slice(3)))
    const diff = Math.abs(minutes[0] - minutes[1])
    if (Math.min(diff, 1440 - diff) < 120) return '两个发送时间（含跨午夜）至少间隔两小时'
  }
  return ''
}
