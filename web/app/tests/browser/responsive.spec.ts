import { test, expect } from '@playwright/test'
import { fixtures, run } from './fixtures'
const paths = [
  '/accounts',
  '/accounts/dy-test',
  '/accounts/add',
  '/runs',
  '/runs/run-test',
  '/queue',
  '/me',
  '/subscription',
  '/admin',
  '/admin/runs',
  '/admin/users',
  '/admin/accounts',
  '/admin/accounts/dy-test',
  '/admin/bindings',
  '/admin/audit',
  '/admin/packages',
  '/admin/codes',
  '/admin/quota-codes',
  '/admin/hub-redemptions',
  '/admin/quota',
  '/admin/authorization',
]
for (const width of [360, 390, 430, 1365]) {
  test('all pages fit ' + width, async ({ page }) => {
    await page.setViewportSize({ width, height: width < 768 ? 844 : 1000 })
    await fixtures(page)
    const errors: string[] = []
    page.on('pageerror', (e) => errors.push(e.message))
    for (const path of paths) {
      await page.goto(path)
      await expect(page.locator('h1')).toBeVisible()
      await expect(page.locator('.state-panel .spin')).toHaveCount(0)
      const overflow = await page.evaluate(() => ({
        body: document.documentElement.scrollWidth,
        view: window.innerWidth,
      }))
      expect(overflow.body, path).toBeLessThanOrEqual(overflow.view + 1)
      if (path === '/runs' || path === '/runs/run-test' || path === '/accounts')
        await page.screenshot({
          path: 'test-results/' + width + '-' + path.replaceAll('/', '-') + '.png',
          fullPage: width < 768,
        })
    }
    expect(errors).toEqual([])
  })
}
test('quota management keeps daily settings and reveals permanent quota actions by layer', async ({ page }) => {
  await fixtures(page)
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto('/admin/quota')
  await expect(page.getByRole('heading', { name: '每日免费额度', exact: true })).toBeVisible()
  await page.getByRole('button', { name: '永久额度', exact: true }).click()
  await expect(page.getByRole('button', { name: '额度发放', exact: true })).toBeVisible()
  await expect(page.getByRole('button', { name: '额度记录', exact: true })).toBeVisible()
  await page.getByRole('button', { name: '全部现有普通用户', exact: false }).click()
  await expect(page.getByText('当前预计 3 人', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: '额度记录', exact: true }).click()
  await page.getByRole('button', { name: '批量发放', exact: true }).click()
  await expect(page.locator('.mobile-records').getByText('100001', { exact: true })).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(391)
})
test('320px fallback, landscape, and filters', async ({ page }) => {
  await fixtures(page)
  for (const size of [
    { width: 320, height: 740 },
    { width: 844, height: 390 },
    { width: 768, height: 1024 },
  ]) {
    await page.setViewportSize(size)
    await page.goto('/admin/runs')
    await page.getByRole('button', { name: '筛选', exact: true }).click()
    await expect(page.getByLabel('触发方式')).toBeVisible()
    expect(
      await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth),
    ).toBeLessThanOrEqual(1)
  }
})
test('pagination, detail navigation and unknown result stay distinct', async ({ page }) => {
  await fixtures(page)
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto('/runs?douyin_uid=dy-test')
  await expect(page.locator('.mobile-records .record-card')).toHaveCount(10)
  await page.getByRole('button', { name: '下一页', exact: true }).click()
  await expect(page).toHaveURL(/page=2/)
  await page.locator('.mobile-records .record-card').first().getByRole('link').click()
  await expect(page.getByText('结果未知 1', { exact: false }).first()).toBeVisible()
  await page.getByRole('button', { name: '结果未知', exact: true }).click()
  await expect(page.locator('.target-card')).toHaveCount(1)
  await page.getByRole('link', { name: '← 返回' }).click()
  await expect(page).toHaveURL(/page=2/)
})
test('account scoped administrator runs keep their scope and return path', async ({ page }) => {
  await fixtures(page)
  await page.setViewportSize({ width: 1365, height: 900 })
  await page.goto('/admin/users?query=100001')
  await page.getByRole('link', { name: '账号运行记录' }).click()
  await expect(page).toHaveURL(/owner_account=100000/)
  await expect(page).toHaveURL(/scope=account/)
  await expect(page.getByRole('heading', { name: '账号运行记录' })).toBeVisible()
  await expect(page.getByText('仅查看平台账号 100000 管理的所有抖音号运行记录。')).toBeVisible()

  await page.getByRole('button', { name: '筛选', exact: true }).click()
  await page.getByRole('button', { name: '重置', exact: true }).click()
  await expect(page).toHaveURL(/owner_account=100000/)
  await expect(page).toHaveURL(/scope=account/)

  await page.locator('.records-panel .desktop-table tbody tr').first().getByRole('link').click()
  await page.getByRole('link', { name: '← 返回账号运行记录' }).click()
  await expect(page).toHaveURL(/owner_account=100000/)
  await page.getByRole('link', { name: '← 返回平台账号' }).click()
  await expect(page).toHaveURL(/\/admin\/users\?query=100001/)
})
test('task queue lives under profile without a duplicate desktop navigation entry', async ({
  page,
}) => {
  await fixtures(page, false)
  await page.setViewportSize({ width: 1365, height: 900 })
  await page.goto('/accounts')
  await expect(page.locator('.sidebar').getByRole('link', { name: '任务队列' })).toHaveCount(0)
  await page.goto('/me')
  await page.getByRole('link', { name: '任务队列' }).click()
  await expect(page.getByRole('heading', { name: '任务队列', exact: true })).toBeVisible()
  await expect(page.getByRole('link', { name: '← 返回我的' })).toBeVisible()
})
test('regular user cannot open admin route', async ({ page }) => {
  await fixtures(page, false)
  await page.goto('/admin/runs')
  await expect(page).toHaveURL(/\/accounts$/)
  await expect(page.getByRole('link', { name: '管理中心' })).toHaveCount(0)
})
test('claimable package reminder follows the user path and clears after claiming', async ({
  page,
}) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await fixtures(page, false)
  let claimed = false
  await page.route('**/api/v1/subscription/offers', async (route) => {
    await route.fulfill({
      contentType: 'application/json',
      body: JSON.stringify({
        offers: [
          {
            id: 'offer',
            name: '月度体验套餐',
            validity_type: 'duration',
            duration_days: 30,
            claim_start_at: run.created_at,
            claim_end_at: '2026-12-30T00:00:00Z',
            claimed,
          },
        ],
      }),
    })
  })
  await page.route('**/api/v1/subscription/offers/offer/claim', async (route) => {
    claimed = true
    await route.fulfill({ status: 201, contentType: 'application/json', body: '{}' })
  })

  await page.goto('/me')
  const mainNavigation = page.getByRole('navigation', { name: '主导航' })
  await expect(mainNavigation.getByRole('link', { name: '我的，有可领取套餐' })).toBeVisible()
  const subscriptionLink = page.getByRole('link', { name: /我的套餐/ })
  await expect(subscriptionLink.locator('.attention-dot')).toBeVisible()
  await subscriptionLink.click()
  const offersSection = page.getByRole('button', { name: /可领取套餐/ })
  await expect(offersSection.locator('.attention-dot')).toBeVisible()
  await offersSection.click()
  await page.getByRole('button', { name: '领取套餐', exact: true }).click()
  await expect(mainNavigation.getByRole('link', { name: '我的' })).toBeVisible()
  await expect(page.locator('.attention-dot')).toHaveCount(0)
})
test('administrator mobile navigation exposes management as a root destination', async ({
  page,
}) => {
  await page.setViewportSize({ width: 320, height: 740 })
  await fixtures(page)
  await page.goto('/accounts')
  const navigation = page.getByRole('navigation', { name: '主导航' })
  await expect(navigation.getByRole('link')).toHaveCount(3)
  expect(await navigation.getByRole('link').allTextContents()).toEqual([
    '抖音号',
    '管理中心',
    '我的',
  ])
  await navigation.getByRole('link', { name: '管理中心' }).click()
  await expect(page).toHaveURL(/\/admin$/)
  await expect(navigation.getByRole('link', { name: '管理中心' })).toHaveClass(/selected/)
  await page.goto('/me')
  await expect(page.locator('main').getByRole('link', { name: /管理中心/ })).toHaveCount(0)
})
test('global theme control follows system, cycles, and persists', async ({ page }) => {
  await page.emulateMedia({ colorScheme: 'dark' })
  await fixtures(page, false)
  await page.goto('/accounts')
  const root = page.locator('html')
  const toggle = page.getByRole('button', { name: /当前外观/ })
  await expect(root).toHaveAttribute('data-theme-preference', 'system')
  await expect(root).toHaveAttribute('data-theme', 'dark')
  await expect(toggle).toHaveAttribute('aria-label', /跟随系统/)

  await toggle.click()
  await expect(root).toHaveAttribute('data-theme-preference', 'light')
  await expect(root).toHaveAttribute('data-theme', 'light')
  await expect(root).toHaveCSS('color-scheme', 'light only')
  await expect(page.locator('meta[name="color-scheme"]')).toHaveAttribute('content', 'only light')
  await expect(page.getByText('已切换为浅色模式')).toBeVisible()

  await toggle.click()
  await expect(root).toHaveAttribute('data-theme-preference', 'dark')
  await expect(root).toHaveAttribute('data-theme', 'dark')
  await page.reload()
  await expect(root).toHaveAttribute('data-theme-preference', 'dark')
  await expect(root).toHaveAttribute('data-theme', 'dark')

  await toggle.click()
  await expect(root).toHaveAttribute('data-theme-preference', 'system')
  await page.emulateMedia({ colorScheme: 'light' })
  await expect(root).toHaveAttribute('data-theme', 'light')
})
test('dark theme covers settings and Element Plus confirmation', async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem('sparkpilot-theme', 'dark'))
  await page.setViewportSize({ width: 390, height: 844 })
  await fixtures(page, false)
  await page.goto('/accounts/dy-test')
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
  await expect(page.locator('textarea')).toBeVisible()
  const colors = await page.evaluate(() => ({
    body: getComputedStyle(document.body).backgroundColor,
    panel: getComputedStyle(document.querySelector('.panel')!).backgroundColor,
    input: getComputedStyle(document.querySelector('textarea')!).backgroundColor,
  }))
  expect(colors.body).not.toBe('rgb(246, 248, 251)')
  expect(colors.panel).not.toBe('rgb(255, 255, 255)')
  expect(colors.input).not.toBe('rgb(255, 255, 255)')

  await page
    .getByRole('button', { name: /测试发送/ })
    .first()
    .click()
  await page.getByRole('button', { name: '测试发送', exact: true }).last().click()
  const dialog = page.locator('.el-message-box')
  await expect(dialog).toBeVisible()
  expect(await dialog.evaluate((node) => getComputedStyle(node).backgroundColor)).toBe(
    'rgb(37, 45, 64)',
  )
  await page.waitForTimeout(350)
  await page.screenshot({ path: 'test-results/390-dark-settings-confirm.png' })
  await page.getByRole('button', { name: '取消' }).click()
})
test('dark theme keeps key mobile pages readable and contained', async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem('sparkpilot-theme', 'dark'))
  await page.setViewportSize({ width: 390, height: 844 })
  await fixtures(page)
  const darkPaths = ['/accounts', '/runs', '/runs/run-test', '/me', '/admin/users', '/admin/audit']
  const errors: string[] = []
  page.on('pageerror', (error) => errors.push(error.message))
  for (const path of darkPaths) {
    await page.goto(path)
    await expect(page.locator('h1')).toBeVisible()
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth - window.innerWidth,
    )
    expect(overflow, path).toBeLessThanOrEqual(1)
  }
  await page.screenshot({ path: 'test-results/390-dark-admin-audit.png', fullPage: true })
  await page.setViewportSize({ width: 1365, height: 1000 })
  await page.goto('/admin/users')
  await expect(page.locator('h1')).toBeVisible()
  await expect(page.getByRole('cell').filter({ hasText: '100 条' })).toBeVisible()
  expect(
    await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth),
  ).toBeLessThanOrEqual(1)
  await page.screenshot({ path: 'test-results/1365-dark-admin-users.png', fullPage: true })
  expect(errors).toEqual([])
})
test('administrator credential checks require confirmation', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await fixtures(page)
  await page.goto('/admin/accounts')
  await page.getByRole('button', { name: '检测登录凭证' }).click()
  const dialog = page.locator('.el-message-box')
  await expect(dialog).toBeVisible()
  await expect(dialog).toContainText('确认检测登录凭证')
  await expect(page.getByText(/确认检测抖音号/)).toBeVisible()
  await page.getByRole('button', { name: '取消' }).click()
  await expect(dialog).toBeHidden()
})
test('support contacts are available from profile and subscription', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await fixtures(page, false)
  await page.goto('/me')
  await page.getByRole('button', { name: '帮助与反馈' }).click()
  await expect(page.getByRole('dialog', { name: '官方联系方式' })).toBeVisible()
  await page.getByRole('button', { name: /Sparkpilot 官方交流群/ }).click()
  await expect(page.getByText('123456789', { exact: true })).toBeVisible()
  await expect(page.getByRole('button', { name: /点击放大/ })).toBeVisible()
  await page.waitForTimeout(350)
  await page.screenshot({ path: 'test-results/390-support-group.png' })
  await page.getByRole('button', { name: '复制群号' }).click()
  await expect(page.getByText('群号已复制')).toBeVisible()
  await page.getByRole('button', { name: /点击放大/ }).click()
  await expect(page.getByRole('dialog', { name: 'Sparkpilot 官方交流群图片' })).toBeVisible()
  await expect(page.getByAltText('Sparkpilot 官方交流群图片原图')).toBeVisible()
  await page.screenshot({ path: 'test-results/390-support-group-full.png' })
  await page.keyboard.press('Escape')
  await expect(page.getByRole('dialog', { name: '官方QQ群二维码' })).toBeHidden()

  await page.goto('/subscription')
  await page.getByRole('button', { name: /套餐与使用帮助/ }).click()
  await page.getByRole('button', { name: '查看官方联系方式' }).click()
  await expect(page.getByRole('dialog', { name: '官方联系方式' })).toBeVisible()
  expect(
    await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth),
  ).toBeLessThanOrEqual(1)
})
test('card codes stay hidden until requested and complete messages can be redeemed', async ({
  page,
}) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await fixtures(page)
  await page.goto('/admin/codes')
  await expect(
    page.locator('strong:visible').filter({ hasText: 'SPK-••••-••••-••••-8T3R' }),
  ).toBeVisible()
  await expect(page.getByText('SPK-7K9M-H2QF-ABCD-8T3R')).toHaveCount(0)
  await page.getByRole('button', { name: '显示卡密' }).click()
  await expect(
    page.locator('strong:visible').filter({ hasText: 'SPK-7K9M-H2QF-ABCD-8T3R' }),
  ).toBeVisible()
  await page.getByRole('button', { name: '隐藏卡密' }).click()
  await expect(page.getByText('SPK-7K9M-H2QF-ABCD-8T3R')).toHaveCount(0)
  await page.getByRole('button', { name: '复制给用户' }).click()
  await expect(page.getByText('已复制完整卡密及兑换说明')).toBeVisible()

  await page.getByRole('button', { name: '额度卡密', exact: true }).click()
  await expect(page).toHaveURL(/\/admin\/quota-codes$/)
  await expect(
    page
      .getByRole('tablist', { name: '额度卡密管理内容' })
      .getByRole('button', { name: '卡密记录' }),
  ).toBeVisible()
  await expect(
    page.locator('strong:visible').filter({ hasText: 'SPQ-••••-••••-••••-8T3R' }),
  ).toBeVisible()

  await page.goto('/subscription')
  await page.getByRole('button', { name: /兑换卡密/ }).click()
  await page
    .getByLabel('兑换卡密')
    .fill('这是一个30天套餐卡密：SPK-7K9M-H2QF-ABCD-8T3R。可以整段复制兑换。')
  await page.getByRole('button', { name: '立即兑换' }).click()
  await expect(page.getByText('套餐卡密兑换成功')).toBeVisible()
  await page
    .getByLabel('兑换卡密')
    .fill('这是一个100条永久额度卡密：SPQ-7K9M-H2QF-ABCD-8T3R。可以整段复制兑换。')
  await page.getByRole('button', { name: '立即兑换' }).click()
  await expect(page.getByText('兑换成功，已增加 100 条永久额度')).toBeVisible()
})
test('mobile card management stays compact and uses the themed date time picker', async ({
  page,
}) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await page.addInitScript(() => localStorage.setItem('sparkpilot-theme', 'dark'))
  await fixtures(page)
  await page.goto('/admin/codes')
  await expect(page.getByRole('heading', { name: '生成卡密' })).toBeHidden()
  await page.getByRole('button', { name: '筛选' }).click()
  await expect(page.getByLabel('创建开始时间')).toBeVisible()
  await page.getByLabel('创建开始时间').click()
  const dialog = page.getByRole('dialog', { name: '设置创建开始时间' })
  await expect(dialog).toBeVisible()
  const colors = await dialog.locator('section').evaluate((element) => {
    const style = getComputedStyle(element)
    return { color: style.color, background: style.backgroundColor }
  })
  expect(colors).toEqual({ color: 'rgb(237, 241, 250)', background: 'rgb(32, 39, 56)' })
})
test('mobile subscription uses accordions and exposes expired package history', async ({
  page,
}) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await fixtures(page, false)
  await page.goto('/subscription')
  await expect(page.getByLabel('兑换卡密')).toBeHidden()
  await expect(page.locator('.history-panel')).toBeHidden()
  await page.getByRole('button', { name: /兑换卡密/ }).click()
  await expect(page.getByLabel('兑换卡密')).toBeVisible()
  await page.getByRole('button', { name: /兑换卡密/ }).click()
  await expect(page.getByLabel('兑换卡密')).toBeHidden()
  await page.getByRole('button', { name: /套餐记录/ }).click()
  await expect(page.locator('.history-panel')).toBeVisible()
  await expect(
    page.locator('.history-list .record-card').filter({ hasText: '已结束' }),
  ).toBeVisible()
  await expect(page.getByRole('button', { name: '已结束 1', exact: true })).toBeVisible()
})
test('administrator can inspect package activities and claimed users on mobile', async ({
  page,
}) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await fixtures(page)
  await page.goto('/admin/packages')
  const deliveryMethods = page.locator('.delivery-options')
  const direct = deliveryMethods.getByRole('button', { name: /直接发放/ })
  const activityOption = deliveryMethods.getByRole('button', { name: /创建领取活动/ })
  await expect(direct).toContainText('指定账号生效')
  await expect(activityOption).toContainText('用户自行领取')
  const [directBox, activityBox] = await Promise.all([
    direct.boundingBox(),
    activityOption.boundingBox(),
  ])
  expect(directBox?.y).toBe(activityBox?.y)
  await page.getByRole('button', { name: '活动管理', exact: true }).click()
  await expect(page.getByRole('heading', { name: '活动管理' })).toBeVisible()
  await expect(page.getByLabel('活动名称')).toBeVisible()
  const activity = page.locator('.mobile-records .record-card').filter({ hasText: '月度体验套餐' })
  await expect(activity).toBeVisible()
  await expect(activity.getByText('已领取 1 人')).toBeVisible()
  await activity.getByRole('link', { name: '查看活动和领取用户' }).click()
  await expect(page.getByRole('heading', { name: '已领取用户' })).toBeVisible()
  await expect(page.locator('.mobile-records').getByText('100001', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: '撤回领取' }).click()
  await expect(page.getByText(/撤回只阻止后续领取，不影响这些账号已有的套餐/)).toBeVisible()
  await page.getByRole('button', { name: '取消' }).click()
})
test('mobile run history exposes a compact page-size selector', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await fixtures(page)
  await page.goto('/admin/runs')
  await expect(page.getByLabel('每页数量')).toBeVisible()
  await expect(page.getByLabel('每页数量')).toHaveValue('10')
  await expect(page.getByLabel('每页数量').locator('option')).toContainText([
    '10 条/页',
    '20 条/页',
    '30 条/页',
    '50 条/页',
    '100 条/页',
  ])
})
test('desktop record-heavy tables use a larger adaptive viewport', async ({ page }) => {
  await page.setViewportSize({ width: 1365, height: 1000 })
  await fixtures(page)
  for (const path of [
    '/admin/runs',
    '/admin/codes',
    '/admin/users',
    '/admin/packages?view=records',
  ]) {
    await page.goto(path)
    const table = page.locator('.records-panel .table-scroll').first()
    await expect(table).toBeVisible()
    await expect
      .poll(() => table.evaluate((element) => parseFloat(getComputedStyle(element).maxHeight)))
      .toBeGreaterThanOrEqual(600)
  }
})
test('mobile settings use clear quotas, wheel time selection, and separate confirmations', async ({
  page,
}) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await fixtures(page, false)
  await page.goto('/accounts/dy-test')
  const usageSection = page.getByRole('button', { name: /今日发送与额度/ })
  await expect(usageSection).toBeVisible()
  await usageSection.click()
  await expect(page.getByText('7/10', { exact: true })).toBeVisible()
  await expect(page.getByText('100 条', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: /自动发送/ }).click()
  await expect(page.getByText('当前未开启')).toBeVisible()
  await expect(page.getByText('请记得开启自动发送')).toBeVisible()
  await expect(page.getByText('系统不会按你设置的时间创建新的发送任务')).toBeVisible()

  await page.getByRole('button', { name: /发送内容/ }).click()
  await expect(page.getByText('发送消息预览')).toBeVisible()
  await expect(page.locator('.message-bubble')).toContainText(/每天问候一下\n\d{4}-\d{2}-\d{2}/)
  await page.getByRole('button', { name: '使用续火花模板' }).click()
  await expect(page.getByLabel('自定义消息')).toHaveValue('续火花啦🔥')
  await page.getByRole('radio', { name: /简洁时间/ }).click()
  await expect(page.locator('.message-bubble')).toContainText(/续火花啦🔥\n\d{1,2}月\d{1,2}日/)
  await page.getByRole('button', { name: '恢复原内容' }).click()
  await expect(page.getByLabel('自定义消息')).toHaveValue('每天问候一下')
  await page.getByRole('radio', { name: /完整时间/ }).click()

  await page
    .getByRole('button', { name: /测试发送/ })
    .first()
    .click()
  await expect(page.getByText('会真实发送消息')).toBeVisible()
  await expect(page.getByText('不再限制每日测试次数', { exact: false })).toBeVisible()
  await page.getByRole('button', { name: '测试发送', exact: true }).last().click()
  await expect(page.getByText('发送失败也不会返还额度')).toBeVisible()
  await page.getByRole('button', { name: '取消' }).click()

  await page.getByRole('button', { name: /每日发送时间/ }).click()
  await page.getByRole('button', { name: '时间 1' }).click()
  const dialog = page.getByRole('dialog', { name: '时间 1' })
  await expect(dialog.getByText('24小时制 · 北京时间 · 精确到分钟')).toBeVisible()
  await page.screenshot({ path: 'test-results/390-time-wheel.png' })
  await dialog.getByRole('button', { name: '45', exact: true }).click()
  await dialog.getByRole('button', { name: '确认时间' }).click()
  await expect(page.getByRole('button', { name: '时间 1' })).toContainText('09:45')
  await page.screenshot({ path: 'test-results/390-settings-usage.png', fullPage: true })
})
test('login fits small screen and keeps code flow explicit', async ({ page }) => {
  await page.setViewportSize({ width: 360, height: 740 })
  await page.emulateMedia({ colorScheme: 'dark' })
  await page.route('**/api/v1/auth/me', (r) =>
    r.fulfill({ status: 401, json: { error: '请登录' } }),
  )
  await page.route('**/api/v1/auth/local-test-accounts', (route) =>
    route.fulfill({ json: { accounts: [] } }),
  )
  await page.route('**/api/v1/auth/wechat/attempts', (route) =>
    route.fulfill({
      status: 201,
      json: {
        id: 'attempt-copy-test',
        purpose: 'login',
        code: '203358',
        status: 'pending',
        expires_at: '2099-10-02T09:55:00Z',
        poll_after_ms: 60000,
      },
    }),
  )
  await page.route('**/api/v1/auth/wechat/attempts/attempt-copy-test', (route) =>
    route.fulfill({
      json: {
        id: 'attempt-copy-test',
        purpose: 'login',
        code: '203358',
        status: 'pending',
        expires_at: '2099-10-02T09:55:00Z',
        poll_after_ms: 60000,
      },
    }),
  )
  await page.goto('/login')
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
  await expect(page.getByRole('button', { name: /当前外观：跟随系统/ })).toBeVisible()
  await expect(page.getByText('请先关注公众号「云钥助手」')).toBeVisible()
  await expect(page.getByAltText('微信公众号云钥助手二维码')).toBeVisible()
  await expect(page.getByRole('link', { name: '查看公众号云钥助手二维码大图' })).toBeVisible()
  await expect(page.getByText('在微信中搜索「云钥助手」并关注公众号')).toBeVisible()
  await expect(page.getByRole('button', { name: '公众号获取验证码' })).toHaveClass(/active/)
  await page.getByRole('button', { name: '网页获取验证码' }).click()
  await expect(page.getByRole('button', { name: '获取微信验证码' })).toBeVisible()
  expect(
    await page.locator('.login-form').evaluate((node) => getComputedStyle(node).backgroundColor),
  ).not.toBe('rgb(255, 255, 255)')
  expect(
    await page
      .getByRole('link', { name: '查看公众号云钥助手二维码大图' })
      .evaluate((node) => getComputedStyle(node).backgroundColor),
  ).toBe('rgb(255, 255, 255)')
  expect(
    await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth),
  ).toBeLessThanOrEqual(1)
  await page.screenshot({ path: 'test-results/360-login.png', fullPage: true })
  await page.getByRole('button', { name: '获取微信验证码' }).click()
  await expect(page.getByText('203358')).toBeVisible()
  await page.getByRole('button', { name: '复制验证码' }).click()
  await expect(page.getByRole('button', { name: '验证码已复制' })).toBeVisible()
  await page.reload()
  await page.getByRole('button', { name: '网页获取验证码' }).click()
  await expect(page.getByText('203358')).toBeVisible()
})

test('official account code can be entered without exposing a platform number', async ({
  page,
}) => {
  await page.setViewportSize({ width: 360, height: 740 })
  await page.route('**/api/v1/auth/me', (route) =>
    route.fulfill({ status: 401, json: { error: '请登录' } }),
  )
  await page.route('**/api/v1/auth/local-test-accounts', (route) =>
    route.fulfill({ json: { accounts: [] } }),
  )
  await page.route('**/api/v1/auth/wechat/code-login', (route) =>
    route.fulfill({ status: 401, json: { error: '验证码无效、已过期或已经使用' } }),
  )
  await page.goto('/login')
  await page.getByLabel('公众号验证码').fill('123456')
  await page.getByRole('button', { name: '验证并登录' }).click()
  await expect(page.getByRole('alert')).toContainText('验证码无效、已过期或已经使用')
  await expect(page.getByText('100000')).toHaveCount(0)
  await expect(page.getByText('本机开发账号登录')).toHaveCount(0)
})
