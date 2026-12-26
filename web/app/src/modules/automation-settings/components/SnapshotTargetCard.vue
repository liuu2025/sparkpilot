<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { RefreshCw, Search, Users, User, X, Check, ListChecks } from 'lucide-vue-next'
import {
  snapshotApi,
  type ConversationSnapshot,
  type SnapshotItem,
} from '../adapters/snapshotApi'
import { dateTime, errorText } from '@/shared/lib/format'
import { createBodyScrollLock } from '@/shared/lib/bodyScrollLock'

const props = defineProps<{
  uid: string
  admin: boolean
  credentialBlocked: boolean
}>()

const emit = defineEmits<{
  (e: 'summary-change', summary: string): void
}>()

const loading = ref(true)
const saving = ref(false)
const syncing = ref(false)
const error = ref('')
const pickerOpen = ref(false)
const previewExpanded = ref(false)
const snapshot = ref<ConversationSnapshot | null>(null)
const draftKeys = ref<Set<string>>(new Set())
const search = ref('')
const filter = ref<'all' | 'direct' | 'group' | 'selected'>('all')
let pollTimer: number | null = null
const scrollLock = createBodyScrollLock()

function stopPolling() {
  if (pollTimer !== null) {
    window.clearTimeout(pollTimer)
    pollTimer = null
  }
}

function schedulePolling() {
  stopPolling()
  if (snapshot.value?.sync_status !== 'syncing') return
  if (document.visibilityState === 'hidden') return
  pollTimer = window.setTimeout(() => {
    void loadSnapshot(true)
  }, 3000)
}

function onVisibilityChange() {
  if (document.visibilityState === 'hidden') {
    stopPolling()
    return
  }
  if (snapshot.value?.sync_status === 'syncing') {
    void loadSnapshot(true)
  }
}

function applySnapshot(data: ConversationSnapshot, preserveDraft = false) {
  snapshot.value = data
  if (!preserveDraft) {
    draftKeys.value = new Set(data.items.filter((i) => i.selected).map((i) => i.item_key))
  }
  const summary =
    data.target_mode === 'selected'
      ? `已选 ${data.selected_count} 个发送目标`
      : data.synced_at
        ? `已缓存 ${data.sorted_count} 个好友与群聊`
        : '尚未刷新好友列表'
  emit('summary-change', summary)
  schedulePolling()
}

async function loadSnapshot(silent = false) {
  if (!silent) {
    loading.value = true
    error.value = ''
  }
  try {
    const data = await snapshotApi.get(props.uid, props.admin)
    const wasSyncing = snapshot.value?.sync_status === 'syncing'
    applySnapshot(data, silent && pickerOpen.value)
    if (wasSyncing && data.sync_status === 'succeeded') {
      ElMessage.success(`好友列表已刷新，共读取 ${data.sorted_count} 个好友和群聊`)
    }
  } catch (e) {
    if (!silent) error.value = errorText(e)
  } finally {
    if (!silent) loading.value = false
  }
}

const savedSelectedItems = computed<SnapshotItem[]>(() =>
  (snapshot.value?.items || []).filter((item) => item.selected),
)

const selectedGroups = computed<SnapshotItem[]>(() =>
  savedSelectedItems.value.filter((item) => item.conversation_type === 2),
)
const selectedDirects = computed<SnapshotItem[]>(() =>
  savedSelectedItems.value.filter((item) => item.conversation_type !== 2),
)
const sortedSelectedItems = computed<SnapshotItem[]>(() => [
  ...selectedGroups.value,
  ...selectedDirects.value,
])
const hasBothSelectedTypes = computed(
  () => selectedGroups.value.length > 0 && selectedDirects.value.length > 0,
)

const previewItems = computed<SnapshotItem[]>(() => sortedSelectedItems.value.slice(0, 6))
const extraPreviewCount = computed(() => Math.max(0, sortedSelectedItems.value.length - 6))

