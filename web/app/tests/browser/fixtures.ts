import type { Page } from '@playwright/test'
export const user = {
  id: 'admin',
  account: '100000',
  role: 'admin',
  status: 'active',
  lifecycle_no: 1,
}
export const account = {
  identity: {
    uid: 'dy-test',
    douyin_id: 'synthetic-douyin-001',
    nickname: '合成测试账号 · 超长名称的移动端显示检查',
  },
  automatic_sending_enabled: false,
  credential: { status: 'valid', checked_at: '2026-09-29T04:00:00Z' },
}
export const targets = Array.from({ length: 75 }, (_, i) => ({
  display_name: i === 0 ? '好友备注很长的测试名称以及群聊名称'.repeat(4) : '置顶会话 ' + (i + 1),
  conversation_type: (i % 2) + 1,
  snapshot_index: i,
  status: i === 1 ? 'send_unknown' : i === 2 ? 'send_failed' : 'sent',
  fast_scan_seen: true,
  locate_method: i < 5 ? 'precise_fallback' : 'fast_scan',
  locate_attempts: 1,
  send_attempts: 1,
  updated_at: '2026-09-29T04:15:30Z',
  sent_at: i > 2 ? '2026-09-29T04:15:30Z' : undefined,
  timing: { total_elapsed_ms: 2000 },
  errors:
    i === 2
      ? [
          {
            code: 'input_failed',
            phase: 'input',
            message: '未找到消息输入区域，错误描述可能很长。'.repeat(5),
            occurred_at: '2026-09-29T04:15:30Z',
            screenshot_url: '/api/v1/error-screenshots/test',
          },
        ]
      : [],
}))
export const run = {
  id: 'run-test',
  display_id: 'R-20260929-ABCDEF',
  account_nickname: account.identity.nickname,
  account_douyin_id: account.identity.douyin_id,
  owner_platform_account: '100000',
  owner_state: 'active',
  binding_id: 7,
  owner_lifecycle_no: 1,
  mode: 'send',
  source: 'test',
  status: 'completed_with_errors',
  created_at: '2026-09-29T04:15:02Z',
  started_at: '2026-09-29T04:15:03Z',
  finished_at: '2026-09-29T04:15:30Z',
  snapshot_target_count: 75,
  selected_target_count: 75,
  skipped_daily_limit_count: 0,
  verified_count: 73,
  failed_count: 1,
  unknown_count: 1,
  pending_count: 0,
  method_counts: { fast_scan: 70, precise_fallback: 5, not_started: 0 },
  daily_targets_used_before: 0,
  daily_targets_used_after: 75,
  timing: { page_ready_elapsed_ms: 14000, processing_elapsed_ms: 13000, total_elapsed_ms: 28000 },
  targets: [],
}
export async function fixtures(page: Page, admin = true) {
  await page.route('**/api/v1/**', async (route) => {
    const url = new URL(route.request().url()),
      path = url.pathname,
      limit = Number(url.searchParams.get('limit') || 20),
      offset = Number(url.searchParams.get('offset') || 0)
    let data: unknown = {}
    if (path === '/api/v1/auth/me') data = { ...user, role: admin ? 'admin' : 'user' }
    else if (path.endsWith('/automation/runs/summary'))
      data = {
        total: 153,
        completed: 145,
        with_errors: 6,
        active: 2,
        selected: 3210,
        success: 3190,
        failed: 12,
        unknown: 8,
        dry_verified: 2,
        fast_scan: 3000,
        precise_fallback: 210,
      }
    else if (path.endsWith('/automation/runs'))
      data = {
        runs: Array.from({ length: Math.min(limit, 153 - offset) }, (_, i) => ({
          ...run,
          id: 'run-' + (offset + i),
          display_id: 'R-20260929-' + (offset + i),
        })),
        total: 153,
      }
    else if (/\/runs\/[^/]+\/targets$/.test(path)) {
      const group = url.searchParams.get('group')
      const rows = targets.filter(
        (t) =>
          !group ||
          (group === 'failed' && t.status === 'send_failed') ||
          (group === 'unknown' && t.status === 'send_unknown') ||
          (group === 'success' && t.status === 'sent'),
      )
      data = { targets: rows.slice(offset, offset + limit), total: rows.length, offset, limit }
    } else if (/\/runs\/[^/]+$/.test(path)) data = run
    else if (path.endsWith('/douyin/accounts') && path.includes('/admin/'))
      data = {
        accounts: [
          {
            ...account,
            owner_platform_account: '100001',
            management_order: 1,
            created_at: run.created_at,
          },
        ],
        total: 1,
      }
    else if (path.endsWith('/douyin/accounts'))
      data = { accounts: [account], account_limit: 2, remaining_slots: 1 }
    else if (path.endsWith('/admin/douyin/accounts/dy-test'))
      data = { ...account, owner_platform_account: '100001' }
    else if (path.endsWith('/automation-settings'))
      data = {
        douyin_uid: 'dy-test',
        message_text: '每天问候一下',
        include_real_time: true,
        message_time_format: 'full',
        schedule_times: ['09:30'],
        timezone: 'Asia/Shanghai',
        updated_at: run.created_at,
      }
    else if (path.endsWith('/schedule-preview')) data = { schedules: [] }
    else if (path.endsWith('/automation/status')) data = { real_sending_enabled: true }
    else if (path.endsWith('/automation/usage'))
      data = {
        local_date: '2026-10-02',
        daily_targets: { used: 7, limit: 30, remaining: 23, unlimited: false },
        scheduled_runs: { used: 1, limit: 2, remaining: 1, unlimited: false },
        test_runs: admin
          ? { used: 0, unlimited: true }
          : { used: 1, limit: 2, remaining: 1, unlimited: false },
      }
    else if (path.endsWith('/automation/jobs'))
      data = {
        jobs:
          url.searchParams.get('status') === 'running'
            ? []
            : [
                {
                  id: 8,
                  account_nickname: account.identity.nickname,
                  owner_platform_account: '100001',
                  douyin_uid: 'dy-test',
                  source: 'test',
                  status: 'queued',
                  ready_at: run.created_at,
                  created_at: run.created_at,
                  queue_position: 1,
                },
              ],
        total: 1,
      }
    else if (path.endsWith('/subscription/offers'))
      data = {
        offers: [
          {
            id: 'offer',
            name: '月度体验套餐',
            validity_type: 'duration',
            duration_days: 30,
            claim_start_at: run.created_at,
            claim_end_at: '2026-12-30T00:00:00Z',
            claimed: false,
          },
        ],
      }
    else if (path.endsWith('/subscription'))
      data = {
        unlimited: admin,
        active: true,
        daily_target_limit: 30,
        active_until: '2026-12-30T00:00:00Z',
        entitlements: [],
      }
    else if (path.endsWith('/platform-users'))
      data = { users: [{ ...user, created_at: run.created_at, douyin_account_count: 1 }], total: 1 }
    else if (path.endsWith('/douyin/bindings'))
      data = {
        bindings: [
          {
            id: 7,
            identity: account.identity,
            owner_platform_account: '100001',
            owner_lifecycle_no: 1,
            started_at: run.created_at,
            ended_at: run.finished_at,
            end_reason: 'platform_account_cancelled',
            current: false,
          },
        ],
        total: 1,
      }
    else if (path.endsWith('/audit-log'))
      data = {
        records: [
          {
            id: 1,
            actor_platform_account: '100000',
            target_platform_account: '100001',
            action: 'admin_update_settings',
            created_at: run.created_at,
            details: { schedule_times: ['10:00'] },
          },
        ],
        total: 1,
      }
    else if (path.includes('/error-screenshots/')) {
      await route.fulfill({ status: 404, body: 'expired' })
      return
    } else {
      await route.fulfill({ status: 400, json: { error: 'Unexpected test request: ' + path } })
      return
    }
    await route.fulfill({ json: data })
  })
}
