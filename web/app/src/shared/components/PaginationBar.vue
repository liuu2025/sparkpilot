<script setup lang="ts">
import { computed } from 'vue'
const props = defineProps<{ page: number; size: number; total: number }>()
defineEmits<{ change: [page: number]; resize: [size: number] }>()
const pages = computed(() => Math.max(1, Math.ceil(props.total / props.size)))
</script>
<template>
  <nav class="pagination" aria-label="列表分页">
    <span class="muted">共 {{ total }} 条</span>
    <div class="pagination-controls">
      <label class="page-size"
        ><span class="sr-only">每页数量</span
        ><select
          :value="size"
          @change="$emit('resize', Number(($event.target as HTMLSelectElement).value))"
        >
          <option
            v-for="n in [...new Set([10, 20, 30, 50, 100, size])].sort((a, b) => a - b)"
            :key="n"
            :value="n"
          >
            {{ n }} 条/页
          </option>
        </select></label
      >
      <button
        class="btn secondary compact"
        :disabled="page <= 1"
        aria-label="上一页"
        @click="$emit('change', page - 1)"
      >
        上一页
      </button>
      <span class="page-number">{{ page }} / {{ pages }}</span>
      <button
        class="btn secondary compact"
        :disabled="page >= pages"
        aria-label="下一页"
        @click="$emit('change', page + 1)"
      >
        下一页
      </button>
    </div>
  </nav>
</template>
