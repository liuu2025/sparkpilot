<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { RotateCw, Undo2 } from 'lucide-vue-next'
import {
  buildMessagePreview,
  sparkMessageTemplates,
  type MessageTimeFormat,
} from '../domain/settings'
import { officialEmojiApi, type OfficialEmoji } from '@/modules/emoji/adapters/api'
import OfficialEmojiPicker from '@/modules/emoji/components/OfficialEmojiPicker.vue'

const message = defineModel<string>('message', { required: true })
const timeFormat = defineModel<MessageTimeFormat>('timeFormat', { required: true })
const contentType = defineModel<'text' | 'emoji'>('contentType', { default: 'text' })
const emojiName = defineModel<string>('emojiName', { default: '' })

const emojis = ref<OfficialEmoji[]>([])
const emojisLoading = ref(false)
const selectedEmoji = computed(
  () => emojis.value.find((item) => item.name === emojiName.value) || null,
)

onMounted(async () => {
  emojisLoading.value = true
  try {
    const res = await officialEmojiApi.listPublic()
    emojis.value = res.emojis
  } catch {
    emojis.value = []
  } finally {
    emojisLoading.value = false
  }
})

const templateIndex = ref(-1)
const originalMessage = ref<string | null>(null)
const previewAt = ref(new Date())
const preview = computed(() => buildMessagePreview(message.value, timeFormat.value, previewAt.value))
const timer = window.setInterval(() => {
  previewAt.value = new Date()
}, 30_000)

function useNextTemplate() {
  if (originalMessage.value === null) originalMessage.value = message.value
  templateIndex.value = (templateIndex.value + 1) % sparkMessageTemplates.length
  message.value = sparkMessageTemplates[templateIndex.value]
}

function restoreMessage() {
  if (originalMessage.value === null) return
  message.value = originalMessage.value
  originalMessage.value = null
  templateIndex.value = -1
}

onBeforeUnmount(() => window.clearInterval(timer))
</script>

<template>
  <div class="message-composer stack">
    <div class="section-head">
      <div>
        <h2>默认发送内容</h2>
        <p class="small muted">未单独设置的好友/群聊将使用此默认内容（文本与官方表情二选一）</p>
      </div>
    </div>

    <div class="content-type-switch" role="tablist" aria-label="默认发送内容类型">
      <button
        type="button"
        role="tab"
        :aria-selected="contentType === 'text'"
        :class="{ active: contentType === 'text' }"
        @click="contentType = 'text'"
      >
        文本消息
      </button>
      <button
        type="button"
        role="tab"
        :aria-selected="contentType === 'emoji'"
        :class="{ active: contentType === 'emoji' }"
        @click="contentType = 'emoji'"
      >
        官方表情
      </button>
    </div>

    <template v-if="contentType === 'emoji'">
      <OfficialEmojiPicker
        v-model="emojiName"
        :emojis="emojis"
        :loading="emojisLoading"
      />
      <div class="message-preview" aria-live="polite">
        <div class="message-preview-head">
          <strong>效果预览</strong>
          <span v-if="selectedEmoji">官方表情 · {{ selectedEmoji.name }} · 不附带时间</span>
          <span v-else>官方表情不附带时间</span>
        </div>
        <div v-if="selectedEmoji && selectedEmoji.image_url" class="emoji-sticker-preview">
          <img :src="selectedEmoji.image_url" :alt="selectedEmoji.name">
        </div>
        <div v-else class="message-bubble empty">
          <span v-if="selectedEmoji">{{ selectedEmoji.name }}</span>
          <span v-else-if="emojiName">{{ emojiName }}（不可用，请重选）</span>
          <span v-else>请在上方选择一个官方表情</span>
        </div>
      </div>
    </template>

    <template v-else>
    <div class="template-actions">
      <button type="button" class="btn secondary" @click="useNextTemplate">
        <RotateCw :size="17" />
        {{
          templateIndex < 0
            ? '使用续火花模板'
            : `换一个模板 · ${templateIndex + 1}/${sparkMessageTemplates.length}`
        }}
      </button>
      <button
        v-if="originalMessage !== null"
        type="button"
        class="btn secondary"
        @click="restoreMessage"
      >
        <Undo2 :size="17" />恢复原内容
      </button>
    </div>

    <label class="field">
      <span>自定义消息</span>
      <textarea
        v-model="message"
        rows="5"
        placeholder="写下你想发送给好友或群聊的内容"
      />
    </label>

    <fieldset class="time-format-field">
      <legend>
        消息末尾时间
        <small>三选一</small>
      </legend>
      <div class="time-format-options" role="radiogroup" aria-label="消息末尾时间格式">
        <label :class="{ active: timeFormat === 'none' }">
          <input v-model="timeFormat" type="radio" value="none">
          <span class="radio-dot" aria-hidden="true" />
          <span class="option-copy">
            <strong>不附带时间</strong>
            <small>只发送消息正文</small>
          </span>
        </label>
        <label :class="{ active: timeFormat === 'full' }">
          <input v-model="timeFormat" type="radio" value="full">
          <span class="radio-dot" aria-hidden="true" />
          <span class="option-copy">
            <strong>完整时间</strong>
            <small>2026-10-02 18:30</small>
          </span>
        </label>
        <label :class="{ active: timeFormat === 'compact' }">
          <input v-model="timeFormat" type="radio" value="compact">
          <span class="radio-dot" aria-hidden="true" />
          <span class="option-copy">
            <strong>简洁时间</strong>
            <small>10月2日 18:30</small>
          </span>
        </label>
      </div>
    </fieldset>

    <div class="message-preview" aria-live="polite">
      <div class="message-preview-head">
        <strong>效果预览</strong>
        <span>以当前北京时间为例</span>
      </div>
      <div class="message-bubble" :class="{ empty: !preview.trim() }">
        {{ preview.trim() ? preview : '请先填写自定义消息，时间不能单独发送' }}
      </div>
      <p class="small muted">真正发送时，会在每个对象发送前生成当时的真实时间。</p>
    </div>
    </template>
  </div>
