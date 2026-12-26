<script setup lang="ts">
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import {
  ChevronRight,
  Copy,
  Crown,
  LogOut,
  UserRound,
  Clock3,
  MessageCircle,
} from 'lucide-vue-next'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useSession } from '../application/session'
import { useClaimableOffers } from '@/modules/subscription/application/claimableOffers'
import PageHeader from '@/shared/components/PageHeader.vue'
import SupportGroupDialog from '@/modules/support/components/SupportGroupDialog.vue'
import { useSupportUpdates } from '@/modules/support/application/updates'
import { copyText } from '@/shared/lib/clipboard'
import { errorText } from '@/shared/lib/format'
import packageInfo from '../../../../package.json'
const session = useSession(),
  router = useRouter(),
  claimableOffers = useClaimableOffers()
const supportOpen = ref(false)
const supportUpdates = useSupportUpdates()
const appVersion = packageInfo.version
async function copyAccount() {
  const account = session.user?.account
  if (!account) return
  if (await copyText(account)) ElMessage.success(`已复制账号 ${account}`)
  else ElMessage.warning('复制失败，请手动长按复制')
}

async function logout() {
  try {
    await ElMessageBox.confirm('退出当前设备的登录？抖音号设置和已排队任务会保留。', '退出登录', {
      confirmButtonText: '退出',
      cancelButtonText: '取消',
    })
    await session.logout()
    await router.replace('/login')
  } catch (e) {
    if (e !== 'cancel' && e !== 'close') ElMessage.error(errorText(e))
  }
}
</script>
<template>
  <div class="narrow-page stack">
    <PageHeader title="我的" description="管理平台账号与套餐权益" />
    <section class="panel profile-card">
      <div class="avatar"><UserRound /></div>
      <div class="profile-meta">
        <h2>{{ session.isAdmin ? '管理员账号' : '微信账号' }}</h2>
        <div v-if="session.user?.account" class="account-id-row">
          <span class="small muted">账号</span>
          <strong class="mono">{{ session.user.account }}</strong>
          <button type="button" class="copy-account-btn" aria-label="复制账号" @click="copyAccount">
            <Copy :size="14" />复制
          </button>
        </div>
        <span class="badge">已通过微信公众号验证</span>
      </div>
    </section>
    <section class="panel">
      <RouterLink to="/subscription" class="section-link">
        <span class="row"><Crown :size="20" />我的套餐<span v-if="claimableOffers.hasClaimable" class="attention-dot" aria-label="有可领取套餐" /></span><ChevronRight :size="18" />
      </RouterLink>
      <RouterLink to="/queue" class="section-link">
        <span class="row"><Clock3 :size="20" />任务队列</span><ChevronRight :size="18" />
      </RouterLink>
      <button type="button" class="section-link profile-action-link" @click="supportOpen = true">
        <span class="row"><MessageCircle :size="20" />帮助与反馈<span v-if="supportUpdates.hasUnread" class="attention-dot" aria-label="帮助与反馈有新内容" /></span><ChevronRight :size="18" />
      </button>
      <RouterLink to="/me/cancel" class="section-link">
        <span>注销平台账号</span><ChevronRight :size="18" />
      </RouterLink>
      <div class="section-link profile-version-row">
        <span>版本号</span><span class="muted">v{{ appVersion }}</span>
      </div>
    </section>
    <button class="btn secondary full" @click="logout"><LogOut :size="18" />退出登录</button>
    <SupportGroupDialog v-model="supportOpen" />
  </div>
</template>

<style scoped>
.profile-action-link {
  width: 100%;
  padding: 0;
  border: 0;
  border-bottom: 1px solid var(--line);
  background: transparent;
  font: inherit;
  text-align: left;
}

.profile-version-row {
  cursor: default;
}

.profile-meta {
  display: grid;
  gap: 6px;
  justify-items: start;
}

.account-id-row {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}

.account-id-row strong {
  font-size: 16px;
  letter-spacing: 0.04em;
  color: var(--text);
}

.copy-account-btn {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  min-height: 28px;
  padding: 2px 9px;
  border: 1px solid var(--line);
  border-radius: 8px;
  background: var(--surface-soft);
  color: var(--primary);
  font-size: 12px;
  font-weight: 500;
  cursor: pointer;
}

.copy-account-btn:hover {
  border-color: var(--primary-border);
  background: var(--primary-soft);
}
</style>
