<script setup lang="ts">
import { reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { adminApi } from '../adapters/api'
import type { PackageInput } from '../domain/types'
import PageHeader from '@/shared/components/PageHeader.vue'
import { errorText } from '@/shared/lib/format'
const mode = ref('grant'),
  busy = ref(false),
  error = ref('')
const form = reactive({
  target_account: '',
  validity_type: 'duration' as 'duration' | 'fixed_date',
  duration_days: 30,
  fixed_expires_at: '',
  name: '',
  claim_start_at: '',
  claim_end_at: '',
})
const local = (v: string) => new Date(v + ':00+08:00').toISOString()
async function submit() {
  error.value = ''
  try {
    const input: PackageInput = {
      target_account: form.target_account,
      validity_type: form.validity_type,
      ...(form.validity_type === 'duration'
        ? { duration_days: form.duration_days }
        : { fixed_expires_at: local(form.fixed_expires_at) }),
    }
    if (mode.value === 'offer') {
      input.name = form.name
      input.claim_start_at = local(form.claim_start_at)
      input.claim_end_at = local(form.claim_end_at)
    }
    await ElMessageBox.confirm(
      mode.value === 'grant'
        ? '确认给平台账号 ' + form.target_account + ' 发放套餐？'
        : '确认创建此套餐领取活动？',
      '确认套餐配置',
      { confirmButtonText: '确认', cancelButtonText: '取消' },
    )
    busy.value = true
    if (mode.value === 'grant') await adminApi.grant(input)
    else await adminApi.offer(input)
    ElMessage.success(mode.value === 'grant' ? '套餐已发放' : '领取活动已创建')
  } catch (e) {
    if (e !== 'cancel' && e !== 'close') error.value = errorText(e)
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <div class="narrow-page stack">
    <PageHeader
      title="套餐发放"
      back="/admin"
      description="普通套餐权益相同：每个抖音号每天30个目标。"
    />
    <div class="pills">
      <button :class="{ active: mode === 'grant' }" @click="mode = 'grant'">直接发放</button
      ><button :class="{ active: mode === 'offer' }" @click="mode = 'offer'">创建领取活动</button>
    </div>
    <form class="panel form" @submit.prevent="submit">
      <label v-if="mode === 'offer'" class="field"
        >活动名称<input
          v-model="form.name"
          required
          maxlength="100"
          placeholder="例如 月度体验活动"
      ></label>
      <label class="field"
        >目标平台账号<input
          v-model="form.target_account"
          inputmode="numeric"
          :required="mode === 'grant'"
          :placeholder="mode === 'offer' ? '留空表示所有账号都可领取' : '请输入平台账号'"
      ></label>
      <label class="field"
        >有效期类型<select v-model="form.validity_type">
          <option value="duration">天数型 · 可以叠加</option>
          <option value="fixed_date">固定结束日期</option>
        </select></label
      >
      <label v-if="form.validity_type === 'duration'" class="field"
        >时长<select v-model="form.duration_days">
          <option :value="7">周卡 · 7天</option>
          <option :value="30">月卡 · 30天</option>
          <option :value="90">季卡 · 90天</option>
        </select></label
      ><label v-else class="field"
        >统一到期时间（北京时间）<input
          v-model="form.fixed_expires_at"
          type="datetime-local"
          required
      ></label>
      <template v-if="mode === 'offer'"
        >
<label class="field"
          >领取开始时间（北京时间）<input
            v-model="form.claim_start_at"
            type="datetime-local"
            required></label
        ><label class="field"
          >领取截止时间（北京时间）<input
            v-model="form.claim_end_at"
            type="datetime-local"
            :min="form.claim_start_at || undefined"
            required></label
      >
</template>
      <p v-if="error" class="notice error" role="alert">{{ error }}</p>
      <button class="btn full" :disabled="busy">
        {{ busy ? '正在提交…' : mode === 'grant' ? '发放套餐' : '创建活动' }}
      </button>
    </form>
  </div>
</template>
