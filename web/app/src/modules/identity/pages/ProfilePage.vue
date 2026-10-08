<script setup lang="ts">
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import {
  ChevronRight,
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
import { errorText } from '@/shared/lib/format'
const session = useSession(),
  router = useRouter(),
  claimableOffers = useClaimableOffers()
const supportOpen = ref(false)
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
      <div>
        <h2>{{ session.isAdmin ? '管理员账号' : '微信账号' }}</h2>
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
        <span class="row"><MessageCircle :size="20" />官方交流群</span><ChevronRight :size="18" />
      </button>
      <RouterLink to="/me/cancel" class="section-link">
        <span>注销平台账号</span><ChevronRight :size="18" />
      </RouterLink>
    </section>
    <button class="btn secondary full" @click="logout"><LogOut :size="18" />退出登录</button>
    <p class="small muted" style="text-align: center">Sparkpilot · 让每次执行有迹可查</p>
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
</style>
