<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Save, Plus, Trash2, ArrowUpRight, BellRing } from 'lucide-vue-next'
import { useSettings } from '../application/useSettings'
import { settingsApi } from '../adapters/api'
import { accountApi } from '@/modules/douyin-account/adapters/api'
import PageHeader from '@/shared/components/PageHeader.vue'
import StatePanel from '@/shared/components/StatePanel.vue'
import StatusBadge from '@/shared/components/StatusBadge.vue'
import ErrorEvidence from '@/shared/components/ErrorEvidence.vue'
import DailyUsageCard from '../components/DailyUsageCard.vue'
import MessageComposer from '../components/MessageComposer.vue'
import TimeWheelPicker from '../components/TimeWheelPicker.vue'
import { dateTime, errorText } from '@/shared/lib/format'
import { useIdleAttention } from '@/shared/composables/useIdleAttention'
import { metricText, remainingText } from '../domain/usage'
import {
  credentialBlocksAutomation,
  credentialPauseMessage,
} from '@/modules/douyin-account/domain/credential'
const route = useRoute(),
  router = useRouter(),
  uid = String(route.params.uid),
  admin = !!route.meta.admin
const {
  loading,
  error,
  load,
  account,
  ownerAccount,
  message,
  messageTimeFormat,
  times,
  saving,
  actionError,
  enabled,
  dirty,
  save,
  automatic,
  usage,
} = useSettings(uid, admin)
const working = ref(false)
const manualMode = ref<'test' | 'dry'>('test')
const saveAttention = useIdleAttention(
  computed(() => dirty.value && !saving.value && !working.value),
)
const credentialBlocked = computed(() =>
  account.value ? credentialBlocksAutomation(account.value.credential.status) : true,
)
const pauseMessage = computed(() => credentialPauseMessage(account.value?.credential.status || ''))
const automaticNeedsAttention = computed(
  () => enabled.value && !!account.value && !account.value.automatic_sending_enabled,
)
const testBlockedByQuota = computed(
  () =>
    (!usage.value?.test_runs.unlimited && (usage.value?.test_runs.remaining ?? 0) <= 0) ||
    (!usage.value?.daily_targets.unlimited && (usage.value?.daily_targets.remaining ?? 0) <= 0),
)
const testButtonText = computed(() => {
  if (!usage.value?.test_runs.unlimited && (usage.value?.test_runs.remaining ?? 0) <= 0) {
    return '今日测试机会已用完'
  }
  if (!usage.value?.daily_targets.unlimited && (usage.value?.daily_targets.remaining ?? 0) <= 0) {
    return '今日发送对象额度已用完'
  }
  return '测试发送'
})
async function test() {
  if (dirty.value) {
    actionError.value = '请先保存设置，再测试发送'
    return
  }
  try {
    await ElMessageBox.confirm(
      '这会立即加入发送队列，向当前置顶会话真实发送已保存的消息。提交后会消耗 1 次今日测试发送机会，并按本轮实际选中的对象占用今日发送对象额度；发送失败也不会返还额度。',
      '确认测试发送',
      { confirmButtonText: '确认发送', cancelButtonText: '取消' },
    )
    working.value = true
    const job = await settingsApi.test(uid)
    ElMessage.success('已加入队列')
    await router.push({ path: '/queue', query: { job: String(job.id) } })
  } catch (e) {
    if (e !== 'cancel' && e !== 'close') actionError.value = errorText(e)
  } finally {
    working.value = false
  }
}
async function dry() {
  try {
    await ElMessageBox.confirm(
      '本次操作只读取并检查当前置顶会话，不会输入或发送任何消息，也不会占用测试次数和今日发送对象额度。检查过程会启动自动化浏览器。',
      '确认只读检查',
      { confirmButtonText: '开始检查', cancelButtonText: '取消' },
    )
    working.value = true
    const run = await settingsApi.dry(uid)
    await router.push('/runs/' + run.id)
  } catch (e) {
    if (e !== 'cancel' && e !== 'close') actionError.value = errorText(e)
  } finally {
    working.value = false
  }
}
async function check() {
  working.value = true
  try {
    await accountApi.check(uid)
    ElMessage.success('检测已开始，可返回账号列表查看结果')
    if (account.value) account.value.credential.status = 'checking'
  } catch (e) {
    actionError.value = errorText(e)
  } finally {
    working.value = false
  }
}
async function unbind() {
  try {
    await ElMessageBox.confirm(
      '解除后需要重新登录该抖音号才能管理，当前设置和凭证会清除。',
      '解除绑定',
      { confirmButtonText: '解除绑定', cancelButtonText: '取消', type: 'warning' },
    )
    await accountApi.remove(uid)
    await router.push('/accounts')
  } catch (e) {
    if (e !== 'cancel' && e !== 'close') actionError.value = errorText(e)
  }
}
</script>
<template>
  <PageHeader
    :title="account?.identity.nickname || '抖音号设置'"
    :back="admin ? '/admin/accounts' : '/accounts'"
    :description="account ? '抖音号 ' + account.identity.douyin_id : undefined"
  >
    <RouterLink
      v-if="account"
      :to="{ path: admin ? '/admin/runs' : '/runs', query: { douyin_uid: uid } }"
      class="btn secondary"
    >
      运行记录<ArrowUpRight :size="16" />
    </RouterLink>
  </PageHeader>
  <StatePanel :loading="loading" :error="error" @retry="load()" />
  <DailyUsageCard v-if="!loading && !error && usage && !admin" :usage="usage" />
  <div v-if="!loading && !error" class="settings-layout">
    <form class="stack" @submit.prevent="save">
      <p v-if="admin" class="notice">
        正在协助平台账号 {{ ownerAccount }} 管理此抖音号，归属不变，修改会记入审计。
      </p>
      <section class="panel stack">
        <MessageComposer v-model:message="message" v-model:time-format="messageTimeFormat" />
      </section>
      <section class="panel stack">
        <div class="section-head">
          <div>
            <h2>每日发送时间</h2>
            <p class="small muted">北京时间 · 精确到分钟，推荐每天一次</p>
          </div>
          <button
            v-if="times.length < 2"
            type="button"
            class="icon-btn"
            aria-label="增加发送时间"
            @click="times.push('')"
          >
            <Plus :size="20" />
          </button>
        </div>
        <p v-if="!times.length" class="notice">尚未设置发送时间，可点击右上角添加。</p>
        <div v-for="(_, i) in times" :key="i" class="row">
          <label class="field grow">
            <span>时间 {{ i + 1 }}</span>
            <TimeWheelPicker v-model="times[i]" :label="`时间 ${i + 1}`" /> </label
          ><button
            class="icon-btn"
            style="align-self: end"
            type="button"
            :aria-label="'移除时间' + (i + 1)"
            @click="times.splice(i, 1)"
          >
            <Trash2 :size="17" />
          </button>
        </div>
        <p class="small muted">最多两个时间，跨午夜也需要至少相隔两小时。</p>
        <p
          v-if="
            !admin &&
            usage &&
            !usage.scheduled_runs.unlimited &&
            (usage.scheduled_runs.remaining ?? 0) <= 0
          "
          class="notice warning"
        >
          今天的两次定时发送已用完。新时间仍可保存，但今天不会再生成定时任务，将从明天起按新时间执行。
        </p>
      </section>
      <p v-if="actionError" class="notice error" role="alert">{{ actionError }}</p>
      <div class="form-actions">
        <span v-if="dirty" class="small muted" style="align-self: center">有未保存修改</span
        ><button class="btn" :class="{ 'save-attention': saveAttention }" :disabled="saving">
          <Save :size="17" :class="{ spin: saving }" />{{ saving ? '正在保存…' : '保存设置' }}
        </button>
      </div>
    </form>
    <aside v-if="account" class="stack">
      <section
        class="panel stack automatic-sending-card"
        :class="{ 'automatic-reminder-card': automaticNeedsAttention }"
      >
        <div class="row between">
          <div class="automatic-title">
            <h2>自动发送</h2>
            <span v-if="automaticNeedsAttention" class="automatic-off-status">
              <span class="automatic-off-dot" />当前未开启
            </span>
          </div>
          <el-switch
            class="automatic-switch"
            :class="{ 'needs-attention': automaticNeedsAttention }"
            :model-value="account.automatic_sending_enabled"
            :loading="saving"
            :disabled="saving || (!enabled && !account.automatic_sending_enabled)"
            aria-label="自动发送"
            aria-describedby="automatic-sending-help"
            @change="(value: boolean | string | number) => automatic(Boolean(value))"
          />
        </div>
        <div
          v-if="automaticNeedsAttention"
          id="automatic-sending-help"
          class="automatic-reminder-copy"
          role="status"
        >
          <BellRing :size="22" />
          <div>
            <strong>请记得开启自动发送</strong>
            <p>当前处于关闭状态，系统不会按你设置的时间创建新的发送任务。</p>
          </div>
        </div>
        <p v-else id="automatic-sending-help" class="small muted">
          关闭后不再生成新任务；已经排队或执行中的任务会继续。
        </p>
        <p v-if="!enabled" class="notice warning">系统发送器已暂停。设置可以保存，任务暂不创建。</p>
        <p v-else-if="account.automatic_sending_enabled && pauseMessage" class="notice warning">
          {{ pauseMessage }}
        </p>
      </section>
      <section v-if="!admin" class="panel stack">
        <div>
          <h2>手动操作</h2>
          <p class="small muted">请选择真实发送测试或不发送消息的只读检查。</p>
        </div>
        <div class="manual-mode-switch" role="radiogroup" aria-label="手动操作模式">
          <button
            type="button"
            role="radio"
            :aria-checked="manualMode === 'test'"
            :class="{ active: manualMode === 'test' }"
            @click="manualMode = 'test'"
          >
            测试发送
          </button>
          <button
            type="button"
            role="radio"
            :aria-checked="manualMode === 'dry'"
            :class="{ active: manualMode === 'dry' }"
            @click="manualMode = 'dry'"
          >
            只读检查
          </button>
        </div>
        <Transition name="content-swap" mode="out-in">
          <div v-if="manualMode === 'test'" key="test" class="manual-mode-copy">
            <strong>会真实发送消息</strong>
            <p>
              今日测试发送 {{ metricText(usage?.test_runs) }}，{{
                remainingText(usage?.test_runs)
              }}； 今日发送对象 {{ metricText(usage?.daily_targets) }}。
            </p>
            <p>加入队列即消耗一次测试机会；按本轮选中对象占用发送额度，发送失败不返还。</p>
          </div>
          <div v-else key="dry" class="manual-mode-copy safe">
            <strong>不会发送消息</strong>
            <p>只读取并检查当前置顶会话，不占用测试次数和今日发送对象额度。</p>
          </div>
        </Transition>
        <button
          class="btn secondary full"
          :disabled="
            working ||
            credentialBlocked ||
            (manualMode === 'test' && (!enabled || testBlockedByQuota))
          "
          @click="manualMode === 'test' ? test() : dry()"
        >
          {{
            working
              ? '正在处理…'
              : manualMode === 'test'
                ? testBlockedByQuota
                  ? testButtonText
                  : '测试发送'
                : '开始只读检查'
          }}
        </button>
      </section>
      <section class="panel stack">
        <h2>登录凭证</h2>
        <StatusBadge :status="account.credential.status" />
        <p class="small muted">最近检测：{{ dateTime(account.credential.checked_at) }}</p>
        <p v-if="account.credential.message" class="small break">
          {{ account.credential.message }}
        </p>
        <ErrorEvidence
          v-if="account.credential.screenshot_url"
          :errors="[
            {
              code: 'credential',
              phase: 'check',
              message: account.credential.message || '凭证检测异常',
              occurred_at: account.credential.checked_at || '',
              screenshot_url: account.credential.screenshot_url,
            },
          ]"
        /><button
          v-if="!admin"
          class="btn secondary full"
          :disabled="working || credentialBlocked"
          @click="check"
        >
          <span v-if="account.credential.status === 'checking'" class="motion-status"
            ><span class="motion-status-dot" />正在检测…</span
          ><span v-else>检测登录凭证</span>
        </button
        ><RouterLink v-if="!admin" to="/accounts/add" class="text-button">
          重新登录抖音号 →
        </RouterLink>
      </section>
      <button v-if="!admin" class="text-button danger" @click="unbind">解除这个抖音号的绑定</button>
    </aside>
  </div>
</template>
