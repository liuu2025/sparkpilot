<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { RefreshCw, Search, Users, User, X, Check, ListChecks, MessageSquareText, SmilePlus, ChevronLeft, ChevronRight } from 'lucide-vue-next'
import {
  snapshotApi,
  type ConversationSnapshot,
  type SnapshotItem,
  type SnapshotTargetContentUpdateItem,
  type TargetContentMode,
} from '../adapters/snapshotApi'
import { officialEmojiApi, type OfficialEmoji } from '@/modules/emoji/adapters/api'
import OfficialEmojiPicker from '@/modules/emoji/components/OfficialEmojiPicker.vue'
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
const contentEditorOpen = ref(false)
const contentSaving = ref(false)
const contentError = ref('')
const contentSearch = ref('')
const activeContentKey = ref('')
const mobileContentView = ref<'list' | 'detail'>('list')
const contentDrafts = ref<Record<string, SnapshotTargetContentUpdateItem>>({})
const emojis = ref<OfficialEmoji[]>([])
const emojisLoading = ref(false)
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

const emojiNameSet = computed(() => new Set(emojis.value.map((e) => e.name)))

function isEmojiUnavailable(name?: string) {
  const trimmed = (name || '').trim()
  if (!trimmed || emojisLoading.value) return false
  return !emojiNameSet.value.has(trimmed)
}

const unavailableEmojiTargetCount = computed(
  () =>
    savedSelectedItems.value.filter(
      (item) => item.content_mode === 'emoji' && isEmojiUnavailable(item.emoji_name),
    ).length,
)

const overrideCount = computed(
  () =>
    savedSelectedItems.value.filter((item) => item.content_mode && item.content_mode !== 'default')
      .length,
)

function targetContentBadge(item: SnapshotItem) {
  if (item.content_mode === 'text') return '文本'
  if (item.content_mode === 'emoji') {
    const name = item.emoji_name || '表情'
    return isEmojiUnavailable(name) ? `不可用:${name}` : name
  }
  return ''
}

const contentFilteredItems = computed(() => {
  const q = contentSearch.value.trim().toLowerCase()
  if (!q) return sortedSelectedItems.value
  return sortedSelectedItems.value.filter((item) =>
    (item.display_name || '').toLowerCase().includes(q),
  )
})

const activeContentItem = computed(
  () => sortedSelectedItems.value.find((item) => item.item_key === activeContentKey.value) || null,
)

const activeDraft = computed<SnapshotTargetContentUpdateItem | null>(() =>
  activeContentKey.value ? contentDrafts.value[activeContentKey.value] || null : null,
)

async function loadEmojis() {
  emojisLoading.value = true
  try {
    const res = await officialEmojiApi.listPublic()
    emojis.value = res.emojis
  } catch {
    emojis.value = []
  } finally {
    emojisLoading.value = false
  }
}

const activeContentIndex = computed(() =>
  sortedSelectedItems.value.findIndex((item) => item.item_key === activeContentKey.value),
)

const contentOverrideDraftCount = computed(
  () =>
    Object.values(contentDrafts.value).filter((d) => d.content_mode && d.content_mode !== 'default')
      .length,
)

function emojiImageByName(name?: string) {
  const trimmed = (name || '').trim()
  if (!trimmed) return ''
  return emojis.value.find((e) => e.name === trimmed)?.image_url || ''
}

function selectContentTarget(key: string) {
  activeContentKey.value = key
  mobileContentView.value = 'detail'
}

function goNextContentTarget() {
  const list = sortedSelectedItems.value
  if (!list.length) return
  const nextIdx = (activeContentIndex.value + 1) % list.length
  activeContentKey.value = list[nextIdx].item_key
}

