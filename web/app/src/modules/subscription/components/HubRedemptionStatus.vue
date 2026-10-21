<script setup lang="ts">
import type { HubRedemption } from '../domain/types'
defineProps<{ record: HubRedemption }>()
const states: Record<string, string> = {
  prepared: '正在检查',
  submitting: '正在处理，结果待确认',
  confirmed: '已兑换，到账待恢复',
  credited: '已到账',
  rejected: '未核销',
  review: '需要管理员核对',
}
const errors: Record<string, string> = {
  unsupported_or_unavailable_card: '卡密当前不可兑换，或其权益超出本项目支持范围。',
  invalid_preview: '中枢返回的预览无法确认，本次未发起核销。',
  card_not_found: '未找到属于当前项目的卡密，请检查来源和输入。',
  result_mismatch: '核销结果与原请求不一致，请联系管理员核对。',
  owner_lifecycle_ended: '原注册周期已结束，请联系管理员核对。',
  local_credit_pending: '核销已确认，系统会继续恢复到账。',
  unauthorized: '中枢连接配置需要管理员检查。',
  idempotency_conflict: '原请求与中枢记录冲突，请联系管理员核对。',
  application_replaced: '中枢项目实例已发生变化，请联系管理员核对原项目。',
  rate_limited: '请求暂时受限，系统会稍后恢复。',
}
</script>
<template>
  <article class="record-card stack">
    <div class="row between">
      <strong>{{ record.name || '中枢卡密兑换' }}</strong
      ><span :class="record.state === 'credited' ? 'good' : 'muted'">{{
        states[record.state]
      }}</span>
    </div>
    <p v-if="record.days || record.amount" class="small muted">
      {{ record.days ? `${record.days}天套餐` : `${record.amount}条永久额度` }}
    </p>
    <p v-if="record.error_code" class="small muted">
      {{
        errors[record.error_code] ||
        (record.state === 'rejected'
          ? '本次未核销，请检查卡密或联系管理员，确认后可重新提交。'
          : record.state === 'review'
            ? '请联系管理员，提供兑换记录编号以核对原请求和结果。'
            : '处理尚未完成，请保留兑换记录；系统会自动恢复，需要时联系管理员。')
      }}
    </p>
    <p class="small muted">兑换记录：{{ record.id }}</p>
  </article>
</template>
