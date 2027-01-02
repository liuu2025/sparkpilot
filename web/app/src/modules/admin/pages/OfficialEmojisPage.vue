<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { RefreshCw, Search, AlertTriangle } from 'lucide-vue-next'
import PageHeader from '@/shared/components/PageHeader.vue'
import {
  officialEmojiApi,
  type OfficialEmoji,
  type OfficialEmojiSyncAccount,
  type OfficialEmojiSyncState,
} from '@/modules/emoji/adapters/api'
import { dateTime, errorText } from '@/shared/lib/format'

const emojis = ref<OfficialEmoji[]>([])
const syncState = ref<OfficialEmojiSyncState>({ status: 'idle', synced_count: 0 })
const syncAccounts = ref<OfficialEmojiSyncAccount[]>([])
const selectedUID = ref('')
const loading = ref(true)
const error = ref('')
const busySync = ref(false)
const updatingId = ref<number | null>(null)
const search = ref('')
const filter = ref<'all' | 'enabled' | 'disabled' | 'unavailable' | 'duplicate'>('all')
let pollTimer: number | null = null

function stopPolling() {
  if (pollTimer !== null) {
    window.clearTimeout(pollTimer)
    pollTimer = null
  }
}

function schedulePolling() {
  stopPolling()
  if (syncState.value.status !== 'syncing') return
  pollTimer = window.setTimeout(() => {
    void load(true)
  }, 2500)
}

async function load(silent = false) {
  if (!silent) {
    loading.value = true
    error.value = ''
  }
  try {
    const res = await officialEmojiApi.listAdmin()
    const wasSyncing = syncState.value.status === 'syncing'
    emojis.value = res.emojis
    syncState.value = res.sync_state
    syncAccounts.value = res.sync_accounts
    if (wasSyncing && res.sync_state.status === 'succeeded') {
      ElMessage.success(`已同步 ${res.sync_state.synced_count} 个官方表情`)
    } else if (wasSyncing && res.sync_state.status === 'failed') {
      ElMessage.error(res.sync_state.error || '同步失败')
    }
    schedulePolling()
  } catch (e) {
    if (!silent) error.value = errorText(e)
  } finally {
    if (!silent) loading.value = false
  }
}

async function triggerSync() {
  if (busySync.value || syncState.value.status === 'syncing') return
  busySync.value = true
  error.value = ''
  try {
    const res = await officialEmojiApi.sync(selectedUID.value)
    syncState.value = res.sync_state
    ElMessage.success('已开始获取官方表情，完成后会自动刷新')
    schedulePolling()
  } catch (e) {
    error.value = errorText(e)
  } finally {
    busySync.value = false
  }
}

async function toggleEnabled(item: OfficialEmoji, next: boolean) {
  updatingId.value = item.id
  error.value = ''
  try {
    const updated = await officialEmojiApi.update(item.id, { enabled: next })
    const idx = emojis.value.findIndex((e) => e.id === item.id)
    if (idx >= 0) emojis.value[idx] = updated
    ElMessage.success(next ? `已启用「${item.name}」` : `已停用「${item.name}」`)
  } catch (e) {
    error.value = errorText(e)
  } finally {
    updatingId.value = null
  }
}

const counts = computed(() => {
  let enabled = 0
  let disabled = 0
  let unavailable = 0
  let duplicate = 0
  for (const e of emojis.value) {
    if (!e.available) unavailable++
    else if (e.enabled) enabled++
    else disabled++
    if (e.duplicate) duplicate++
  }
  return { all: emojis.value.length, enabled, disabled, unavailable, duplicate }
})

const filtered = computed(() => {
  const q = search.value.trim().toLowerCase()
  return emojis.value.filter((item) => {
    if (filter.value === 'enabled' && !(item.available && item.enabled)) return false
    if (filter.value === 'disabled' && !(item.available && !item.enabled)) return false
    if (filter.value === 'unavailable' && item.available) return false
    if (filter.value === 'duplicate' && !item.duplicate) return false
    if (q) return item.name.toLowerCase().includes(q)
    return true
  })
})

onMounted(() => void load(false))
onBeforeUnmount(stopPolling)
</script>