function openContentEditor(initialKey = '') {
  if (!snapshot.value || !savedSelectedItems.value.length) return
  const drafts: Record<string, SnapshotTargetContentUpdateItem> = {}
  for (const item of savedSelectedItems.value) {
    drafts[item.item_key] = {
      item_key: item.item_key,
      content_mode: (item.content_mode || 'default') as TargetContentMode,
      message_text: item.message_text || '',
      message_time_format: (item.message_time_format || 'none') as 'none' | 'full' | 'compact',
      emoji_name: item.emoji_name || '',
    }
  }
  contentDrafts.value = drafts
  contentSearch.value = ''
  contentError.value = ''
  if (initialKey && drafts[initialKey]) {
    activeContentKey.value = initialKey
    mobileContentView.value = 'detail'
  } else {
    activeContentKey.value = sortedSelectedItems.value[0]?.item_key || ''
    mobileContentView.value = 'list'
  }
  contentEditorOpen.value = true
  scrollLock.lock()
  if (!emojis.value.length) void loadEmojis()
}

function closeContentEditor() {
  contentEditorOpen.value = false
  scrollLock.unlock()
}

function draftModeLabel(key: string) {
  const d = contentDrafts.value[key]
  if (!d || d.content_mode === 'default') return '跟随默认'
  if (d.content_mode === 'text') return '自定义文本'
  return d.emoji_name ? `[表情] ${d.emoji_name}` : '未选表情'
}

async function saveTargetContents() {
  if (props.admin) return
  const updates = Object.values(contentDrafts.value)
  for (const u of updates) {
    const label =
      savedSelectedItems.value.find((i) => i.item_key === u.item_key)?.display_name || '某个目标'
    if (u.content_mode === 'text' && !u.message_text.trim()) {
      activeContentKey.value = u.item_key
      mobileContentView.value = 'detail'
      contentError.value = `「${label}」的自定义文本不能为空`
      return
    }
    if (u.content_mode === 'emoji' && !u.emoji_name.trim()) {
      activeContentKey.value = u.item_key
      mobileContentView.value = 'detail'
      contentError.value = `请为「${label}」选择一个官方表情`
      return
    }
  }
  contentSaving.value = true
  contentError.value = ''
  try {
    const data = await snapshotApi.saveTargetContents(props.uid, updates)
    applySnapshot(data, false)
    closeContentEditor()
    ElMessage.success('目标单独内容已保存')
  } catch (e) {
    contentError.value = errorText(e)
  } finally {
    contentSaving.value = false
  }
}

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
  if (e.key === 'Escape') {
    if (contentEditorOpen.value) closeContentEditor()
    else if (pickerOpen.value) closePicker()
  }
}

watch(
  () => props.uid,
  () => {
    closeContentEditor()
    closePicker()
    previewExpanded.value = false
    void loadSnapshot(false)
  },
)

