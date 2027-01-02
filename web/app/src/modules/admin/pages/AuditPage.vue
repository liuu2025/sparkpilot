<script setup lang="ts">
import { ref } from 'vue'
import { adminApi } from '../adapters/api'
import { useCollection } from '../application/useCollection'
import type { Audit } from '../domain/types'
import CollectionShell from '../components/CollectionShell.vue'
import { dateTime } from '@/shared/lib/format'
const { data, error, loading, load, query } = useCollection(async (p) => {
  const r = await adminApi.audit(p)
  return { items: r.records, total: r.total }
}, 'admin:audit')
const target = ref(query.field('target_account'))
const actionNames: Record<string, string> = {
  set_platform_user_status: '修改平台账号状态',
  admin_update_settings: '协助修改发送设置',
  admin_set_automatic: '协助修改自动发送',
  admin_check_credential: '检测登录凭证',
  admin_start_dry_run: '管理员只读检查',
  set_real_sending: '修改系统发送器状态',
  create_package_offer: '创建套餐领取活动',
  rename_package_offer: '修改套餐领取活动名称',
  withdraw_package_offer: '撤回套餐领取活动',
  grant_package: '发放套餐',
  generate_redemption_codes: '生成套餐卡密',
  revoke_redemption_code: '作废套餐卡密',
  bootstrap_administrator: '创建首位管理员',
  generate_admin_recovery_session: '生成管理员恢复会话',
  consume_admin_recovery_session: '使用管理员恢复会话',
  transfer_administrator: '转移管理员身份',
  grant_permanent_quota: '发放永久额度',
  bulk_grant_permanent_quota: '批量发放永久额度',
  schedule_daily_quota: '设置每日免费额度',
  generate_quota_codes: '生成永久额度卡密',
  bulk_grant_package: '批量发放套餐',
  grant_long_term_authorization: '添加长期授权',
  revoke_long_term_authorization: '撤销长期授权',
  create_plan_tier: '新增套餐档位',
  update_plan_tier: '修改套餐档位',
  schedule_plan_tier: '预约修改套餐档位',
  delete_plan_tier: '删除套餐档位',
  remap_platform_accounts: '批量重生成平台账号',
  admin_sync_conversation_snapshot: '协助刷新好友列表',
  sync_official_emojis: '同步官方表情库',
  update_official_emoji: '更新官方表情状态',
}
const detailNames: Record<string, string> = {
  account: '平台账号',
  previous_status: '原状态',
  status: '新状态',
  reason: '原因',
  schedule_times: '发送时间',
  message_time_format: '附带时间格式',
  message_length: '消息字数',
  enabled: '是否开启',
  local_date: '统计日期',
  offer_id: '活动编号',
  name: '套餐名称',
  previous_name: '原套餐名称',
  validity_type: '有效期方式',
  duration_days: '有效天数',
  fixed_expires_at: '固定到期时间',
  claim_start_at: '领取开始时间',
  claim_end_at: '领取结束时间',
  claim_count: '已领取人数',
  entitlement_id: '套餐记录编号',
  target_account: '目标平台账号',
  count: '生成数量',
  code_id: '卡密记录编号',
  starts_at: '生效时间',
  expires_at: '到期时间',
  provider: '验证来源',
  source: '操作来源',
  session_expires_at: '会话到期时间',
  amount: '额度数量',
  balance_before: '操作前余额',
  balance_after: '操作后余额',
  note: '备注',
  batch_id: '批次编号',
  recipient_count: '成功处理账号数',
  daily_limit: '每日免费额度',
  effective_at: '生效时间',
  effective_mode: '生效方式',
  authorization_id: '授权记录编号',
  run_id: '运行记录编号',
  tier_code: '档位编码',
  display_name: '套餐名称',
  daily_target_limit: '每日条数上限',
  daily_scheduled_runs: '每日定时上限',
  max_douyin_accounts: '绑定抖音号上限',
  queue_priority: '队列优先级',
  default_content_type: '默认发送类型',
  default_emoji_name: '默认官方表情',
  emoji_id: '表情编号',
  emoji_name: '表情名称',
  sort_order: '排序值',
}
const actionDetailNames: Record<string, Record<string, string>> = {
  grant_permanent_quota: {
    amount: '发放数量',
    balance_before: '发放前永久额度',
    balance_after: '发放后永久额度',
    note: '备注',
  },
  bulk_grant_permanent_quota: {
    batch_id: '发放批次编号',
    amount: '每个账号发放数量',
    recipient_count: '成功发放账号数',
    note: '备注',
  },
  schedule_daily_quota: {
    daily_limit: '调整后每日免费额度',
    effective_at: '生效时间',
    effective_mode: '生效方式',
  },
  generate_quota_codes: {
    amount: '每张卡密额度',
    count: '生成数量',
  },
  bulk_grant_package: {
    batch_id: '发放批次编号',
    recipient_count: '成功发放账号数',
  },
  grant_long_term_authorization: {
    authorization_id: '授权记录编号',
    note: '备注',
  },
  revoke_long_term_authorization: {
    reason: '撤销原因',
  },
  remap_platform_accounts: {
    count: '重生成账号数',
  },
}
const valueNames: Record<string, string> = {
  active: '正常',
  disabled: '已禁用',
  cancelled: '已注销',
  duration: '按天数',
  fixed_date: '固定截止日期',
  none: '不附带时间',
  full: '完整时间',
  compact: '简洁时间',
  server_cli: '服务器命令行',
  wechat_mp: '微信公众号',
  wechat_official_account: '微信公众号',
  immediate: '立即生效',
  next_day: '次日生效',
  snapshot_sync: '好友列表刷新',
}
const timeFields = new Set([
  'fixed_expires_at',
  'claim_start_at',
  'claim_end_at',
  'starts_at',
  'expires_at',
  'session_expires_at',
  'effective_at',
])
function actionText(action: string) {
  return actionNames[action] || `其他管理员操作（${action}）`
}
function detailValue(action: string, key: string, value: unknown) {
  if (value === null || value === undefined || value === '') return '无'
  if (key === 'enabled' && (typeof value === 'boolean' || value === 0 || value === 1)) {
    return value === true || value === 1 ? '已开启' : '已关闭'
  }
  if (timeFields.has(key)) {
    const iso = typeof value === 'number' ? new Date(value).toISOString() : String(value)
    return dateTime(iso)
  }
  if (typeof value === 'string' && valueNames[value]) return valueNames[value]
  if (Array.isArray(value)) return value.length ? value.join('、') : '无'
  if (typeof value === 'boolean') return value ? '是' : '否'
  if (typeof value === 'object') return '结构化信息'
  if (typeof value === 'number') {
    if (['amount', 'balance_before', 'balance_after', 'daily_limit', 'daily_target_limit'].includes(key)) return `${value} 条`
    if (key === 'daily_scheduled_runs') return `${value} 次`
    if (key === 'max_douyin_accounts') return `${value} 个`
    if (key === 'recipient_count') return `${value} 个账号`
    if (key === 'count') return action === 'remap_platform_accounts' ? `${value} 个账号` : `${value} 张`
    if (key === 'duration_days') return `${value} 天`
    if (key === 'claim_count') return `${value} 人`
    if (key === 'message_length') return `${value} 字`
  }
  return String(value)
}
function detailObject(details: Audit['details']) {
  if (!details || typeof details !== 'object' || Array.isArray(details)) return null
  return details as Record<string, unknown>
}
function detailRows(action: string, details: Audit['details']) {
  const values = detailObject(details)
  if (!values) return []
  const names = actionDetailNames[action] || {}
  return Object.entries(values).map(([key, value]) => ({
    label: names[key] || detailNames[key] || `未识别字段（${key}）`,
    value: detailValue(action, key, value),
  }))
}
function auditSummary(action: string, details: Audit['details']) {
  const values = detailObject(details)
  if (!values) return ''
  const number = (key: string) => (typeof values[key] === 'number' ? values[key] : null)
  switch (action) {
    case 'grant_permanent_quota': {
      const amount = number('amount')
      const before = number('balance_before')
      const after = number('balance_after')
      if (amount === null || before === null || after === null) return ''
      return `发放 ${amount} 条永久额度，余额由 ${before} 条增加到 ${after} 条。`
    }
    case 'bulk_grant_permanent_quota': {
      const amount = number('amount')
      const recipients = number('recipient_count')
      if (amount === null || recipients === null) return ''
      return `已给 ${recipients} 个平台账号各发放 ${amount} 条永久额度。`
    }
    case 'schedule_daily_quota': {
      const limit = number('daily_limit')
      if (limit === null) return ''
      const mode = values.effective_mode === 'next_day' ? '次日生效' : values.effective_mode === 'immediate' ? '立即生效' : ''
      return `每日免费额度调整为 ${limit} 条${mode ? `，${mode}` : ''}。`
    }
    case 'generate_quota_codes': {
      const amount = number('amount')
      const count = number('count')
      if (amount === null || count === null) return ''
      return `生成 ${count} 张永久额度卡密，每张包含 ${amount} 条额度。`
    }
    case 'bulk_grant_package': {
      const recipients = number('recipient_count')
      return recipients === null ? '' : `已向 ${recipients} 个平台账号批量发放套餐。`
    }
    case 'grant_long_term_authorization':
      return '已为目标平台账号添加长期授权。'
    case 'revoke_long_term_authorization':
      return '已撤销目标平台账号的长期授权。'
    case 'create_plan_tier': {
      const name = typeof values.display_name === 'string' ? values.display_name : String(values.tier_code || '')
      return name ? `已新增套餐档位「${name}」。` : ''
    }
    case 'update_plan_tier': {
      const name = typeof values.display_name === 'string' ? values.display_name : String(values.tier_code || '')
      const limit = number('daily_target_limit')
      return name && limit !== null ? `已修改「${name}」（每日 ${limit} 条），立即生效。` : ''
    }
    case 'schedule_plan_tier': {
      const name = typeof values.display_name === 'string' ? values.display_name : String(values.tier_code || '')
      const limit = number('daily_target_limit')
      return name && limit !== null ? `已预约修改「${name}」（每日 ${limit} 条），次日零点生效。` : ''
    }
    case 'delete_plan_tier':
      return values.tier_code ? `已删除套餐档位（${String(values.tier_code)}）。` : ''
    case 'remap_platform_accounts': {
      const count = number('count')
      return count === null ? '' : `已将 ${count} 个平台账号重新生成为 4 位随机编号。`
    }
    case 'admin_sync_conversation_snapshot':
      return '管理员已协助触发该抖音号的好友列表刷新。'
    default:
      return ''
  }
}
</script>
<template>
  <CollectionShell
    title="管理员操作审计"
    description="查看管理员、操作对象与具体变更。"
    :loading="loading"
    :error="error"
    :total="data.total"
    :page="query.page.value"
    :size="query.size.value"
    @reload="load()"
    @page="(v) => query.set({ page: v }, false)"
    @size="(v) => query.set({ size: v })"
  >
    <template #filters>
      <form class="filter-bar" @submit.prevent="query.set({ target_account: target })">
        <input
          v-model="target"
          class="search-field"
          aria-label="操作对象账号"
          placeholder="操作对象平台账号"
        ><button class="btn secondary">查询</button>
      </form>
    </template>
    <div class="desktop-table table-scroll">
      <table class="data-table">
        <thead>
          <tr>
            <th>操作时间</th>
            <th>操作 / 对象</th>
            <th>操作人</th>
            <th>详情</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="a in data.items" :key="a.id">
            <td>{{ dateTime(a.created_at, true) }}</td>
            <td>
              {{ actionText(a.action)
              }}<small>{{ a.target_platform_account || '系统' }} {{ a.douyin_nickname }}</small>
            </td>
            <td>{{ a.actor_platform_account }}</td>
            <td>
              <details v-if="detailRows(a.action, a.details).length">
                <summary class="text-button">展开详情</summary>
                <p v-if="auditSummary(a.action, a.details)" class="audit-summary">
                  {{ auditSummary(a.action, a.details) }}
                </p>
                <dl class="audit-details">
                  <template v-for="(item, index) in detailRows(a.action, a.details)" :key="index">
                    <dt>{{ item.label }}</dt>
                    <dd>{{ item.value }}</dd>
                  </template>
                </dl>
              </details>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <div class="mobile-records">
      <article v-for="a in data.items" :key="a.id" class="record-card">
        <h3 class="break">{{ actionText(a.action) }}</h3>
        <p class="small muted">
          {{ dateTime(a.created_at) }}<br>操作人 {{ a.actor_platform_account }} · 对象
          {{ a.target_platform_account || '系统' }}
        </p>
        <p v-if="a.douyin_nickname" class="small break">{{ a.douyin_nickname }}</p>
        <details v-if="detailRows(a.action, a.details).length">
          <summary class="text-button">操作详情</summary>
          <p v-if="auditSummary(a.action, a.details)" class="audit-summary">
            {{ auditSummary(a.action, a.details) }}
          </p>
          <dl class="audit-details">
            <template v-for="(item, index) in detailRows(a.action, a.details)" :key="index">
              <dt>{{ item.label }}</dt>
              <dd>{{ item.value }}</dd>
            </template>
          </dl>
        </details>
      </article>
    </div>
  </CollectionShell>
</template>
<style scoped>
.audit-summary {
  margin: 10px 0 0;
  color: var(--text);
  font-size: 13px;
  line-height: 1.6;
}

.audit-details {
  display: grid;
  grid-template-columns: max-content minmax(0, 1fr);
  gap: 6px 12px;
  word-break: break-word;
  font-size: 12px;
  color: var(--muted);
  margin: 10px 0 0;
}

.audit-details dt {
  color: var(--text);
  font-weight: 600;
}

.audit-details dd {
  margin: 0;
}
</style>
