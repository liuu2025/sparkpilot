import { test, expect } from '@playwright/test'
import { account, fixtures } from './fixtures'

test('maintenance hints use advisory colors, hide completed deadlines and preserve credential errors', async ({ page }, testInfo) => {
  await fixtures(page, false)
  await page.setViewportSize({ width: 390, height: 844 })
  let state = 'suggested', credential = 'valid'
  await page.route('**/api/v1/douyin/accounts', route => route.fulfill({ json: {
    accounts: [{ ...account, credential: { ...account.credential, status: credential }, login_maintenance: {
      stage: 'first', state, due_at: state === 'completed' ? undefined : '2026-10-22T02:00:00Z', last_login_at: '2026-10-21T02:00:00Z',
    } }], account_limit: 2, remaining_slots: 0,
  } }))
  await page.goto('/accounts')
  const hint = page.locator('.maintenance-note')
  await expect(hint).toHaveAttribute('data-state', 'suggested')
  await expect(hint).toContainText('不影响任何功能')
  await expect(hint.getByRole('link', { name: '重新登录抖音号 →' })).toHaveAttribute('href', '/accounts/add?relogin_uid=dy-test')
  await hint.scrollIntoViewIfNeeded()
  await page.screenshot({ path: testInfo.outputPath('maintenance-mobile.png'), animations: 'disabled' })
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(391)
  state = 'completed'
  await page.reload()
  await expect(hint).toHaveAttribute('data-state', 'completed')
  await expect(hint).toContainText('无需重复操作')
  await expect(hint).not.toContainText('建议于')
  await expect(hint.getByRole('link')).toHaveCount(0)
  state = 'overdue'
  await page.setViewportSize({ width: 1280, height: 900 })
  await page.goto('/accounts/dy-test')
  const settingsHint = page.locator('#settings-credential .maintenance-note')
  await expect(settingsHint).toHaveAttribute('data-state', 'overdue')
  await page.evaluate(() => { document.documentElement.dataset.theme = 'dark' })
  await expect(settingsHint).toHaveCSS('background-color', 'rgb(73, 50, 28)')
  await page.screenshot({ path: testInfo.outputPath('maintenance-settings-dark.png'), fullPage: true, animations: 'disabled' })
  credential = 'invalid'
  await page.goto('/accounts')
  await expect(hint).toHaveCount(0)
})

test('a failed updated image keeps the help indicator unread', async ({ page }) => {
  await fixtures(page, false)
  let read = false
  await page.route('**/api/v1/support/updates', route => route.fulfill({ json: { revision: 2, seen_revision: 0, unread: true } }))
  await page.route('**/api/v1/support/contacts', route => route.fulfill({ json: { revision: 2, seen_revision: 0, unread: true, contacts: [{ id: 1, kind: 'qq_group', title: '新群二维码', summary: '', description: '', content_revision: 2, visible: true, has_image: true, image_version: 2, fields: [] }] } }))
  await page.route('**/api/v1/support/contacts/1/image?*', route => route.fulfill({ status: 404 }))
  await page.route('**/api/v1/support/read', route => { read = true; return route.fulfill({ json: {} }) })
  await page.goto('/me')
  const help = page.getByRole('button', { name: /帮助与反馈/ })
  await help.click()
  const image = page.getByRole('img', { name: '新群二维码' })
  await expect(image).toBeVisible()
  await expect.poll(() => image.evaluate((element: HTMLImageElement) => element.complete)).toBe(true)
  await expect(help.locator('.attention-dot')).toHaveCount(1)
  expect(read).toBe(false)
})

test('help indicator survives load failure, clears on successful view and leaves claimable offer notice', async ({ page }, testInfo) => {
  await fixtures(page, false)
  await page.setViewportSize({ width: 390, height: 844 })
  let fail = true, seen = 0, reads = 0
  await page.route('**/api/v1/subscription/offers', route => route.fulfill({ json: { offers: [{ id: 'offer', claimed: false }] } }))
  await page.route('**/api/v1/support/updates', route => route.fulfill({ json: { revision: 2, seen_revision: seen, unread: seen < 2 } }))
  await page.route('**/api/v1/support/contacts', route => fail
    ? route.fulfill({ status: 500, json: { error: 'test load failure' } })
    : route.fulfill({ json: { revision: 2, seen_revision: seen, unread: seen < 2, contacts: [{ id: 1, kind: 'other', title: '新的帮助说明', summary: '更新了使用说明', description: '帮助内容会保留，可以随时再次查看。', content_revision: 2, visible: true, has_image: false, image_version: 1, fields: [] }] } }))
  await page.route('**/api/v1/support/read', route => {
    expect(route.request().postDataJSON()).toEqual({ revision: 2 })
    reads++; seen = 2
    return route.fulfill({ json: { revision: 2, seen_revision: 2, unread: false } })
  })
  await page.goto('/me')
  const help = page.getByRole('button', { name: /帮助与反馈/ })
  await expect(help.locator('.attention-dot')).toBeVisible()
  await help.click()
  await expect(page.getByText('暂时无法读取联系方式')).toBeVisible()
  expect(reads).toBe(0)
  await page.getByRole('button', { name: 'Close this dialog' }).click()
  await expect(help.locator('.attention-dot')).toBeVisible()
  fail = false
  await help.click()
  await expect(page.getByText('帮助内容会保留，可以随时再次查看。')).toBeVisible()
  await expect(help.locator('.attention-dot')).toHaveCount(0)
  await expect(page.getByText('暂时无法读取联系方式')).toBeHidden()
  await page.screenshot({ path: testInfo.outputPath('help-mobile.png'), animations: 'disabled' })
  await page.getByRole('button', { name: 'Close this dialog' }).click()
  await expect(page.locator('.bottom-nav .attention-dot')).toBeVisible()
  await help.click()
  await expect(page.getByText('新的帮助说明')).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(391)
})