const missingSelectedCount = computed(
  () => savedSelectedItems.value.filter((item) => !item.present_in_last_sync).length,
)

const filteredItems = computed<SnapshotItem[]>(() => {
  const list = snapshot.value?.items || []
  const q = search.value.trim().toLowerCase()
  return list.filter((item) => {
    if (filter.value === 'direct' && item.conversation_type !== 1) return false
    if (filter.value === 'group' && item.conversation_type !== 2) return false
    if (filter.value === 'selected' && !draftKeys.value.has(item.item_key)) return false
    if (q) {
      return (item.display_name || '').toLowerCase().includes(q)
    }
    return true
  })
})

const counts = computed(() => {
  const list = snapshot.value?.items || []
  let direct = 0
  let group = 0
  for (const item of list) {
    if (item.conversation_type === 1) direct++
    else if (item.conversation_type === 2) group++
  }
  return { all: list.length, direct, group }
})

function openPicker() {
  if (!snapshot.value) return
  draftKeys.value = new Set(snapshot.value.items.filter((i) => i.selected).map((i) => i.item_key))
  search.value = ''
  filter.value = 'all'
  error.value = ''
  pickerOpen.value = true
  scrollLock.lock()
}

function closePicker() {
  pickerOpen.value = false
  scrollLock.unlock()
}

function toggleItem(key: string) {
  if (props.admin) return
  const next = new Set(draftKeys.value)
  if (next.has(key)) next.delete(key)
  else next.add(key)
  draftKeys.value = next
}

function selectFiltered() {
  if (props.admin) return
  const next = new Set(draftKeys.value)
  for (const item of filteredItems.value) {
    if (item.present_in_last_sync) next.add(item.item_key)
  }
  draftKeys.value = next
}

function clearFiltered() {
  if (props.admin) return
  const next = new Set(draftKeys.value)
  for (const item of filteredItems.value) {
    next.delete(item.item_key)
  }
  draftKeys.value = next
}

async function confirmRefreshFriends() {
  if (syncing.value || snapshot.value?.sync_status === 'syncing') return
  try {
    await ElMessageBox.confirm(
      '刷新好友列表会在后台只读拉取该抖音号的全部好友和群聊，大约需要 30–80 秒；过程中不会发送任何消息，也不会影响已勾选的目标。确认开始刷新吗？',
      '确认刷新好友列表',
      {
        confirmButtonText: '开始刷新',
        cancelButtonText: '取消',
        type: 'info',
      },
    )
  } catch {
    return
  }
  error.value = ''
  syncing.value = true
  try {
    const data = await snapshotApi.sync(props.uid, props.admin)
    applySnapshot(data, pickerOpen.value)
    ElMessage.success('已开始刷新好友列表，完成后会自动更新')
  } catch (e) {
    error.value = errorText(e)
  } finally {
    syncing.value = false
  }
}

async function saveSelection() {
  if (props.admin) return
  if (draftKeys.value.size === 0) {
    error.value = '请至少勾选一个好友或群聊'
    return
  }
  error.value = ''
  saving.value = true
  try {
    const data = await snapshotApi.saveSelection(props.uid, {
      target_mode: 'selected',
      selected_keys: [...draftKeys.value],
    })
    applySnapshot(data, false)
    closePicker()
    ElMessage.success(`已保存 ${data.selected_count} 个发送目标`)
  } catch (e) {
    error.value = errorText(e)
  } finally {
    saving.value = false
  }
}

function onKeydown(e: KeyboardEvent) {
  if (e.key === 'Escape' && pickerOpen.value) closePicker()
}

watch(
  () => props.uid,
  () => {
    closePicker()
    previewExpanded.value = false
    void loadSnapshot(false)
  },
)

onMounted(() => {
  void loadSnapshot(false)
  window.addEventListener('keydown', onKeydown)
  document.addEventListener('visibilitychange', onVisibilityChange)
})

