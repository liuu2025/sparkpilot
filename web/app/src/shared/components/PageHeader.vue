<script setup lang="ts">
import { useRouter } from 'vue-router'
const props = defineProps<{
  title: string
  description?: string
  back?: string
  backLabel?: string
}>()
const router = useRouter()
function goBack() {
  const previous = window.history.state?.back
  if (props.back && typeof previous === 'string' && previous.split('?')[0] === props.back)
    router.back()
  else if (props.back) void router.push(props.back)
}
</script>
<template>
  <header class="page-header">
    <div class="min-zero">
      <a v-if="back" :href="back" class="back-link" @click.prevent="goBack"
        >← {{ backLabel || '返回' }}</a
      >
      <h1>{{ title }}</h1>
      <p v-if="description" class="muted">{{ description }}</p>
    </div>
    <div class="header-actions"><slot /></div>
  </header>
</template>
