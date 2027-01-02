<script setup lang="ts">
import { computed, ref } from 'vue'
import { Search, AlertTriangle } from 'lucide-vue-next'
import type { OfficialEmoji } from '../adapters/api'

const modelValue = defineModel<string>({ required: true })

const props = withDefaults(
  defineProps<{
    emojis: OfficialEmoji[]
    loading?: boolean
    compact?: boolean
  }>(),
  {
    loading: false,
    compact: false,
  },
)

const search = ref('')
const filtered = computed(() => {
  const q = search.value.trim().toLowerCase()
  if (!q) return props.emojis
  return props.emojis.filter((item) => item.name.toLowerCase().includes(q))
})

const selectedItem = computed(() =>
  props.emojis.find((item) => item.name === modelValue.value) || null,
)
const selectedUnavailable = computed(
  () => !!modelValue.value.trim() && !props.loading && !selectedItem.value,
)
</script>

<template>
  <div class="emoji-picker" :class="{ compact }">
    <p v-if="selectedUnavailable" class="notice warning emoji-warning" role="alert">
      <AlertTriangle :size="15" />
      已选表情「{{ modelValue }}」已停用或已下架，请重新选择可用表情。
    </p>

    <div v-if="emojis.length > 8" class="emoji-search">
      <Search :size="14" class="emoji-search-icon" />
      <input
        v-model="search"
        type="search"
        placeholder="搜索官方表情名称"
        aria-label="搜索官方表情"
      >
    </div>

    <p v-if="loading" class="small muted emoji-empty">正在加载官方表情…</p>
    <p v-else-if="!emojis.length" class="small muted emoji-empty">
      管理员暂未同步可用官方表情，请联系管理员同步后再选。
    </p>
    <p v-else-if="!filtered.length" class="small muted emoji-empty">没有匹配的表情</p>

    <div v-else class="emoji-grid" role="listbox" aria-label="官方表情列表">
      <button
        v-for="item in filtered"
        :key="item.id"
        type="button"
        class="emoji-tile"
        :class="{ active: modelValue === item.name }"
        role="option"
        :aria-selected="modelValue === item.name"
        :title="item.name"
        @click="modelValue = item.name"
      >
        <img
          v-if="item.image_url"
          :src="item.image_url"
          :alt="item.name"
          loading="lazy"
        >
        <span v-else class="emoji-fallback">{{ item.name.slice(0, 1) }}</span>
        <span class="emoji-name">{{ item.name }}</span>
      </button>
    </div>
  </div>
</template>

<style scoped>
.emoji-picker {
  display: grid;
  gap: 10px;
  min-width: 0;
}

.emoji-warning {
  display: flex;
  align-items: center;
  gap: 6px;
  margin: 0;
}

.emoji-search {
  position: relative;
  display: flex;
  align-items: center;
}

.emoji-search-icon {
  position: absolute;
  left: 11px;
  color: var(--muted);
  pointer-events: none;
}

.emoji-search input {
  width: 100%;
  min-height: 36px;
  padding-left: 34px;
  border-radius: 10px;
  font-size: 13px;
}

.emoji-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(74px, 1fr));
  gap: 8px;
  max-height: 280px;
  overflow-y: auto;
  padding: 2px;
  -webkit-overflow-scrolling: touch;
}

.emoji-picker.compact .emoji-grid {
  grid-template-columns: repeat(auto-fill, minmax(66px, 1fr));
  max-height: 220px;
}

.emoji-tile {
  display: grid;
  justify-items: center;
  gap: 4px;
  padding: 8px 4px;
  border-radius: 10px;
  border: 1px solid var(--line);
  background: var(--surface-raised);
  color: var(--text);
  cursor: pointer;
  transition:
    border-color 140ms ease,
    background-color 140ms ease,
    transform 120ms ease;
}

.emoji-tile:hover {
  border-color: var(--primary-border);
}

.emoji-tile.active {
  border-color: var(--primary);
  background: var(--primary-soft);
  box-shadow: 0 0 0 1px var(--primary);
}

.emoji-tile img {
  width: 36px;
  height: 36px;
  object-fit: contain;
  pointer-events: none;
}

.emoji-picker.compact .emoji-tile img {
  width: 32px;
  height: 32px;
}

.emoji-fallback {
  width: 36px;
  height: 36px;
  display: grid;
  place-items: center;
  border-radius: 8px;
  background: var(--surface-soft);
  color: var(--muted);
  font-size: 13px;
  font-weight: 600;
}

.emoji-name {
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 11px;
  line-height: 1.25;
  color: var(--text-secondary);
}

.emoji-tile.active .emoji-name {
  color: var(--primary);
  font-weight: 600;
}

.emoji-empty {
  padding: 20px 12px;
  text-align: center;
  border: 1px dashed var(--line);
  border-radius: 12px;
  margin: 0;
}
</style>
