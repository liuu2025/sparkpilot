<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, watch } from 'vue'
import { useRoute } from 'vue-router'
import { AudioLines, UsersRound, UserRound, ShieldCheck, ArrowUpRight } from 'lucide-vue-next'
import { useSession } from '@/modules/identity/application/session'
import { useClaimableOffers } from '@/modules/subscription/application/claimableOffers'
import { useSupportUpdates } from '@/modules/support/application/updates'
import { useTableViewport } from '@/shared/composables/useTableViewport'
import { useMobileKeyboard } from '@/shared/composables/useMobileKeyboard'
import AdminCategoryNav from '@/modules/admin/components/AdminCategoryNav.vue'
useTableViewport()
useMobileKeyboard()
const session = useSession(),
  route = useRoute(),
  claimableOffers = useClaimableOffers()
const links = [
  { to: '/accounts', name: '抖音号', icon: UsersRound },
  { to: '/me', name: '我的', icon: UserRound },
]
const supportUpdates = useSupportUpdates()
const hasProfileNotice = computed(() => claimableOffers.hasClaimable || supportUpdates.hasUnread)
const adminLink = { to: '/admin', name: '管理中心', icon: ShieldCheck }
const bottomLinks = computed(() => (session.isAdmin ? [links[0], adminLink, links[1]] : links))
const active = (path: string) =>
  path === '/admin'
    ? route.path.startsWith('/admin')
    : path === '/me'
      ? ['/me', '/subscription'].some((p) => route.path.startsWith(p))
      : route.path.startsWith(path)
const admin = computed(() => route.path.startsWith('/admin'))
const breadcrumbTitle = computed(() =>
  route.path === '/admin/runs' && route.query.scope === 'account'
    ? '账号运行记录'
    : route.meta.title,
)
const refreshClaimableOffers = () => { void claimableOffers.refresh(); void supportUpdates.refresh() }
watch(() => route.path, refreshClaimableOffers, { immediate: true })
onMounted(() => window.addEventListener('focus', refreshClaimableOffers))
onBeforeUnmount(() => window.removeEventListener('focus', refreshClaimableOffers))
</script>
<template>
  <div class="app-shell">
    <aside class="sidebar">
      <RouterLink to="/accounts" class="brand">
        <span class="brand-icon"><AudioLines :size="23" /></span
        ><span>Sparkpilot<small>抖音助手</small></span>
      </RouterLink>
      <div class="nav-label">工作空间</div>
      <nav>
        <RouterLink
          v-for="link in links"
          :key="link.to"
          :to="link.to"
          :class="{ selected: active(link.to) && !admin }"
        >
          <component :is="link.icon" :size="20" />{{ link.name }}
        </RouterLink>
      </nav>
      <template v-if="session.isAdmin">
        <div class="nav-label">管理员</div>
        <nav>
          <RouterLink to="/admin" :class="{ selected: admin }">
            <ShieldCheck :size="20" />管理中心<ArrowUpRight class="nav-arrow" :size="16" />
          </RouterLink>
        </nav>
      </template>
      <div class="sidebar-foot">
        <span class="avatar small-avatar"><UserRound :size="18" /></span>
        <div>
          <strong>{{ session.isAdmin ? '管理员账号' : '微信账号' }}</strong
          ><small>已通过公众号验证</small>
        </div>
      </div>
    </aside>
    <div class="workspace">
      <header class="topbar">
        <RouterLink to="/accounts" class="mobile-brand">
          <AudioLines :size="23" />Sparkpilot
</RouterLink
        ><span class="desktop-only"
          >工作空间 <span class="breadcrumb">/ {{ breadcrumbTitle }}</span></span
        ><span class="topbar-note">{{ session.isAdmin ? '管理员' : '抖音助手' }}</span>
      </header>
      <main id="main-content">
        <RouterView v-slot="{ Component }">
          <Transition name="route-fade">
            <div :key="route.path" class="route-view">
              <AdminCategoryNav v-if="route.meta.adminSection" />
              <component :is="Component" />
            </div>
          </Transition>
        </RouterView>
      </main>
    </div>
    <nav class="bottom-nav" aria-label="主导航">
      <RouterLink
        v-for="link in bottomLinks"
        :key="link.to"
        :to="link.to"
        :class="{ selected: active(link.to) }"
        :aria-label="
          link.to === '/me' && hasProfileNotice ? '我的，有待查看提示' : link.name
        "
      >
        <component :is="link.icon" :size="22" /><span>{{ link.name }}</span>
        <span
          v-if="link.to === '/me' && hasProfileNotice"
          class="attention-dot bottom-nav-attention"
          aria-hidden="true"
        />
      </RouterLink>
    </nav>
  </div>
</template>
