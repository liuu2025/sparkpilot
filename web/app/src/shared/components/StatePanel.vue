<script setup lang="ts">
import { LoaderCircle, Inbox, CircleAlert } from 'lucide-vue-next'
defineProps<{ loading?: boolean; error?: string; empty?: boolean; text?: string }>()
defineEmits<{ retry: [] }>()
</script>
<template>
  <div v-if="loading || error || empty" class="state-panel" :role="error ? 'alert' : 'status'">
    <LoaderCircle v-if="loading" class="spin" :size="28" /><CircleAlert
      v-else-if="error"
      :size="28"
    /><Inbox v-else :size="32" />
    <p>{{ loading ? '正在加载…' : error || text || '暂时没有记录' }}</p>
    <button v-if="error" class="btn secondary" @click="$emit('retry')">重新加载</button>
    <slot v-if="empty && !loading && !error" />
  </div>
</template>
