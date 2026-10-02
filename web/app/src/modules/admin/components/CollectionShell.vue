<script setup lang="ts">
import PageHeader from '@/shared/components/PageHeader.vue'
import StatePanel from '@/shared/components/StatePanel.vue'
import PaginationBar from '@/shared/components/PaginationBar.vue'
defineProps<{
  title: string
  description?: string
  loading: boolean
  error: string
  total: number
  page: number
  size: number
}>()
defineEmits<{ reload: []; page: [value: number]; size: [value: number] }>()
</script>
<template>
  <PageHeader :title="title" :description="description" back="/admin" />
  <section class="panel records-panel">
    <div class="records-top"><slot name="filters" /></div>
    <StatePanel
      :loading="loading"
      :error="error"
      :empty="!total"
      @retry="$emit('reload')"
    /><template v-if="!loading && !error"><slot /></template
    ><PaginationBar
      :page="page"
      :size="size"
      :total="total"
      @change="$emit('page', $event)"
      @resize="$emit('size', $event)"
    />
  </section>
</template>
