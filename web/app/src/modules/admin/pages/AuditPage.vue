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
}
const timeFields = new Set([
  'fixed_expires_at',
  'claim_start_at',
  'claim_end_at',
  'starts_at',
  'expires_at',
  'session_expires_at',
])
function actionText(action: string) {
  return actionNames[action] || '其他管理员操作'
}
function detailValue(key: string, value: unknown) {
  if (value === null || value === undefined || value === '') return '无'
  if (key === 'enabled' && typeof value === 'boolean') return value ? '已开启' : '已关闭'
  if (timeFields.has(key)) {
    const iso = typeof value === 'number' ? new Date(value).toISOString() : String(value)
    return dateTime(iso)
  }
  if (typeof value === 'string' && valueNames[value]) return valueNames[value]
  if (Array.isArray(value)) return value.length ? value.join('、') : '无'
  if (typeof value === 'boolean') return value ? '是' : '否'
  if (typeof value === 'object') return '结构化信息'
  return String(value)
}
function detailRows(details: Audit['details']) {
  if (!details || typeof details !== 'object' || Array.isArray(details)) return []
  return Object.entries(details).map(([key, value]) => ({
    label: detailNames[key] || '其他信息',
    value: detailValue(key, value),
  }))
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
              <details v-if="detailRows(a.details).length">
                <summary class="text-button">展开详情</summary>
                <dl class="audit-details">
                  <template v-for="(item, index) in detailRows(a.details)" :key="index">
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
        <details v-if="detailRows(a.details).length">
          <summary class="text-button">操作详情</summary>
          <dl class="audit-details">
            <template v-for="(item, index) in detailRows(a.details)" :key="index">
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