onBeforeUnmount(() => {
  stopPolling()
  scrollLock.unlock()
  window.removeEventListener('keydown', onKeydown)
  document.removeEventListener('visibilitychange', onVisibilityChange)
})
</script>

<template>
  <section class="panel stack target-summary-card">
    <div class="section-head">
      <div>
        <h2>发送目标</h2>
        <p class="small muted">勾选需要每日发送消息的好友或群聊，修改后自动按已选目标执行。</p>
      </div>
    </div>

    <p v-if="error && !pickerOpen" class="notice error" role="alert">{{ error }}</p>
    <p v-else-if="loading" class="small muted">正在读取好友列表…</p>

    <template v-else-if="snapshot">
      <div class="summary-stats">
        <span class="stat-pill">
          <template v-if="snapshot.sync_status === 'syncing'">正在后台刷新…</template>
          <template v-else-if="snapshot.synced_at">
            共 {{ snapshot.sorted_count }}（好友 {{ snapshot.direct_count }} / 群聊
            {{ snapshot.group_count }}）
          </template>
          <template v-else>尚未刷新好友列表</template>
        </span>
        <span v-if="snapshot.synced_at" class="stat-pill subtle">
          上次刷新：{{ dateTime(snapshot.synced_at) }}
        </span>
        <span v-if="snapshot.target_mode === 'selected'" class="stat-pill accent">
          已选 {{ snapshot.selected_count
          }}<template v-if="snapshot.selected_count > 0">
            （好友 {{ selectedDirects.length }} / 群聊 {{ selectedGroups.length }}）</template
          >
        </span>
      </div>

      <p v-if="snapshot.sync_status === 'failed' && snapshot.sync_error" class="notice warning">
        上次刷新失败：{{ snapshot.sync_error }}
      </p>
      <p v-if="snapshot.synced_at && !snapshot.sync_complete" class="notice warning">
        上次列表未完全同步结束，如有遗漏可稍后再次刷新好友列表。
      </p>
      <p v-if="missingSelectedCount > 0" class="notice warning">
        有 {{ missingSelectedCount }} 个已选目标在上次刷新时未出现在主列表中，请检查是否需要调整。
      </p>

      <div v-if="sortedSelectedItems.length" class="selected-preview-wrap">
        <div v-if="previewExpanded && hasBothSelectedTypes" class="selected-groups expanded">
          <div class="selected-group">
            <span class="group-label">群聊 ({{ selectedGroups.length }})</span>
            <div class="selected-preview">
              <span v-for="item in selectedGroups" :key="item.item_key" class="preview-chip is-group">
                <Users :size="12" class="chip-icon" />
                {{ item.display_name || '未命名群聊' }}
              </span>
            </div>
          </div>
          <div class="selected-group">
            <span class="group-label">好友 ({{ selectedDirects.length }})</span>
            <div class="selected-preview">
              <span v-for="item in selectedDirects" :key="item.item_key" class="preview-chip">
                {{ item.display_name || '未命名好友' }}
              </span>
            </div>
          </div>
        </div>
        <div v-else class="selected-preview" :class="{ expanded: previewExpanded }">
          <span
            v-for="item in previewExpanded ? sortedSelectedItems : previewItems"
            :key="item.item_key"
            class="preview-chip"
            :class="{ 'is-group': item.conversation_type === 2 }"
          >
            <Users v-if="item.conversation_type === 2" :size="12" class="chip-icon" />
            {{ item.display_name || (item.conversation_type === 2 ? '未命名群聊' : '未命名好友') }}
          </span>
          <button
            v-if="!previewExpanded && extraPreviewCount > 0"
            type="button"
            class="preview-chip more"
            aria-expanded="false"
            @click="previewExpanded = true"
          >
            +{{ extraPreviewCount }} 展开
          </button>
        </div>
        <button
          v-if="previewExpanded && extraPreviewCount > 0"
          type="button"
          class="preview-chip more collapse-btn"
          aria-expanded="true"
          @click="previewExpanded = false"
        >
          收起
        </button>
      </div>
      <p v-else-if="snapshot.items.length" class="small muted">
        已拉取好友列表，点击下方“选择好友 / 群聊”勾选要发送的对象。
      </p>

      <div class="card-actions">
        <button
          type="button"
          class="btn"
          :disabled="!snapshot.items.length"
          @click="openPicker"
        >
          <ListChecks :size="17" />
          {{ admin ? '查看好友 / 群聊' : '选择好友 / 群聊' }}
        </button>
        <button
          type="button"
          class="btn secondary"
          :disabled="
            syncing || loading || credentialBlocked || snapshot.sync_status === 'syncing'
          "
          @click="confirmRefreshFriends"
        >
          <RefreshCw
            :size="16"
            :class="{ spin: syncing || snapshot.sync_status === 'syncing' }"
          />
          {{ snapshot.sync_status === 'syncing' ? '正在刷新…' : '刷新好友列表' }}
        </button>
      </div>
    </template>
  </section>

  <!-- Comfortable sheet/modal picker (no cramped inner box, not cluttered full-screen) -->
  <Teleport to="body">
    <Transition name="picker-fade">
      <div
        v-if="pickerOpen && snapshot"
        class="picker-backdrop"
        role="dialog"
        aria-modal="true"
        aria-label="选择发送目标"
        @click.self="closePicker"
      >
        <div class="picker-sheet">
          <div class="picker-head">
            <div>
              <h3>{{ admin ? '好友与群聊列表' : '选择发送目标' }}</h3>
              <p class="small muted">
                共 {{ counts.all }} 个主列表会话（不含陌生人与折叠群）
              </p>
            </div>
            <button
              type="button"
              class="icon-btn picker-close"
              aria-label="关闭"
              @click="closePicker"
            >
              <X :size="19" />
            </button>
          </div>

          <div class="picker-toolbar">
            <div class="search-field">
              <Search :size="15" class="search-icon" />
              <input
                v-model="search"
                type="search"
                placeholder="搜索好友备注、昵称或群名"
                aria-label="搜索好友或群聊"
              >
            </div>
            <div class="picker-tabs">
              <button
                v-for="tab in [
                  { key: 'all', label: `全部 (${counts.all})` },
                  { key: 'direct', label: `好友 (${counts.direct})` },
                  { key: 'group', label: `群聊 (${counts.group})` },
                  { key: 'selected', label: `已选 (${draftKeys.size})` },
                ]"
                :key="tab.key"
                type="button"
                class="picker-tab"
                :class="{ active: filter === tab.key }"
                @click="filter = tab.key as typeof filter"
              >
                {{ tab.label }}
              </button>
            </div>
            <div v-if="!admin && filteredItems.length" class="picker-bulk">
              <span class="small muted">匹配 {{ filteredItems.length }} 项</span>
              <div class="picker-bulk-btns">
                <button type="button" class="text-button" @click="selectFiltered">全选当前</button>
                <button type="button" class="text-button" @click="clearFiltered">取消当前</button>
              </div>
            </div>
            <p v-if="error" class="notice error" role="alert">{{ error }}</p>
          </div>

          <div class="picker-list" role="list">
            <button
              v-for="item in filteredItems"
              :key="item.item_key"
              type="button"
              class="picker-row"
              :class="{
                selected: draftKeys.has(item.item_key),
                absent: !item.present_in_last_sync,
                readonly: admin,
              }"
              @click="toggleItem(item.item_key)"
            >
              <span v-if="!admin" class="row-check" :class="{ checked: draftKeys.has(item.item_key) }">
                <Check v-if="draftKeys.has(item.item_key)" :size="13" :stroke-width="3" />
              </span>
              <span class="row-icon">
                <Users v-if="item.conversation_type === 2" :size="16" />
                <User v-else :size="16" />
              </span>
              <span class="row-name">
                {{
                  item.display_name ||
                  (item.conversation_type === 2 ? '未命名群聊' : '未命名好友')
                }}
              </span>
              <span class="row-meta">
                <span class="tag">
                  {{
                    item.conversation_type === 2
                      ? item.member_count
                        ? `群 · ${item.member_count}人`
                        : '群聊'
                      : '好友'
                  }}
                </span>
                <span v-if="!item.present_in_last_sync" class="tag warn">上次未见</span>
              </span>
            </button>
            <p v-if="!filteredItems.length" class="small muted picker-empty">没有匹配的好友或群聊</p>
          </div>

          <div class="picker-foot">
            <span class="picker-count">
              已选 <strong>{{ draftKeys.size }}</strong> 个目标
            </span>
            <div class="picker-foot-actions">
              <button type="button" class="btn secondary" @click="closePicker">
                {{ admin ? '关闭' : '取消' }}
              </button>
              <button
                v-if="!admin"
                type="button"
                class="btn"
                :disabled="saving || draftKeys.size === 0"
                @click="saveSelection"
              >
                {{ saving ? '保存中…' : '保存目标' }}
              </button>
            </div>
          </div>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<style scoped>