onMounted(() => {
  void loadSnapshot(false)
  void loadEmojis()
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
      <p v-if="unavailableEmojiTargetCount > 0" class="notice warning">
        有 {{ unavailableEmojiTargetCount }} 个已选目标设置了已停用或已下架的表情，发送时会被拦截，请点击下方修改。
      </p>

      <div v-if="sortedSelectedItems.length" class="selected-preview-wrap">
        <div v-if="previewExpanded && hasBothSelectedTypes" class="selected-groups expanded">
          <div class="selected-group">
            <span class="group-label">群聊 ({{ selectedGroups.length }})</span>
            <div class="selected-preview">
              <button
                v-for="item in selectedGroups"
                :key="item.item_key"
                type="button"
                class="preview-chip is-group"
                :class="{ 'has-warn': item.content_mode === 'emoji' && isEmojiUnavailable(item.emoji_name) }"
                :disabled="admin"
                @click="!admin && openContentEditor(item.item_key)"
              >
                <Users :size="12" class="chip-icon" />
                {{ item.display_name || '未命名群聊' }}
                <small v-if="targetContentBadge(item)" class="chip-mode">{{ targetContentBadge(item) }}</small>
              </button>
            </div>
          </div>
          <div class="selected-group">
            <span class="group-label">好友 ({{ selectedDirects.length }})</span>
            <div class="selected-preview">
              <button
                v-for="item in selectedDirects"
                :key="item.item_key"
                type="button"
                class="preview-chip"
                :class="{ 'has-warn': item.content_mode === 'emoji' && isEmojiUnavailable(item.emoji_name) }"
                :disabled="admin"
                @click="!admin && openContentEditor(item.item_key)"
              >
                {{ item.display_name || '未命名好友' }}
                <small v-if="targetContentBadge(item)" class="chip-mode">{{ targetContentBadge(item) }}</small>
              </button>
            </div>
          </div>
        </div>
        <div v-else class="selected-preview" :class="{ expanded: previewExpanded }">
          <button
            v-for="item in previewExpanded ? sortedSelectedItems : previewItems"
            :key="item.item_key"
            type="button"
            class="preview-chip"
            :class="{
              'is-group': item.conversation_type === 2,
              'has-warn': item.content_mode === 'emoji' && isEmojiUnavailable(item.emoji_name),
            }"
            :disabled="admin"
            @click="!admin && openContentEditor(item.item_key)"
          >
            <Users v-if="item.conversation_type === 2" :size="12" class="chip-icon" />
            {{ item.display_name || (item.conversation_type === 2 ? '未命名群聊' : '未命名好友') }}
            <small v-if="targetContentBadge(item)" class="chip-mode">{{ targetContentBadge(item) }}</small>
          </button>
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
          v-if="!admin && sortedSelectedItems.length"
          type="button"
          class="btn secondary"
          @click="openContentEditor()"
        >
          <SmilePlus :size="16" />
          单独设置消息/表情<template v-if="overrideCount > 0"> ({{ overrideCount }})</template>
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

    <Transition name="picker-fade">
      <div
        v-if="contentEditorOpen && snapshot"
        class="picker-backdrop"
        role="dialog"
        aria-modal="true"
        aria-label="单独设置发送内容"
        @click.self="closeContentEditor"
      >
        <div class="picker-sheet content-sheet" :class="'mobile-view-' + mobileContentView">
          <div class="picker-head content-desktop-head">
            <div>
              <h3>单独设置消息 / 官方表情</h3>
              <p class="small muted">未单独设置的目标将跟随下方默认发送内容，发送时间统一按任务时间执行。</p>
            </div>
            <button
              type="button"
              class="icon-btn picker-close"
              aria-label="关闭"
              @click="closeContentEditor"
            >
              <X :size="19" />
            </button>
          </div>

          <div class="content-mobile-detail-head">
            <button
              type="button"
              class="mobile-nav-btn"
              @click="mobileContentView = 'list'"
            >
              <ChevronLeft :size="16" /> 返回列表
            </button>
            <div class="mobile-detail-title">
              <strong>{{ activeContentItem?.display_name || '未命名目标' }}</strong>
              <small>
                {{ activeContentItem?.conversation_type === 2 ? '群聊' : '好友' }} ·
                {{ activeContentIndex + 1 }}/{{ sortedSelectedItems.length }}
              </small>
            </div>
            <button
              v-if="sortedSelectedItems.length > 1"
              type="button"
              class="mobile-nav-btn"
              @click="goNextContentTarget"
            >
              下一个
            </button>
            <span v-else class="mobile-nav-spacer" />
          </div>

          <p v-if="contentError" class="notice error content-error" role="alert">{{ contentError }}</p>

          <div class="content-layout">
            <div class="content-targets-col">
              <div v-if="sortedSelectedItems.length > 6" class="search-field">
                <Search :size="14" class="search-icon" />
                <input v-model="contentSearch" type="search" placeholder="筛选已选目标">
              </div>
              <div class="content-targets-list">
                <button
                  v-for="item in contentFilteredItems"
                  :key="item.item_key"
                  type="button"
                  class="content-target-row"
                  :class="{ active: activeContentKey === item.item_key }"
                  @click="selectContentTarget(item.item_key)"
                >
                  <span class="content-row-icon" aria-hidden="true">
                    <img
                      v-if="
                        contentDrafts[item.item_key]?.content_mode === 'emoji' &&
                        emojiImageByName(contentDrafts[item.item_key]?.emoji_name)
                      "
                      :src="emojiImageByName(contentDrafts[item.item_key]?.emoji_name)"
                      alt=""
                    >
                    <MessageSquareText
                      v-else-if="contentDrafts[item.item_key]?.content_mode === 'text'"
                      :size="15"
                    />
                    <Users v-else-if="item.conversation_type === 2" :size="15" />
                    <User v-else :size="15" />
                  </span>
                  <span class="content-row-body">
                    <span class="content-target-head">
                      <span class="content-target-name">
                        {{ item.display_name || (item.conversation_type === 2 ? '未命名群聊' : '未命名好友') }}
                      </span>
                      <span class="content-type-tag">
                        {{ item.conversation_type === 2 ? '群聊' : '好友' }}
                      </span>
                    </span>
                    <small
                      class="content-target-mode"
                      :class="{
                        customized:
                          contentDrafts[item.item_key]?.content_mode &&
                          contentDrafts[item.item_key]?.content_mode !== 'default',
                        warn:
                          contentDrafts[item.item_key]?.content_mode === 'emoji' &&
                          isEmojiUnavailable(contentDrafts[item.item_key]?.emoji_name),
                      }"
                    >
                      {{ draftModeLabel(item.item_key) }}
                    </small>
                  </span>
                  <ChevronRight :size="16" class="content-row-chevron" aria-hidden="true" />
                </button>
              </div>
            </div>

            <div v-if="activeContentItem && activeDraft" class="content-editor-col">
              <div class="editor-head">
                <strong>{{ activeContentItem.display_name || '未命名目标' }}</strong>
                <span class="small muted">
                  {{ activeContentItem.conversation_type === 2 ? '群聊' : '好友' }}
                </span>
              </div>

              <div class="mode-segments" role="radiogroup" aria-label="目标发送内容方式">
                <button
                  type="button"
                  :class="{ active: activeDraft.content_mode === 'default' }"
                  @click="activeDraft.content_mode = 'default'"
                >
                  跟随默认
                </button>
                <button
                  type="button"
                  :class="{ active: activeDraft.content_mode === 'text' }"
                  @click="activeDraft.content_mode = 'text'"
                >
                  <MessageSquareText :size="14" /> 自定义文本
                </button>
                <button
                  type="button"
                  :class="{ active: activeDraft.content_mode === 'emoji' }"
                  @click="activeDraft.content_mode = 'emoji'"
                >
                  <SmilePlus :size="14" /> 官方表情
                </button>
              </div>

              <p v-if="activeDraft.content_mode === 'default'" class="notice">
                该目标将使用账号的默认发送内容。
              </p>

              <template v-else-if="activeDraft.content_mode === 'text'">
                <label class="field">
                  <span>自定义消息</span>
                  <textarea
                    v-model="activeDraft.message_text"
                    rows="4"
                    placeholder="输入发给该好友/群聊的专属消息"
                  />
                </label>
                <div class="inline-tf">
                  <button
                    v-for="opt in [
                      { v: 'none', l: '不附带时间' },
                      { v: 'full', l: '完整时间' },
                      { v: 'compact', l: '简洁时间' },
                    ]"
                    :key="opt.v"
                    type="button"
                    class="tf-pill"
                    :class="{ active: activeDraft.message_time_format === opt.v }"
                    @click="activeDraft.message_time_format = opt.v as 'none' | 'full' | 'compact'"
                  >
                    {{ opt.l }}
                  </button>
                </div>
              </template>

              <template v-else>
                <OfficialEmojiPicker
                  v-model="activeDraft.emoji_name"
                  :emojis="emojis"
                  :loading="emojisLoading"
                  compact
                />
                <div
                  v-if="emojiImageByName(activeDraft.emoji_name)"
                  class="editor-emoji-preview"
                >
                  <span class="small muted">发送效果 · {{ activeDraft.emoji_name }}</span>
                  <img
                    :src="emojiImageByName(activeDraft.emoji_name)"
                    :alt="activeDraft.emoji_name"
                  >
                </div>
              </template>
            </div>
          </div>

          <div class="picker-foot content-foot-desktop">
            <span class="small muted">已改 <strong>{{ contentOverrideDraftCount }}</strong> / {{ sortedSelectedItems.length }}</span>
            <div class="picker-foot-actions">
              <button type="button" class="btn secondary" @click="closeContentEditor">取消</button>
              <button
                type="button"
                class="btn"
                :disabled="contentSaving"
                @click="saveTargetContents"
              >
                {{ contentSaving ? '保存中…' : '保存内容设置' }}
              </button>
            </div>
          </div>

          <div class="picker-foot content-foot-mobile-detail">
            <span class="small muted">修改已暂存</span>
            <button
              type="button"
              class="btn"
              @click="mobileContentView = 'list'"
            >
              完成并返回
            </button>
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
  gap: 5px;
  max-width: 100%;
  overflow-wrap: anywhere;
  padding: 4px 10px;
  border-radius: 8px;
  font-size: 12px;
  line-height: 1.4;
  color: var(--text);
  background: var(--surface-soft);
  border: 1px solid var(--line);
  cursor: pointer;
}