</template>

<style scoped>
.content-type-switch {
  display: inline-grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 4px;
  padding: 4px;
  width: min(260px, 100%);
  border-radius: 12px;
  border: 1px solid var(--line);
  background: var(--surface-soft);
}

.content-type-switch button {
  min-height: 36px;
  padding: 6px 12px;
  border: 0;
  border-radius: 8px;
  background: transparent;
  color: var(--text-secondary);
  font-size: 13px;
  font-weight: 500;
  cursor: pointer;
}

.content-type-switch button.active {
  background: var(--surface);
  color: var(--primary);
  box-shadow: var(--shadow-soft);
  font-weight: 600;
}

.emoji-sticker-preview {
  display: flex;
  justify-content: flex-end;
  padding: 6px 6px 2px;
}

.emoji-sticker-preview img {
  width: 72px;
  height: 72px;
  object-fit: contain;
  filter: drop-shadow(0 2px 6px rgba(0, 0, 0, 0.16));
}

.template-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
}

.template-actions .btn {
  min-height: 42px;
}

.time-format-field {
  min-width: 0;
  margin: 0;
  padding: 0;
  border: 0;
}

.time-format-field legend {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 10px;
  color: var(--text);
  font-weight: 600;
}

.time-format-field legend small {
  padding: 2px 7px;
  border-radius: 6px;
  font-size: 11px;
  font-weight: 500;
  color: var(--primary);
  background: var(--primary-soft);
}

.time-format-options {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 6px;
  padding: 6px;
  border: 1px solid var(--line);
  border-radius: 14px;
  background: var(--surface-soft);
}

.time-format-options label {
  position: relative;
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
  padding: 12px 13px;
  border: 1px solid transparent;
  border-radius: 10px;
  background: transparent;
  cursor: pointer;
  transition:
    border-color 140ms ease,
    background-color 140ms ease;
}

.time-format-options label.active {
  border-color: var(--primary-border);
  background: var(--surface);
  box-shadow: var(--shadow-soft);
}

.time-format-options input {
  position: absolute;
  width: 1px;
  height: 1px;
  opacity: 0;
}

.radio-dot {
  position: relative;
  width: 18px;
  height: 18px;
  flex: 0 0 auto;
  border-radius: 50%;
  border: 2px solid var(--line-strong);
  background: var(--input-bg);
  transition:
    border-color 140ms ease,
    background-color 140ms ease;
}

.time-format-options label.active .radio-dot {
  border-color: var(--primary);
  background: var(--primary);
}

.time-format-options label.active .radio-dot::after {
  content: '';
  position: absolute;
  inset: 4px;
  border-radius: 50%;
  background: var(--on-primary);
}

.option-copy {
  display: grid;
  gap: 2px;
  min-width: 0;
}

.option-copy strong {
  color: var(--text);
  font-size: 14px;
  line-height: 1.3;
}

.time-format-options label.active .option-copy strong {
  color: var(--primary);
}

.option-copy small {
  overflow-wrap: anywhere;
  color: var(--muted);
  font-size: 12px;
  line-height: 1.35;
}

.message-preview {
  display: grid;
  gap: 12px;
  padding: 14px 16px;
  border: 1px dashed var(--line-strong);
  border-radius: 14px;
  background: var(--surface-raised);
}

.message-preview-head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 12px;
}

.message-preview-head strong {
  font-size: 13px;
  color: var(--text-secondary);
}

.message-preview-head span {
  color: var(--muted);
  font-size: 12px;
}

.message-bubble {
  width: fit-content;
  max-width: min(86%, 520px);
  margin-left: auto;
  padding: 11px 14px;
  border-radius: 14px 14px 4px 14px;
  color: var(--text);
  background: var(--primary-soft-strong);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  line-height: 1.65;
}

.message-bubble.empty {
  color: var(--muted);
  background: var(--surface-muted);
}

.message-preview p {
  margin: 0;
}

@media (max-width: 640px) {
  .template-actions {
    display: grid;
    grid-template-columns: 1fr;
  }

  .template-actions .btn {
    width: 100%;
  }

  .time-format-options {
    grid-template-columns: 1fr;
  }

  .time-format-options label {
    min-height: 54px;
  }

  .message-preview-head {
    align-items: flex-start;
    flex-direction: column;
    gap: 3px;
  }

  .message-bubble {
    max-width: 94%;
  }
}
</style>
