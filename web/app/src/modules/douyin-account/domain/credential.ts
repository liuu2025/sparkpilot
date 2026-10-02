export function credentialBlocksAutomation(status: string) {
  return status === 'invalid' || status === 'mismatch' || status === 'checking'
}

export function credentialPauseMessage(status: string) {
  if (status === 'invalid') return '登录已失效，自动发送已暂停；重新登录后会自动恢复。'
  if (status === 'mismatch') return '登录账号不匹配，自动发送已暂停；请重新登录正确的抖音号。'
  if (status === 'checking') return '正在检测登录状态，发送任务暂时等待。'
  return ''
}

export function automaticSendingText(enabled: boolean, credentialStatus: string) {
  if (!enabled) return '自动发送已关闭'
  if (credentialStatus === 'invalid') return '自动发送已开启，因登录失效已暂停'
  if (credentialStatus === 'mismatch') return '自动发送已开启，因账号不匹配已暂停'
  if (credentialStatus === 'checking') return '自动发送已开启，正在等待登录检测'
  return '自动发送已开启'
}