.preview-chip:disabled {
  cursor: default;
}

.preview-chip.has-warn {
  border-color: var(--warning-border);
  background: var(--warning-bg);
  color: var(--warning-text);
}

.chip-mode {
  padding: 1px 5px;
  border-radius: 5px;
  font-size: 10px;
  background: var(--surface);
  color: var(--muted);
  border: 1px solid var(--line-soft);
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
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
}

.card-actions .btn {
  flex: 1 1 150px;
  min-height: 44px;
  justify-content: center;
}

.content-sheet {
  width: min(780px, 100%);
  height: min(82vh, 680px);
}

.content-mobile-detail-head,
.content-foot-mobile-detail,
.content-row-chevron,
.content-type-tag {
  display: none;
}

.content-error {
  margin: 10px 18px 0;
}

.content-layout {
  flex: 1;
  min-height: 0;
  display: grid;
  grid-template-columns: 248px minmax(0, 1fr);
  overflow: hidden;
}

.content-targets-col {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 12px;
  border-right: 1px solid var(--line-soft);
  background: var(--surface-raised);
  min-height: 0;
}

.content-targets-list {
  flex: 1;
  overflow-y: auto;
  display: grid;
  align-content: start;
  gap: 6px;
}

.content-target-row {
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
  padding: 9px 10px;
  border-radius: 10px;
  border: 1px solid transparent;
  background: transparent;
  color: var(--text);
  text-align: left;
  cursor: pointer;
}

