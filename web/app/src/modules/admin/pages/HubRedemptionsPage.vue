<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import CardTypeNav from '../components/CardTypeNav.vue'
import HubRedemptionStatus from '@/modules/subscription/components/HubRedemptionStatus.vue'
import type { HubRedemption } from '@/modules/subscription/domain/types'
import { get } from '@/shared/api/http'
import { errorText } from '@/shared/lib/format'
const records = ref<HubRedemption[]>([]),
  enabled = ref(false),
  error = ref('')
let timer: ReturnType<typeof setTimeout> | undefined
let disposed = false
async function load() {
  clearTimeout(timer)
  try {
    const result = await get<{ enabled: boolean; records: HubRedemption[] }>(
      '/admin/subscription/hub-redemptions',
    )
    if (disposed) return
    records.value = result.records
    enabled.value = result.enabled
    error.value = ''
    if (records.value.some((r) => ['prepared', 'submitting', 'confirmed'].includes(r.state)))
      timer = setTimeout(load, 10000)
  } catch (e) {
    if (!disposed) error.value = errorText(e)
  }
}
onMounted(load)
onBeforeUnmount(() => {
  disposed = true
  clearTimeout(timer)
})
</script>
<template>
  <div class="stack">
    <CardTypeNav />
    <section class="panel stack">
      <div class="row between">
        <h2>中枢兑换记录</h2>
        <button class="text-button" @click="load">刷新</button>
      </div>
      <p class="small muted">
        优先展示待处理记录，最多显示最近100条。中枢卡密在中枢平台生成和管理；本项目卡密继续在套餐卡密、额度卡密页面生成。
      </p>
      <p v-if="error" class="notice error">{{ error }}</p>
      <p v-else-if="!enabled" class="muted">尚未启用中枢卡密接入。</p>
      <p v-else-if="!records.length" class="muted">暂无中枢兑换记录。</p>
      <div v-for="record in records" :key="record.id" class="stack">
        <p class="small muted">平台账号：{{ record.platform_account }}</p>
        <HubRedemptionStatus :record="record" />
      </div>
    </section>
  </div>
</template>
