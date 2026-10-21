<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { ElMessageBox } from 'element-plus'
import { useRoute } from 'vue-router'
import PageHeader from '@/shared/components/PageHeader.vue'
import ErrorEvidence from '@/shared/components/ErrorEvidence.vue'
import { useLoginFlow } from '../application/useLoginFlow'
import { useIdleAttention } from '@/shared/composables/useIdleAttention'
const expectedUID = String(useRoute().query.relogin_uid || '')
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
} = useLoginFlow(expectedUID)
const code = ref('')
const remoteExpanded = ref(false)
const remoteInteractive = ref(false)
const remoteFrameKey = ref(0)
const remoteFrameURL = computed(() => {
  if (!remoteExpanded.value || !remoteURL.value) return ''
  try {
    const url = new URL(remoteURL.value)
    url.searchParams.set('view_only', remoteInteractive.value ? 'false' : 'true')
    return url.toString()
  } catch {
    return remoteURL.value
  }
})
const startAttention = useIdleAttention(computed(() => !session.value && !busy.value))
const launchAttention = useIdleAttention(
  computed(() => !!mobileLink.value && !launchAttempted.value && !busy.value),
)
const smsAttention = useIdleAttention(
  computed(
    () => session.value?.status === 'waiting_sms' && /^\d{6}$/.test(code.value) && !busy.value,
  ),
)

function disconnectRemote() {
  remoteExpanded.value = false
  remoteInteractive.value = false
  remoteFrameKey.value++
}

function expandRemote() {
  remoteInteractive.value = false
  remoteExpanded.value = true
  remoteFrameKey.value++
}

async function enableRemoteControl() {
  try {
    await ElMessageBox.confirm(
      '启用后，点击和输入会直接作用于正在登录的真实浏览器。请仅按抖音页面提示完成验证，不要关闭浏览器、关闭登录标签页或跳转到其他网站。',
      '启用远程操作？',
      { confirmButtonText: '确认启用', cancelButtonText: '继续只读', type: 'warning' },
    )
    remoteInteractive.value = true
    remoteFrameKey.value++
  } catch {
    // Keep the remote desktop connected in view-only mode.
  }
}

function disableRemoteControl() {
  remoteInteractive.value = false
  remoteFrameKey.value++
}

function prepareExternalRemote(event: MouseEvent) {
  const accepted = window.confirm(
    '新窗口中的远程画面可以直接操作正在登录的真实浏览器。请仅用于完成验证，不要关闭浏览器或登录标签页。确认打开吗？',
  )
  if (!accepted) {
    event.preventDefault()
    return
  }
  window.setTimeout(disconnectRemote, 0)
}

async function confirmCancel() {
  if (!session.value || terminal.value || busy.value) return
  try {
    await ElMessageBox.confirm(
      '取消后当前登录进度将丢失，远程登录环境会立即释放。',
      '取消本次登录？',
      { confirmButtonText: '确认取消', cancelButtonText: '继续登录', type: 'warning' },
    )
    disconnectRemote()
    await cancel()
  } catch {
    // Keep the current login session running.
  }
}

