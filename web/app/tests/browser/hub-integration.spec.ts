import { test, expect } from '@playwright/test'
import { fixtures, user } from './fixtures'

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