<template>
  <div class="stack">
    <PageHeader
      title="官方表情管理"
      back="/admin"
      description="从抖音聊天页实时同步官方表情，并控制用户可选范围。停用或已下架的表情将禁止新选与继续发送。"
    />

    <p v-if="error" class="notice error" role="alert">{{ error }}</p>

    <section class="panel stack">
      <div class="sync-row">
        <div class="sync-info">
          <h2>实时获取官方表情</h2>
          <p class="small muted">
            <template v-if="syncState.status === 'syncing'">
              正在从抖音聊天页读取并缓存表情缩略图…
            </template>
            <template v-else-if="syncState.last_synced_at">
              上次同步：{{ dateTime(syncState.last_synced_at) }} · 共 {{ counts.all }} 个（启用
              {{ counts.enabled }} / 停用 {{ counts.disabled }} / 下架 {{ counts.unavailable }}）
            </template>
            <template v-else>尚未同步官方表情，请先选择可用抖音号后点击获取。</template>
          </p>
        </div>
        <div class="sync-controls">
          <select v-model="selectedUID" aria-label="选择用于同步的抖音号">
            <option value="">自动选择可用账号</option>
            <option
              v-for="acc in syncAccounts"
              :key="acc.douyin_uid"
              :value="acc.douyin_uid"
            >
              {{ acc.nickname || acc.douyin_uid }}（归属 {{ acc.owner_platform_account }}）
            </option>
          </select>
          <button
            type="button"
            class="btn"
            :disabled="busySync || syncState.status === 'syncing' || !syncAccounts.length"
            @click="triggerSync"
          >
            <RefreshCw
              :size="16"
              :class="{ spin: busySync || syncState.status === 'syncing' }"
            />
            {{ syncState.status === 'syncing' ? '正在获取…' : '获取官方表情' }}
          </button>
        </div>
      </div>
      <p v-if="!syncAccounts.length" class="notice warning">
        当前没有可用于同步的有效已登录抖音号，请先在平台登录一个抖音号。
      </p>
      <p v-if="syncState.status === 'failed' && syncState.error" class="notice error">
        上次同步失败：{{ syncState.error }}
      </p>
    </section>

    <section class="panel stack">
      <div class="toolbar">
        <div class="search-wrap">
          <Search :size="15" class="search-icon" />
          <input v-model="search" type="search" placeholder="搜索表情名称" aria-label="搜索表情">
        </div>
        <div class="filter-tabs">
          <button
            v-for="tab in [
              { key: 'all', label: `全部 (${counts.all})` },
              { key: 'enabled', label: `已启用 (${counts.enabled})` },
              { key: 'disabled', label: `已停用 (${counts.disabled})` },
              { key: 'unavailable', label: `已下架 (${counts.unavailable})` },
              { key: 'duplicate', label: `重名 (${counts.duplicate})` },
            ]"
            :key="tab.key"
            type="button"
            class="tab-btn"
            :class="{ active: filter === tab.key }"
            @click="filter = tab.key as typeof filter"
          >
            {{ tab.label }}
          </button>
        </div>
      </div>

      <p v-if="loading" class="small muted">正在读取表情库…</p>
      <p v-else-if="!filtered.length" class="small muted empty-tip">没有符合条件的官方表情</p>
      <div v-else class="admin-emoji-grid">
        <article
          v-for="item in filtered"
          :key="item.id"
          class="admin-emoji-card"
          :class="{ mutedCard: !item.available || !item.enabled }"
        >
          <div class="card-top">
            <img v-if="item.image_url" :src="item.image_url" :alt="item.name" loading="lazy">
            <span v-else class="img-placeholder">{{ item.name.slice(0, 1) }}</span>
            <el-switch
              :model-value="item.enabled"
              :disabled="!item.available || updatingId === item.id"
              :loading="updatingId === item.id"
              :aria-label="`启用${item.name}`"
              @change="(val: boolean | string | number) => toggleEnabled(item, Boolean(val))"
            />
          </div>
          <strong class="card-name">{{ item.name }}</strong>
          <div class="card-badges">
            <span v-if="!item.available" class="badge danger">已下架</span>
            <span v-else-if="item.enabled" class="badge ok">已启用</span>
            <span v-else class="badge off">已停用</span>
            <span v-if="item.duplicate" class="badge warn" title="抖音面板存在同名表情，发送时将被拦截">
              <AlertTriangle :size="11" /> 重名
            </span>
          </div>
        </article>
      </div>
    </section>
  </div>
</template>

<style scoped>
.sync-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
}

.sync-info p {
  margin: 6px 0 0;
}

.sync-controls {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  align-items: center;
}

.sync-controls select {
  min-height: 40px;
  min-width: 210px;
}

.toolbar {
  display: grid;
  gap: 12px;
}

.search-wrap {
  position: relative;
  display: flex;
  align-items: center;
}

.search-icon {
  position: absolute;
  left: 12px;
  color: var(--muted);
  pointer-events: none;
}

.search-wrap input {
  width: 100%;
  max-width: 340px;
  padding-left: 36px;
}

.filter-tabs {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.tab-btn {
  padding: 6px 12px;
  border-radius: 8px;
  border: 1px solid var(--line);
  background: var(--surface-soft);
  color: var(--text-secondary);
  font-size: 12px;
  cursor: pointer;
}

.tab-btn.active {
  background: var(--primary);
  border-color: var(--primary);
  color: var(--on-primary);
}

.admin-emoji-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(140px, 1fr));
  gap: 10px;
}

.admin-emoji-card {
  display: grid;
  gap: 8px;
  padding: 12px;
  border-radius: 12px;
  border: 1px solid var(--line);
  background: var(--surface-raised);
}

.admin-emoji-card.mutedCard {
  opacity: 0.72;
}

.card-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.card-top img {
  width: 44px;
  height: 44px;
  object-fit: contain;
}

.img-placeholder {
  width: 44px;
  height: 44px;
  border-radius: 8px;
  display: grid;
  place-items: center;
  background: var(--surface-soft);
  color: var(--muted);
  font-weight: 600;
}

.card-name {
  font-size: 13px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.card-badges {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}

.badge {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  padding: 2px 6px;
  border-radius: 6px;
  font-size: 11px;
}

.badge.ok {
  color: var(--success-text);
  background: var(--success-bg);
}

.badge.off {
  color: var(--muted);
  background: var(--surface-soft);
}

.badge.danger {
  color: var(--danger-text);
  background: var(--danger-bg);
}

.badge.warn {
  color: var(--warning-text);
  background: var(--warning-bg);
}

.empty-tip {
  padding: 24px;
  text-align: center;
}
</style>
