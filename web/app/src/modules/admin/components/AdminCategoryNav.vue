<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'

const route = useRoute()
const groups = {
  accounts: {
    title: '账号管理',
    links: [
      { to: '/admin/users', label: '平台账号' },
      { to: '/admin/accounts', label: '全部抖音号' },
      { to: '/admin/bindings', label: '归属历史' },
      { to: '/admin/login-attempts', label: '添加记录' },
    ],
  },
  runs: {
    title: '运行管理',
    links: [
      { to: '/admin/runs', label: '全部运行记录' },
      { to: '/admin/queue', label: '任务队列' },
    ],
  },
  benefits: {
    title: '权益管理',
    links: [
      { to: '/admin/packages', label: '套餐管理' },
      { to: '/admin/codes', label: '卡密管理', matches: ['/admin/codes', '/admin/quota-codes', '/admin/hub-redemptions'] },
      { to: '/admin/quota', label: '额度管理' },
      { to: '/admin/authorization', label: '长期授权' },
    ],
  },
} as const

const accountRunScope = computed(
  () => route.path === '/admin/runs' && route.query.scope === 'account',
)
const group = computed(
  () =>
    groups[accountRunScope.value ? 'accounts' : (route.meta.adminSection as keyof typeof groups)],
)
const active = (link: { to: string; matches?: readonly string[] }) =>
  (accountRunScope.value && link.to === '/admin/users') ||
  (link.matches || [link.to]).some(
    (path) => route.path === path || route.path.startsWith(path + '/'),
  )
</script>

<template>
  <nav v-if="group" class="admin-category-nav" :aria-label="group.title">
    <strong>{{ group.title }}</strong>
    <div class="admin-category-tabs">
      <RouterLink
        v-for="link in group.links"
        :key="link.to"
        :to="link.to"
        :class="{ active: active(link) }"
      >
        {{ link.label }}
      </RouterLink>
    </div>
  </nav>
</template>

<style scoped>
.admin-category-nav {
  display: flex;
  align-items: center;
  gap: 18px;
  margin-bottom: 22px;
  min-width: 0;
}

.admin-category-nav > strong {
  flex: 0 0 auto;
  font-size: 14px;
}

.admin-category-tabs {
  display: flex;
  gap: 8px;
  min-width: 0;
  overflow-x: auto;
  scrollbar-width: none;
}

.admin-category-tabs::-webkit-scrollbar {
  display: none;
}

.admin-category-tabs a {
  flex: 0 0 auto;
  color: var(--muted);
  background: var(--surface-muted);
  border: 1px solid var(--line);
  border-radius: 10px;
  padding: 9px 13px;
  font-size: 13px;
}

.admin-category-tabs a.active {
  color: var(--primary);
  border-color: var(--primary);
  background: var(--primary-soft);
  font-weight: 600;
}

@media (max-width: 767px) {
  .admin-category-nav {
    display: grid;
    gap: 10px;
    margin: -4px 0 18px;
  }
}
</style>
