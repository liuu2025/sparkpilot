<script setup lang="ts">
import { onBeforeUnmount, onMounted } from 'vue'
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
const activity = () => void session.touch()
const visible = () => {
  if (!document.hidden) activity()
}
onMounted(() => {
  window.addEventListener('pointerdown', activity, { passive: true })
  window.addEventListener('keydown', activity)
  window.addEventListener('touchstart', activity, { passive: true })
  document.addEventListener('visibilitychange', visible)
})
onBeforeUnmount(() => {
  window.removeEventListener('session-expired', expired)
  window.removeEventListener('pointerdown', activity)
  window.removeEventListener('keydown', activity)
  window.removeEventListener('touchstart', activity)
  document.removeEventListener('visibilitychange', visible)
})
</script>
<template>
  <ThemeToggle />
  <RouterView />
</template>