watch(
  () => [remoteURL.value, terminal.value] as const,
  ([url, done], [previousURL]) => {
    if (!url || done || (previousURL && url !== previousURL)) disconnectRemote()
  },
)
</script>
<template>
  <div class="narrow-page stack">
    <PageHeader
      :title="expectedUID ? '重新登录抖音号' : '添加抖音号'"
      back="/accounts"
      description="在抖音官方页面登录，成功后自动识别并保存账号。"
    >
      <button
        v-if="session && !terminal"
        class="btn secondary compact cancel-login-button"
        :disabled="busy"
        @click="confirmCancel"
      >
        {{ busy ? '处理中…' : '取消登录' }}
      </button>
    </PageHeader>
    <section class="panel stack">
      <h2 class="motion-status">
        <span v-if="session && !terminal" class="motion-status-dot" />{{ title }}
      </h2>
      <template v-if="!session">
        <p v-if="expectedUID" class="notice">请登录原抖音号。成功后更新已有凭证，不占用新的绑定名额；登录其他账号不会保存。</p>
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
          当前二维码没有可直接唤起抖音 App 的官方链接，请扫码或展开下方远程登录画面。
        </p>
      </div>
      <p v-else-if="session?.status === 'waiting_qr'" class="notice small">
        正在读取抖音官方二维码，请稍候…
      </p>
      <div v-if="session?.status === 'waiting_verification'" class="stack">
        <p class="notice">
          抖音需要确认你的身份。可以选择短信验证，或展开下方远程登录画面完成其他验证方式。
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
      <RouterLink
        v-if="session?.status === 'logged_in'"
        class="btn"
        :to="'/accounts/' + encodeURIComponent(session.identity?.uid || '')"
      >
        进入抖音号设置
      </RouterLink>
      <button v-else-if="terminal" class="btn" :disabled="busy" @click="start">重新开始登录</button>
    </section>
    <section v-if="remoteURL && !terminal" class="panel remote-panel stack">
      <div class="remote-heading">
        <div>
          <div class="row wrap remote-title-row">
            <h2>远程登录画面</h2>
            <span class="badge" :class="{ warn: remoteInteractive }">
              {{ remoteInteractive ? '远程操作中' : remoteExpanded ? '只读观看' : '按需查看' }}
            </span>
          </div>
          <p class="muted small">
            主登录流程仍在运行。远程画面仅用于查看进度或辅助处理特殊验证。
          </p>
        </div>
        <button
          v-if="!remoteExpanded"
          class="btn secondary compact"
          type="button"
          @click="expandRemote"
        >
          展开画面
        </button>
      </div>

      <template v-if="remoteExpanded">
        <p v-if="remoteInteractive" class="notice warning">
          当前可以直接操作真实浏览器。请仅完成抖音验证，不要关闭浏览器、登录标签页或跳转其他网站。
        </p>
        <p v-else class="notice">
          当前为只读观看，点击和输入不会传给远程浏览器。打开画面会增加流量和耗电。
        </p>
        <div class="remote-frame-shell">
          <iframe
            :key="remoteFrameKey"
            class="remote-frame"
            :src="remoteFrameURL"
            title="抖音远程登录画面"
            allow="fullscreen; clipboard-read; clipboard-write"
            allowfullscreen
            referrerpolicy="no-referrer"
          />
          <div
            v-if="!remoteInteractive"
            class="remote-readonly-shield"
            aria-label="远程画面当前为只读观看"
            title="当前为只读观看，请点击下方按钮启用远程操作"
          />
        </div>
        <div class="remote-actions">
          <button
            v-if="!remoteInteractive"
            class="btn secondary compact"
            type="button"
            @click="enableRemoteControl"
          >
            启用远程操作
          </button>
          <button
            v-else
            class="btn secondary compact"
            type="button"
            @click="disableRemoteControl"
          >
            退出操作模式
          </button>
          <button class="btn secondary compact" type="button" @click="disconnectRemote">
            收起画面
          </button>
          <a
            class="text-button remote-window-link"
            :href="remoteURL"
            target="_blank"
            rel="noopener noreferrer"
            @click="prepareExternalRemote"
          >
            在新窗口打开 ↗
          </a>
        </div>
        <p class="muted small">收起只会停止画面传输，不会中断登录流程。</p>
      </template>
      <p v-else class="muted small">
        默认不会连接远程画面；需要人工验证或排查问题时再展开，可以减少流量、耗电和手机卡顿。
      </p>
    </section>
  </div>
</template>

<style scoped>
.cancel-login-button {
  color: var(--danger);
  border-color: color-mix(in srgb, var(--danger) 32%, var(--line));
}

.remote-panel {
  gap: 16px;
}

.remote-heading {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
}

.remote-title-row {
  margin-bottom: 7px;
}

.remote-frame-shell {
  position: relative;
  width: 100%;
  aspect-ratio: 1365 / 900;
  overflow: hidden;
  border: 1px solid var(--line);
  border-radius: 12px;
  background: #111;
}

.remote-readonly-shield {
  position: absolute;
  inset: 0;
  z-index: 2;
  cursor: default;
  touch-action: pan-y pinch-zoom;
}

.remote-frame {
  display: block;
  width: 100%;
  height: 100%;
  border: 0;
  background: #111;
}

.remote-actions {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 10px;
}

.remote-window-link {
  margin-left: auto;
  padding-left: 8px;
  padding-right: 8px;
}

@media (max-width: 767px) {
  :deep(.page-header) {
    position: relative;
  }

  .cancel-login-button {
    position: absolute;
    top: 0;
    right: 0;
  }

  .remote-heading {
    display: grid;
  }

  .remote-heading > .btn {
    width: 100%;
  }

  .remote-actions .btn {
    flex: 1 1 140px;
  }

  .remote-window-link {
    width: 100%;
    margin-left: 0;
    text-align: center;
  }
}
</style>
