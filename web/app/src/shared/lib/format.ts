export function dateTime(value?: string, compact = false) {
  if (!value) return '—'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return '—'
  return new Intl.DateTimeFormat('zh-CN', {
    timeZone: 'Asia/Shanghai',
    ...(compact ? {} : { year: 'numeric' }),
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    ...(compact ? {} : { second: '2-digit' }),
    hour12: false,
  }).format(date)
}
export function duration(ms?: number) {
  if (ms === undefined) return '—'
  return ms < 1000
    ? '<1秒'
    : ms < 60000
      ? Math.round(ms / 1000) + '秒'
      : Math.floor(ms / 60000) + '分' + Math.round((ms % 60000) / 1000) + '秒'
}
export function errorText(error: unknown) {
  return error instanceof Error ? error.message : '操作未完成，请重试'
}
export function dateRange(days: number) {
  const day = new Intl.DateTimeFormat('en-CA', {
    timeZone: 'Asia/Shanghai',
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
  }).format(new Date())
  const end = new Date(day + 'T00:00:00+08:00')
  const start = new Date(end.getTime() - (days - 1) * 86400000)
  return {
    created_from: start.toISOString(),
    created_to: new Date(end.getTime() + 86400000).toISOString(),
  }
}
