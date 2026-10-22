import { test, expect } from '@playwright/test'
import { fixtures, user } from './fixtures'

test('hub paste keeps full messages and unknown standalone formats without switching sources', async ({ page }) => {
  await fixtures(page, false)
  await page.setViewportSize({ width: 390, height: 844 })
  const card = 'SH-ABCDEF-GHIJKL-MNOPQR-STUV27'
  const other = 'SH-ZYXWVU-TSRQPO-NMLKJI-HGFED2'
  const message = '祝你生活愉快，万事顺遂。'.repeat(20) + '\n卡密：' + card
  const submitted: string[] = []
  let localRequests = 0
  page.on('request', (request) => {
    if (/\/subscription\/(?:quota-)?redemptions$/.test(new URL(request.url()).pathname)) localRequests++
  })
  await page.route('**/api/v1/subscription/hub-redemptions', async (route) => {
    if (route.request().method() !== 'POST') return route.fulfill({ json: { enabled: true, records: [] } })
    const { code } = route.request().postDataJSON() as { code: string }
    submitted.push(code)
    if (code.includes(other)) return route.fulfill({ status: 400, json: { error: '识别到多张不同卡密，请仅保留一张后重试' } })
    if (code === '祝你生活愉快！') return route.fulfill({ status: 400, json: { error: '未能从内容中确定卡密，请只粘贴完整卡密' } })
    return route.fulfill({ json: { id: 'paste-request', state: 'credited', name: '模拟额度', amount: 100 } })
  })
  await page.goto('/subscription')
  await page.getByRole('button', { name: '兑换卡密', exact: false }).click()
  await page.getByLabel('卡密来源').selectOption('hub')
  const input = page.getByLabel('兑换卡密', { exact: true })
  const redeem = page.getByRole('button', { name: '立即兑换', exact: true })
  await expect(input).toHaveAttribute('maxlength', '4096')
  await expect(page.getByText(/支持粘贴完整卡密，或包含卡密的祝福语、说明/)).toBeVisible()
  await input.fill(message)
  await expect(input).toHaveValue(message)
  await redeem.click()
  await expect(input).toHaveValue('')
  await input.fill('future_1234.ABCD')
  await redeem.click()
  await expect(input).toHaveValue('')
  await input.fill('祝你生活愉快！')
  await redeem.click()
  await expect(page.getByText('未能从内容中确定卡密，请只粘贴完整卡密', { exact: true })).toBeVisible()
  await expect(input).toHaveValue('祝你生活愉快！')
  const multiple = card + '\n' + other
  await input.fill(multiple)
  await redeem.click()
  await expect(page.getByText('识别到多张不同卡密，请仅保留一张后重试', { exact: true })).toBeVisible()
  await expect(input).toHaveValue(multiple)
  await expect(page.getByLabel('卡密来源')).toHaveValue('hub')
  expect(submitted).toEqual([message, 'future_1234.ABCD', '祝你生活愉快！', multiple])
  expect(localRequests).toBe(0)
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(391)
})

test('local issuance remains available and hub redemption waits for local credit', async ({
  page,
}) => {
  await fixtures(page, false)
  await page.setViewportSize({ width: 390, height: 844 })
  let state = 'confirmed',
    submitted = false
  const record = () => ({ id: 'local-request-123', state, name: '中枢100条', amount: 100 })
  await page.route('**/api/v1/subscription/hub-redemptions', async (route) => {
    if (route.request().method() === 'POST') {
      expect(route.request().postDataJSON()).toEqual({ code: 'CENTER-123' })
      submitted = true
      await route.fulfill({ json: record() })
    } else await route.fulfill({ json: { enabled: true, records: submitted ? [record()] : [] } })
  })
  await page.goto('/subscription')
  await page.getByRole('button', { name: '兑换卡密', exact: false }).click()
  await page.getByLabel('卡密来源').selectOption('hub')
  await page.getByLabel('兑换卡密', { exact: true }).fill('CENTER-123')
  await page.getByRole('button', { name: '立即兑换', exact: true }).click()
  await expect(page.getByText('已兑换，到账待恢复', { exact: true })).toBeVisible()
  await expect(page.getByText('已到账', { exact: true })).toHaveCount(0)
  state = 'credited'
  await expect(page.getByText('已到账', { exact: true })).toBeVisible({ timeout: 10000 })
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(391)

  await fixtures(page)
  await page.goto('/admin/codes')
  await page.getByRole('button', { name: '生成卡密', exact: true }).click()
  await expect(page.getByRole('heading', { name: '生成卡密', exact: true })).toBeVisible()
  await page.goto('/admin/quota-codes')
  await expect(page.getByRole('button', { name: /生成/ }).first()).toBeVisible()
  await page.getByRole('button', { name: '中枢兑换记录', exact: true }).click()
  await expect(page.getByRole('heading', { name: '中枢兑换记录', exact: true })).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(391)
})

