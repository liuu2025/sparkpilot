<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue'
import { RotateCw, Undo2 } from 'lucide-vue-next'
import {
  buildMessagePreview,
  sparkMessageTemplates,
  type MessageTimeFormat,
} from '../domain/settings'

const message = defineModel<string>('message', { required: true })
const timeFormat = defineModel<MessageTimeFormat>('timeFormat', { required: true })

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
        <h2>发送内容</h2>
        <p class="small muted">为这个抖音号单独设置消息</p>
      </div>
    </div>

    <div class="template-actions">
      <button type="button" class="btn secondary" @click="useNextTemplate">
        <RotateCw :size="17" />
        {{ templateIndex < 0 ? '使用续火花模板' : `换一个模板 · ${templateIndex + 1}/9` }}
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
        placeholder="写下你想发送给置顶会话的内容"
      />
    </label>

    <fieldset class="time-format-field">
      <legend>消息末尾时间</legend>
      <div class="time-format-options">
        <label :class="{ active: timeFormat === 'none' }">
          <input v-model="timeFormat" type="radio" value="none">
          <strong>不附带时间</strong>
          <span>只发送消息正文</span>
        </label>
        <label :class="{ active: timeFormat === 'full' }">
          <input v-model="timeFormat" type="radio" value="full">
          <strong>完整时间</strong>
          <span>2026-10-02 18:30</span>
        </label>
        <label :class="{ active: timeFormat === 'compact' }">
          <input v-model="timeFormat" type="radio" value="compact">
          <strong>简洁时间</strong>
          <span>10月2日 18:30</span>
        </label>
      </div>
    </fieldset>

    <div class="message-preview" aria-live="polite">
      <div class="message-preview-head">
        <strong>发送消息预览</strong>
        <span>以当前北京时间为例</span>
      </div>
      <div class="message-bubble" :class="{ empty: !preview.trim() }">
        {{ preview.trim() ? preview : '请先填写自定义消息，时间不能单独发送' }}
      </div>
      <p class="small muted">真正发送时，会在每个对象发送前生成当时的真实时间。</p>
    </div>
  </div>
</template>

<style scoped>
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
  margin-bottom: 10px;
  color: var(--text);
  font-weight: 600;
}

.time-format-options {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 10px;
}

.time-format-options label {
  position: relative;
  display: grid;
  gap: 4px;
  min-width: 0;
  padding: 14px;
  border: 1px solid var(--border);
  border-radius: 14px;
  background: var(--surface-soft);
  cursor: pointer;
  transition: border-color 160ms ease, background 160ms ease, box-shadow 160ms ease;
}

.time-format-options label.active {
  border-color: var(--primary);
  background: var(--primary-soft);
  box-shadow: 0 0 0 2px color-mix(in srgb, var(--primary) 12%, transparent);
}

.time-format-options input {
  position: absolute;
  width: 1px;
  height: 1px;
  opacity: 0;
}

.time-format-options strong {
  color: var(--text);
  font-size: 14px;
}

.time-format-options span {
  overflow-wrap: anywhere;
  color: var(--muted);
  font-size: 12px;
}

.message-preview {
  display: grid;
  gap: 12px;
  padding: 16px;
  border: 1px solid var(--border);
  border-radius: 16px;
  background: var(--surface-soft);
}

.message-preview-head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 12px;
}

.message-preview-head span {
  color: var(--muted);
  font-size: 12px;
}

.message-bubble {
  width: fit-content;
  max-width: min(86%, 520px);
  margin-left: auto;
  padding: 12px 15px;
  border-radius: 16px 16px 4px 16px;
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
    min-height: 64px;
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
