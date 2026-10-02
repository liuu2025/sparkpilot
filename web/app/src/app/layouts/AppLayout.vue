<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import {
  AudioLines,
  UsersRound,
  ListChecks,
  UserRound,
  ShieldCheck,
  Clock3,
  ArrowUpRight,
} from 'lucide-vue-next'
import { useSession } from '@/modules/identity/application/session'
import { useTableViewport } from '@/shared/composables/useTableViewport'
import { useMobileKeyboard } from '@/shared/composables/useMobileKeyboard'
useTableViewport()
useMobileKeyboard()
const session = useSession(),
  route = useRoute()
const links = [
  { to: '/accounts', name: '抖音号', icon: UsersRound },
  { to: '/runs', name: '运行记录', icon: ListChecks },
  { to: '/me', name: '我的', icon: UserRound },
]
const active = (path: string) =>
  path === '/me'
    ? ['/me', '/subscription', '/admin'].some((p) => route.path.startsWith(p))
    : route.path.startsWith(path)
const admin = computed(() => route.path.startsWith('/admin'))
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
</RouterLink
        ><RouterLink to="/queue" :class="{ selected: route.path === '/queue' }">
          <Clock3 :size="20" />任务队列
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
          >工作空间 <span class="breadcrumb">/ {{ route.meta.title }}</span></span
        ><span class="topbar-note">{{ session.isAdmin ? '管理员' : '抖音助手' }}</span>
      </header>
      <main id="main-content">
        <RouterView v-slot="{ Component }">
          <Transition name="route-fade" mode="out-in">
            <div :key="route.path" class="route-view">
              <component :is="Component" />
            </div>
          </Transition>
        </RouterView>
      </main>
    </div>
    <nav class="bottom-nav" aria-label="主导航">
      <RouterLink
        v-for="link in links"
        :key="link.to"
        :to="link.to"
        :class="{ selected: active(link.to) }"
      >
        <component :is="link.icon" :size="22" /><span>{{ link.name }}</span>
      </RouterLink>
    </nav>
  </div>
</template>
