<script setup lang="ts">
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { useSession } from '../application/session'
import { useVerification } from '../application/useVerification'
import PageHeader from '@/shared/components/PageHeader.vue'
const session = useSession(),
  router = useRouter(),
  accepted = ref(false)
const { attempt, busy, restoring, error, copied, remaining, start, copy } = useVerification(
  'cancel_account',
  async () => {
    session.clear()
    await router.replace('/login')
  },
)
</script>
<template>
  <div class="narrow-page stack">
    <PageHeader
      title="注销平台账号"
      back="/me"
      description="注销需要使用当前账号绑定的微信再次验证。"
    />
    <section class="panel stack">
      <div class="notice warning">
        注销后会释放全部抖音号、清除当前凭证和设置、终止套餐及取消尚未执行的任务。历史运行记录由管理员保留。
      </div>
      <p class="muted">
        以后可以使用相同微信重新注册，但不会自动恢复之前的抖音号、设置或旧运行记录访问权。
      </p>
      <div v-if="session.isAdmin" class="notice">
        当前账号是唯一管理员，需要先在服务器转移管理员身份，才能注销。
      </div>
      <template v-else
        >
<label class="check-label"
          ><input v-model="accepted" type="checkbox">我已了解注销的影响</label
        >
        <div v-if="attempt?.code && remaining > 0 && attempt.status === 'pending'" class="verification-box">
          <span>请在公众号回复注销验证码</span>
          <div class="verification-code">{{ attempt.code }}</div>
          <button class="text-button" @click="copy">{{ copied ? '验证码已复制' : '复制验证码' }}</button
          ><span class="small muted">{{ remaining }} 秒后过期</span>
        </div>
        <p v-else-if="attempt?.status === 'pending'" class="notice">正在确认原验证请求，请稍候…</p>
        <button v-else class="btn danger" :disabled="!accepted || busy || restoring" @click="start">
          {{ restoring ? '正在恢复验证码…' : '获取注销验证码' }}
        </button>
</template
      >
      <p v-if="error" class="notice error" role="alert">{{ error }}</p>
    </section>
  </div>
</template>
