<script setup lang="ts">
import { onBeforeUnmount } from 'vue'
import { useRouter } from 'vue-router'
import { useSession } from '@/modules/identity/application/session'
import ThemeToggle from '@/shared/components/ThemeToggle.vue'
const router = useRouter(),
  session = useSession()
const expired = () => {
  session.clear()
  void router.replace({ path: '/login', query: { redirect: router.currentRoute.value.fullPath } })
}
window.addEventListener('session-expired', expired)
onBeforeUnmount(() => window.removeEventListener('session-expired', expired))
</script>
<template>
  <ThemeToggle />
  <RouterView />
</template>