.summary-stats {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.stat-pill {
  padding: 5px 10px;
  border-radius: 8px;
  font-size: 12px;
  font-weight: 500;
  color: var(--text-secondary);
  background: var(--surface-soft);
  border: 1px solid var(--line);
}

.stat-pill.subtle {
  color: var(--muted);
}

.stat-pill.accent {
  color: var(--primary);
  background: var(--primary-soft);
  border-color: var(--primary-border);
}

.selected-preview-wrap {
  display: grid;
  gap: 8px;
}

.selected-groups.expanded {
  display: grid;
  gap: 10px;
  max-height: 240px;
  overflow-y: auto;
  padding-right: 4px;
  -webkit-overflow-scrolling: touch;
}

.selected-group {
  display: grid;
  gap: 6px;
}

.group-label {
  font-size: 12px;
  font-weight: 500;
  color: var(--muted);
}

.selected-preview {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.selected-preview.expanded {
  max-height: 220px;
  overflow-y: auto;
  padding-right: 4px;
  -webkit-overflow-scrolling: touch;
}

.preview-chip {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  max-width: 100%;
  overflow-wrap: anywhere;
  padding: 4px 10px;
  border-radius: 8px;
  font-size: 12px;
  line-height: 1.4;
  color: var(--text);
  background: var(--surface-soft);
  border: 1px solid var(--line);
}

.preview-chip.is-group {
  color: var(--primary);
  background: var(--primary-soft);
  border-color: var(--primary-border);
}

.chip-icon {
  flex: 0 0 auto;
}

.preview-chip.more {
  color: var(--primary);
  background: var(--surface-raised);
  border-color: var(--primary-border);
  font-weight: 600;
  cursor: pointer;
}

.collapse-btn {
  justify-self: start;
}

.card-actions {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px;
}

.card-actions .btn {
  min-height: 44px;
  justify-content: center;
}

/* Comfortable Modal / Bottom Sheet Picker */
.picker-backdrop {
  position: fixed;
  inset: 0;
  z-index: 1200;
  background: var(--overlay);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 20px;
  overscroll-behavior: contain;
  touch-action: none;
}

.picker-sheet {
  width: min(560px, 100%);
  height: min(76vh, 660px);
  display: flex;
  flex-direction: column;
  border-radius: 18px;
  border: 1px solid var(--line-strong);
  background: var(--surface);
  box-shadow: var(--shadow-medium);
  overflow: hidden;
  overscroll-behavior: contain;
  touch-action: auto;
}

.picker-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  padding: 16px 18px 12px;
  border-bottom: 1px solid var(--line-soft);
}

.picker-head h3 {
  margin: 0;
  font-size: 16px;
  font-weight: 600;
  color: var(--text);
}

.picker-close {
  flex: 0 0 auto;
  width: 36px;
  height: 36px;
}

.picker-toolbar {
  display: grid;
  gap: 10px;
  padding: 12px 18px;
  border-bottom: 1px solid var(--line-soft);
  background: var(--surface-raised);
}

.search-field {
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

.search-field input {
  width: 100%;
  min-height: 40px;
  padding-left: 36px;
  border-radius: 10px;
}

.picker-tabs {
  display: flex;
  gap: 6px;
  overflow-x: auto;
  overscroll-behavior: contain;
  scrollbar-width: none;
}

.picker-tabs::-webkit-scrollbar {
  display: none;
}

.picker-tab {
  flex: 0 0 auto;
  padding: 6px 12px;
  border-radius: 8px;
  border: 1px solid transparent;
  background: var(--surface-soft);
  color: var(--text-secondary);
  font-size: 12px;
  font-weight: 500;
  white-space: nowrap;
  cursor: pointer;
}

.picker-tab.active {
  background: var(--primary);
  color: var(--on-primary);
}

.picker-bulk {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.picker-bulk-btns {
  display: inline-flex;
  gap: 14px;
}

.picker-list {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  overscroll-behavior: contain;
  touch-action: pan-y;
  padding: 12px 18px;
  display: grid;
  align-content: start;
  gap: 8px;
  -webkit-overflow-scrolling: touch;
}

.picker-row {
  width: 100%;
  min-height: 50px;
  padding: 10px 12px;
  border-radius: 12px;
  border: 1px solid var(--line);
  background: var(--surface-raised);
  color: var(--text);
  display: flex;
  align-items: center;
  gap: 10px;
  text-align: left;
  cursor: pointer;
  transition:
    border-color 140ms ease,
    background-color 140ms ease;
}

.picker-row.selected {
  border-color: var(--primary);
  background: var(--primary-soft);
}

.picker-row.absent {
  opacity: 0.72;
}

.picker-row.readonly {
  cursor: default;
}

.row-check {
  width: 20px;
  height: 20px;
  border-radius: 6px;
  border: 1.5px solid var(--line-strong);
  background: var(--input-bg);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: 0 0 auto;
  color: var(--on-primary);
}

.row-check.checked {
  border-color: var(--primary);
  background: var(--primary);
}

.row-icon {
  display: inline-flex;
  color: var(--muted);
  flex: 0 0 auto;
}

.row-name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 14px;
  font-weight: 500;
}

.row-meta {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  flex: 0 0 auto;
}

.tag {
  padding: 2px 7px;
  border-radius: 6px;
  font-size: 12px;
  color: var(--text-secondary);
  background: var(--surface-soft);
  border: 1px solid var(--line);
}

.tag.warn {
  color: var(--warning-text);
  background: var(--warning-bg);
  border-color: var(--warning-border);
}

.picker-empty {
  padding: 36px 12px;
  text-align: center;
}

.picker-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 12px 18px calc(12px + env(safe-area-inset-bottom));
  border-top: 1px solid var(--line-soft);
  background: var(--surface-raised);
}

.picker-count {
  font-size: 13px;
  color: var(--text-secondary);
  font-variant-numeric: tabular-nums;
}

.picker-count strong {
  color: var(--text);
  font-size: 15px;
}

.picker-foot-actions {
  display: inline-flex;
  gap: 8px;
}

.picker-foot-actions .btn {
  min-height: 42px;
}

.picker-fade-enter-active,
.picker-fade-leave-active {
  transition: opacity 160ms ease;
}

.picker-fade-enter-from,
.picker-fade-leave-to {
  opacity: 0;
}

@media (max-width: 767px) {
  .card-actions {
    grid-template-columns: 1fr;
  }

  .picker-backdrop {
    align-items: flex-end;
    padding: 0;
  }

  .picker-sheet {
    width: 100%;
    height: min(82vh, 680px);
    border-radius: 20px 20px 0 0;
    border-bottom: none;
  }
}
</style>
