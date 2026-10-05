<script setup lang="ts">
import { computed, ref } from 'vue'
import PageHeader from '@/shared/components/PageHeader.vue'
import ErrorEvidence from '@/shared/components/ErrorEvidence.vue'
import { useLoginFlow } from '../application/useLoginFlow'
import { useIdleAttention } from '@/shared/composables/useIdleAttention'
const {
  session,
  error,
  busy,
  terminal,
  qr,
  title,
  mobileLink,
  fallbackMobileLink,
  linkUnavailable,
  launchAttempted,
  remoteURL,
  remainingSeconds,
  start,
  action,
  getLink,
  cancel,
  markLaunchAttempted,
} = useLoginFlow()
const code = ref('')
const startAttention = useIdleAttention(computed(() => !session.value && !busy.value))
const launchAttention = useIdleAttention(
  computed(() => !!mobileLink.value && !launchAttempted.value && !busy.value),
)
const smsAttention = useIdleAttention(
  computed(
    () => session.value?.status === 'waiting_sms' && /^\d{4,8}$/.test(code.value) && !busy.value,
  ),
)
</script>
<template>
  <div class="narrow-page stack">
    <PageHeader
      title="添加抖音号"
      back="/accounts"
      description="在抖音官方页面登录，成功后自动识别并保存账号。"
    />
    <section class="panel stack">
      <h2 class="motion-status">
        <span v-if="session && !terminal" class="motion-status-dot" />{{ title }}
      </h2>
      <template v-if="!session">
        <p class="muted">
          可以扫描二维码，也可以在手机上打开官方验证链接。遇到身份验证时，按页面提示继续完成。
        </p>
        <p class="notice warning">
          若该抖音号已归属其他平台账号，验证登录成功后会转移到当前账号。每个平台账号同时只能进行一个登录任务。
        </p>
        <button
          class="btn full"
          :class="{ 'idle-attention': startAttention }"
          :disabled="busy"
          @click="start"
        >
          {{ busy ? '正在创建…' : '开始登录抖音号' }}
        </button>
      </template>
      <div v-if="qr" class="qr-box">
        <img :src="qr" alt="使用抖音扫一扫登录">
        <p class="small muted">请用抖音 App 扫码并确认</p>
        <button class="text-button" :disabled="busy" @click="getLink">
          正在用手机？获取免扫码链接
</button
        ><a
          v-if="mobileLink"
          class="btn full"
          :class="{ 'idle-attention': launchAttention }"
          :href="mobileLink"
          rel="noopener"
          @click="markLaunchAttempted"
          >打开抖音 App 完成验证</a
        >
        <a
          v-if="launchAttempted && fallbackMobileLink"
          class="text-button"
          :href="fallbackMobileLink"
          rel="noopener"
          >没有跳转？尝试兼容方式</a
        >
        <p v-if="launchAttempted" class="notice small">
          若系统询问是否打开抖音，请选择允许。仍没有反应时可尝试兼容方式，或使用二维码及远程页面。
        </p>
        <p v-if="linkUnavailable" class="notice warning small">
          当前二维码没有可直接唤起抖音 App 的官方链接，请扫码或打开远程登录页面。
        </p>
      </div>
      <p v-else-if="session?.status === 'waiting_qr'" class="notice small">
        正在读取抖音官方二维码，请稍候…
      </p>
      <div v-if="session?.status === 'waiting_verification'" class="stack">
        <p class="notice">
          抖音需要确认你的身份。可以选择短信验证，或进入远程页面完成其他验证方式。
        </p>
        <button class="btn secondary" :disabled="busy" @click="action('choose_sms')">
          选择短信验证
        </button>
      </div>
      <form
        v-if="session?.status === 'waiting_sms'"
        class="form"
        @submit.prevent="action('submit_sms', code)"
      >
        <label class="field"
          >短信验证码<input
            v-model="code"
            inputmode="numeric"
            autocomplete="one-time-code"
            maxlength="6"
            placeholder="6位数字"></label
        ><button
          class="btn"
          :class="{ 'idle-attention': smsAttention }"
          :disabled="busy || !/^\d{6}$/.test(code)"
        >
          提交验证码
</button
        ><button type="button" class="text-button" :disabled="busy" @click="action('resend_sms')">
          重新发送验证码
        </button>
      </form>
      <div v-if="session?.status === 'logged_in'" class="notice success">
        <strong>{{ session.identity?.nickname }}</strong>
        <p>抖音号：{{ session.identity?.douyin_id }}</p>
      </div>
      <p v-if="session?.message" class="muted small break">{{ session.message }}</p>
      <p v-if="remainingSeconds !== null" class="muted small">
        登录环境将在 {{ Math.floor(remainingSeconds / 60) }}:{{
          String(remainingSeconds % 60).padStart(2, '0')
        }}
        后自动释放
      </p>
      <p v-if="error" role="alert" class="notice error">{{ error }}</p>
      <ErrorEvidence :errors="session?.error ? [session.error] : []" />
      <a
        v-if="remoteURL && !terminal"
        class="btn secondary"
        :href="remoteURL"
        target="_blank"
        rel="noopener"
        >打开远程登录页面 ↗</a
      >
      <button v-if="session && !terminal" class="btn secondary" :disabled="busy" @click="cancel">
        {{ busy ? '正在处理…' : '取消登录并释放环境' }}
      </button>
      <RouterLink
        v-if="session?.status === 'logged_in'"
        class="btn"
        :to="'/accounts/' + encodeURIComponent(session.identity?.uid || '')"
      >
        进入抖音号设置
      </RouterLink>
      <button v-else-if="terminal" class="btn" :disabled="busy" @click="start">重新开始登录</button>
    </section>
  </div>
</template>
