<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import { AudioLines, KeyRound, ShieldCheck } from 'lucide-vue-next'
import { useSession } from '../application/session'
import { identityApi, type LocalTestAccount } from '../adapters/api'
import { errorText } from '@/shared/lib/format'
import { useIdleAttention } from '@/shared/composables/useIdleAttention'
import defaultOfficialAccountQr from '../assets/wechat-official-account.jpg'
const officialAccountName = import.meta.env.VITE_WECHAT_ACCOUNT_NAME?.trim() || '云钥助手'
const officialAccountQr = import.meta.env.VITE_WECHAT_ACCOUNT_QR_URL?.trim()
  || (officialAccountName === '云钥助手' ? defaultOfficialAccountQr : '')
const session = useSession(),
  router = useRouter(),
  route = useRoute()
const universalCode = ref(''),
  codeError = ref(''),
  codeBusy = ref(false)
const localAccounts = ref<LocalTestAccount[]>([]),
  localBusy = ref(''),
  localError = ref('')
let codeTimer: ReturnType<typeof setTimeout> | undefined
let disposed = false
function clearLegacyVerification() {
  try {
    sessionStorage.removeItem('sparkpilot:wechat-verification:login')
  } catch {
    // Private browsing may disable storage.
  }
}
async function restoreCodeLogin() {
  try {
    const { attempt: current } = await identityApi.currentCodeLogin()
    if (disposed || !current) return
    if (current.status === 'verified') {
      clearLegacyVerification()
      await done()
      return
    }
    if (current.status === 'expired') {
      codeBusy.value = false
      codeError.value = '本次验证已结束，请重新获取验证码'
      return
    }
    codeBusy.value = true
    codeError.value = '正在恢复原登录验证，请稍候'
    codeTimer = setTimeout(restoreCodeLogin, Math.max(1500, current.poll_after_ms))
  } catch (e) {
    if (!disposed) {
      codeError.value = errorText(e)
      codeTimer = setTimeout(restoreCodeLogin, 5000)
    }
  }
}
onBeforeUnmount(() => {
  disposed = true
  clearTimeout(codeTimer)
})
async function done() {
  await session.refresh()
  const target = String(route.query.redirect || '/accounts')
  await router.replace(
    target.startsWith('/') && !target.startsWith('//') && target !== '/login'
      ? target
      : '/accounts',
  )
}
const verifyAttention = useIdleAttention(
  computed(() => universalCode.value.length === 6 && !codeBusy.value),
)
function normalizeCode() {
  universalCode.value = universalCode.value.replace(/\D/g, '').slice(0, 6)
}
async function loginWithCode() {
  normalizeCode()
  if (universalCode.value.length !== 6) {
    codeError.value = '请输入公众号提供的6位数字验证码'
    return
  }
  codeBusy.value = true
  codeError.value = ''
  try {
    await identityApi.codeLogin(universalCode.value)
    clearLegacyVerification()
    await done()
  } catch (e) {
    codeError.value = errorText(e)
    void restoreCodeLogin()
  } finally {
    codeBusy.value = false
  }
}
async function loginLocal(account: string) {
  if (localBusy.value) return
  localBusy.value = account
  localError.value = ''
  try {
    await identityApi.localTestLogin(account)
    await done()
  } catch (e) {
    localError.value = errorText(e)
  } finally {
    localBusy.value = ''
  }
}
onMounted(async () => {
  void restoreCodeLogin()
  try {
    localAccounts.value = (await identityApi.localTestAccounts()).accounts
  } catch {
    // Production does not register local test login routes.
  }
})
</script>
<template>
  <div class="login-screen">
    <section class="login-intro">
      <div class="brand">
        <span class="brand-icon"><AudioLines :size="24" /></span
        ><span>抖音续火花<small>抖音助手</small></span>
      </div>
      <h1>把重要的联系，<br>放在心上。</h1>
      <p>管理你的抖音号与发送计划。每次执行都有记录，每一个结果都清晰可见。</p>
    </section>
    <section class="login-form-wrap">
      <div class="login-form">
        <p class="eyebrow">WELCOME BACK</p>
        <h1>欢迎使用 抖音续火花</h1>
        <p class="muted small">通过微信公众号验证，登录或自动创建账号。</p>
        <section v-if="localAccounts.length" class="notice" style="margin: 20px 0">
          <strong>本地测试登录</strong>
          <p class="small muted" style="margin: 8px 0 12px">
            仅用于本机开发环境，不使用公众号验证码。
          </p>
          <div class="pills">
            <button
              v-for="item in localAccounts"
              :key="item.account"
              :disabled="!!localBusy"
              @click="loginLocal(item.account)"
            >
              {{
                localBusy === item.account
                  ? '正在登录…'
                  : `${item.account}（${item.role === 'admin' ? '管理员' : '普通账号'}）`
              }}
            </button>
          </div>
          <p v-if="localError" class="notice error" role="alert" style="margin-top: 12px">
            {{ localError }}
          </p>
        </section>
        <section class="official-account-guide" aria-labelledby="official-account-title">
          <a
            v-if="officialAccountQr"
            :href="officialAccountQr"
            target="_blank"
            rel="noopener"
            :aria-label="`查看公众号${officialAccountName}二维码大图`"
          >
            <img :src="officialAccountQr" :alt="`微信公众号${officialAccountName}二维码`">
          </a>
          <div>
            <strong id="official-account-title">请先关注公众号「{{ officialAccountName }}」</strong>
            <p>
              <template v-if="officialAccountQr">使用微信扫描二维码（点按可查看大图）并关注，或</template>在微信中搜索「{{ officialAccountName }}」并关注公众号。关注后，按下方步骤完成验证。
            </p>
          </div>
        </section>
        <div class="login-help">
          <p>1. 在微信公众号中回复“验证码”</p>
          <p>2. 复制公众号提供的6位通行码</p>
          <p>3. 回到这里输入并完成登录</p>
        </div>
        <form class="form" @submit.prevent="loginWithCode">
          <label class="field"
            >公众号验证码<input
              v-model="universalCode"
              inputmode="numeric"
              autocomplete="one-time-code"
              maxlength="6"
              placeholder="请输入6位数字"
              @input="normalizeCode"
          ></label>
          <p v-if="codeError" role="alert" class="notice error">{{ codeError }}</p>
          <button
            class="btn full"
            :class="{ 'idle-attention': verifyAttention }"
            :disabled="codeBusy || universalCode.length !== 6"
          >
            <KeyRound :size="17" />{{ codeBusy ? '正在验证…' : '验证并登录' }}
          </button>
        </form>
        <p class="row small muted" style="margin-top: 24px">
          <ShieldCheck :size="16" />验证码仅用于本次账号验证，请勿转发。
        </p>
      </div>
    </section>
  </div>
</template>