test('page verification keeps polling after displayed deadline to recover a verified result', async ({
  page,
}) => {
  await fixtures(page, false)
  let loggedIn = false,
    polls = 0
  const calls: string[] = []
  page.on('request', (request) => {
    const path = new URL(request.url()).pathname
    if (path === '/api/v1/auth/wechat/context' || path === '/api/v1/auth/wechat/attempts') calls.push(path)
  })
  await page.route('**/api/v1/auth/me', (route) =>
    route.fulfill({
      status: loggedIn ? 200 : 401,
      json: loggedIn ? { ...user, role: 'user' } : { error: '未登录' },
    }),
  )
  await page.route('**/api/v1/auth/wechat/attempts', (route) =>
    route.fulfill({
      json: {
        id: 'attempt-a',
        purpose: 'login',
        status: 'pending',
        code: '',
        expires_at: new Date(Date.now() - 1000).toISOString(),
        poll_after_ms: 1500,
      },
    }),
  )
  await page.route('**/api/v1/auth/wechat/attempts/attempt-a', (route) => {
    polls++
    loggedIn = true
    return route.fulfill({
      json: {
        id: 'attempt-a',
        purpose: 'login',
        status: 'verified',
        code: '',
        expires_at: new Date(Date.now() - 1000).toISOString(),
        poll_after_ms: 1500,
        user: { ...user, role: 'user' },
      },
    })
  })
  await page.goto('/login')
  await page.getByRole('button', { name: '网页获取验证码', exact: true }).click()
  await page.getByRole('button', { name: '获取微信验证码', exact: true }).click()
  await expect(page).toHaveURL(/\/accounts$/, { timeout: 10000 })
  expect(polls).toBe(1)
  expect(calls).toEqual(['/api/v1/auth/wechat/context', '/api/v1/auth/wechat/attempts'])
})

test('universal login recovers a completely lost response without consuming another code', async ({ page }) => {
  await fixtures(page, false)
  let loggedIn = false, submitted = false, reads = 0, consumes = 0
  const calls: string[] = []
  await page.route('**/api/v1/auth/me', (route) => route.fulfill({ status: loggedIn ? 200 : 401, json: loggedIn ? { ...user, role: 'user' } : { error: '未登录' } }))
  await page.route('**/api/v1/auth/wechat/context', (route) => { calls.push('context'); return route.fulfill({ status: 204 }) })
  await page.route('**/api/v1/auth/wechat/code-login', (route) => {
    if (route.request().method() === 'POST') { calls.push('consume'); consumes++; submitted = true; return route.abort('failed') }
    if (!submitted) return route.fulfill({ json: { attempt: null } })
    reads++; loggedIn = reads > 1
    return route.fulfill({ json: { attempt: { id: 'universal-original', purpose: 'login', status: loggedIn ? 'verified' : 'pending', code: '', expires_at: new Date(Date.now() + 60000).toISOString(), poll_after_ms: 1500 } } })
  })
  await page.goto('/login')
  await page.getByLabel('公众号验证码', { exact: true }).fill('012345')
  await page.getByRole('button', { name: '验证并登录', exact: true }).click()
  await expect(page).toHaveURL(/\/accounts$/, { timeout: 15000 })
  expect(consumes).toBe(1)
  expect(calls).toEqual(['context', 'consume'])
})