.content-target-row.active {
  border-color: var(--primary-border);
  background: var(--primary-soft);
}

.content-row-icon {
  width: 30px;
  height: 30px;
  flex: 0 0 auto;
  border-radius: 8px;
  border: 1px solid var(--line-soft);
  background: var(--surface-soft);
  color: var(--muted);
  display: inline-flex;
  align-items: center;
  justify-content: center;
}

.content-row-icon img {
  width: 24px;
  height: 24px;
  object-fit: contain;
}

.content-row-body {
  display: grid;
  gap: 2px;
  min-width: 0;
  flex: 1;
}

.content-target-head {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}

.content-target-name {
  font-size: 13px;
  font-weight: 500;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.content-target-mode {
  font-size: 11px;
  color: var(--muted);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.content-target-mode.customized {
  color: var(--primary);
}

.content-target-mode.warn {
  color: var(--warning-text);
}

.content-editor-col {
  padding: 16px;
  overflow-y: auto;
  display: grid;
  align-content: start;
  gap: 12px;
  min-height: 0;
}

.editor-head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 8px;
}

.mode-segments {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 6px;
  padding: 4px;
  border-radius: 12px;
  border: 1px solid var(--line);
  background: var(--surface-soft);
}

.mode-segments button {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 4px;
  min-height: 38px;
  padding: 4px 8px;
  border: 0;
  border-radius: 8px;
  background: transparent;
  color: var(--text-secondary);
  font-size: 12px;
  font-weight: 500;
  white-space: nowrap;
  cursor: pointer;
}

.mode-segments button svg {
  flex: 0 0 auto;
}

.mode-segments button.active {
  background: var(--surface);
  color: var(--primary);
  box-shadow: var(--shadow-soft);
  font-weight: 600;
}

.editor-emoji-preview {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 8px 12px 4px;
  border-top: 1px dashed var(--line);
}

.editor-emoji-preview img {
  width: 52px;
  height: 52px;
  object-fit: contain;
  filter: drop-shadow(0 2px 5px rgba(0, 0, 0, 0.16));
}

.inline-tf {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.tf-pill {
  padding: 6px 11px;
  border-radius: 8px;
  border: 1px solid var(--line);
  background: var(--surface-soft);
  color: var(--text-secondary);
  font-size: 12px;
  cursor: pointer;
}

.tf-pill.active {
  border-color: var(--primary);
  background: var(--primary-soft);
  color: var(--primary);
  font-weight: 600;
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
    display: grid;
    grid-template-columns: 1fr;
  }

  .content-layout {
    display: flex;
    flex-direction: column;
  }

  .content-targets-col {
    flex: 1;
    border-right: 0;
    background: var(--surface);
    padding: 12px 14px;
  }

  .content-targets-list {
    display: grid;
    gap: 8px;
    overflow-y: auto;
    overflow-x: hidden;
  }

  .content-target-row {
    width: 100%;
    padding: 11px 12px;
    border-radius: 12px;
    border: 1px solid var(--line);
    background: var(--surface-raised);
  }

  .content-target-row.active {
    border-color: var(--line);
    background: var(--surface-raised);
  }

  .content-type-tag {
    display: inline-flex;
    flex: 0 0 auto;
    padding: 1px 6px;
    border-radius: 5px;
    font-size: 11px;
    color: var(--muted);
    background: var(--surface-soft);
    border: 1px solid var(--line-soft);
  }

  .content-row-chevron {
    display: inline-flex;
    flex: 0 0 auto;
    color: var(--muted);
  }

  .content-editor-col {
    flex: 1;
    padding: 14px;
  }

  .content-sheet.mobile-view-list .content-editor-col,
  .content-sheet.mobile-view-list .content-mobile-detail-head,
  .content-sheet.mobile-view-list .content-foot-mobile-detail {
    display: none;
  }

  .content-sheet.mobile-view-detail .content-targets-col,
  .content-sheet.mobile-view-detail .content-desktop-head,
  .content-sheet.mobile-view-detail .content-foot-desktop,
  .content-sheet.mobile-view-detail .editor-head {
    display: none;
  }

  .content-sheet.mobile-view-detail .content-mobile-detail-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    padding: 12px 14px;
    border-bottom: 1px solid var(--line-soft);
  }

  .mobile-nav-btn {
    display: inline-flex;
    align-items: center;
    gap: 2px;
    flex: 0 0 auto;
    padding: 6px 10px;
    border-radius: 9px;
    border: 1px solid var(--line);
    background: var(--surface-soft);
    color: var(--text);
    font-size: 12px;
    font-weight: 500;
    cursor: pointer;
  }

  .mobile-nav-spacer {
    width: 56px;
    flex: 0 0 auto;
  }

  .mobile-detail-title {
    display: grid;
    text-align: center;
    min-width: 0;
    flex: 1;
  }

  .mobile-detail-title strong {
    font-size: 14px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .mobile-detail-title small {
    font-size: 11px;
    color: var(--muted);
  }

  .content-sheet.mobile-view-detail .content-foot-mobile-detail {
    display: flex;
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
