<script setup lang="ts">
import { nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { ChevronDown, Copy, ExternalLink, ZoomIn } from 'lucide-vue-next'
import { ElMessage } from 'element-plus'
import { copyText } from '@/shared/lib/clipboard'
import { supportApi, contactImage, type SupportContact } from '../adapters/api'
import { useSupportUpdates } from '../application/updates'

const open = defineModel<boolean>({ default: false })
const contacts = ref<SupportContact[]>([])
const active = ref<number | null>(null)
const enlarged = ref<SupportContact | null>(null)
const loading = ref(false)
const contentRoot = ref<HTMLElement | null>(null)
const updates = useSupportUpdates()
let generation = 0
let loadController: AbortController | undefined
async function displayedImagesLoaded(signal: AbortSignal) {
  const images = Array.from(contentRoot.value?.querySelectorAll('img') ?? [])
  return (await Promise.all(images.map(image => new Promise<boolean>(resolve => {
    if (signal.aborted) { resolve(false); return }
    if (image.complete) { resolve(image.naturalWidth > 0); return }
    const finish = (loaded: boolean) => { image.removeEventListener('load', onLoad); image.removeEventListener('error', onError); signal.removeEventListener('abort', onError); resolve(loaded) }
    const onLoad = () => finish(true), onError = () => finish(false)
    image.addEventListener('load', onLoad, { once: true }); image.addEventListener('error', onError, { once: true })
    signal.addEventListener('abort', onError, { once: true })
  })))).every(Boolean)
}
const imageSource = (item: SupportContact) => item.has_image ? contactImage(item) : ''
async function load() {
  const request = ++generation, owner = updates.ownerKey()
  loadController?.abort()
  const controller = new AbortController()
  loadController = controller
  loading.value = true
  try {
    const result = await supportApi.contacts()
    if (request !== generation || !open.value || owner !== updates.ownerKey()) return
    contacts.value = result.contacts
    active.value = result.contacts.find(item => (item.content_revision ?? 0) > result.seen_revision)?.id ?? null
    loading.value = false
    await nextTick()
    if (!await displayedImagesLoaded(controller.signal)) return
    if (open.value && request === generation && Number.isSafeInteger(result.revision)) {
      try { await updates.markRead(result.revision, owner) } catch { /* Keep the indicator until read acknowledgement succeeds. */ }
    }
  } catch { if (request === generation && open.value) ElMessage.error('暂时无法读取联系方式') }
  finally { if (request === generation) loading.value = false }
}
async function copy(value: string, label: string) { if (await copyText(value)) ElMessage.success(`${label}已复制`); else ElMessage.error('自动复制失败，请长按内容复制') }
watch(open, value => { if (value) void load(); if (!value) { generation++; loadController?.abort(); active.value = null; enlarged.value = null } })
onBeforeUnmount(() => { generation++; loadController?.abort() })
</script>

<template>
  <el-dialog v-model="open" class="support-contacts-dialog" :title="enlarged ? enlarged.title + '图片' : '官方联系方式'" width="min(520px, calc(100vw - 24px))" :fullscreen="!!enlarged" append-to-body destroy-on-close>
    <div v-if="enlarged" class="contact-image-viewer">
      <img :src="imageSource(enlarged)" :alt="enlarged.title + '图片原图'">
      <div class="row"><button class="btn secondary" @click="enlarged=null">返回联系方式</button><a class="btn secondary" :href="imageSource(enlarged)" target="_blank" rel="noopener"><ExternalLink :size="17" />打开原图</a></div>
      <p class="small muted">长按图片可以保存，再使用对应应用识别。</p>
    </div>
    <p v-else-if="loading" class="muted">正在读取联系方式…</p>
    <div v-else ref="contentRoot" class="contact-list">
      <p v-if="!contacts.length" class="muted">暂时没有公开联系方式。</p>
      <article v-for="item in contacts" :key="item.id" class="contact-card" :class="{ active: active===item.id }">
        <button class="contact-trigger" :aria-expanded="active===item.id" @click="active=active===item.id?null:item.id"><span><strong>{{ item.title }}</strong><small>{{ item.summary }}</small></span><ChevronDown :size="19" /></button>
        <div v-if="active===item.id" class="contact-detail">
          <p v-if="item.description" class="contact-description">{{ item.description }}</p>
          <button v-if="imageSource(item)" class="contact-image" @click="enlarged=item"><img :src="imageSource(item)" :alt="item.title + '图片'"><span><ZoomIn :size="16" />点击放大</span></button>
          <div v-for="field in item.fields" :key="field.id || field.label" class="contact-field"><span>{{ field.label }}</span><strong>{{ field.value }}</strong><button class="text-button" @click="copy(field.value,field.label)"><Copy :size="15" />{{ field.button_label || '复制' }}</button></div>
        </div>
      </article>
    </div>
  </el-dialog>
</template>

<style>
.contact-list{display:grid;gap:10px}.contact-card{overflow:hidden;border:1px solid var(--line);border-radius:14px;background:var(--surface-soft)}.contact-trigger{width:100%;min-height:68px;padding:14px 16px;display:flex;align-items:center;justify-content:space-between;gap:14px;border:0;color:var(--text);background:transparent;text-align:left}.contact-trigger>span{display:grid;gap:4px}.contact-trigger small{color:var(--muted)}.contact-trigger svg{transition:transform 180ms}.contact-card.active .contact-trigger{color:var(--primary);background:var(--primary-soft)}.contact-card.active .contact-trigger svg{transform:rotate(180deg)}.contact-detail{display:grid;gap:14px;padding:16px;border-top:1px solid var(--line)}.contact-description{white-space:pre-wrap;line-height:1.7}.contact-image{position:relative;width:min(360px,100%);max-height:420px;justify-self:center;padding:6px;overflow:hidden;border:1px solid var(--line);border-radius:14px;background:#111}.contact-image img{display:block;width:100%;max-height:408px;object-fit:contain}.contact-image span{position:absolute;right:12px;bottom:12px;display:flex;gap:5px;padding:6px 9px;border-radius:999px;color:#fff;background:#0a0d14d9}.contact-field{display:grid;grid-template-columns:minmax(0,1fr) auto;gap:4px 12px;padding:12px;border:1px solid var(--line);border-radius:10px}.contact-field>span{grid-column:1;color:var(--muted);font-size:12px}.contact-field>strong{min-width:0;overflow-wrap:anywhere;user-select:all}.contact-field>button{grid-row:1/3;grid-column:2;display:flex;align-items:center;gap:5px}.contact-image-viewer{min-height:calc(100dvh - 110px);display:flex;flex-direction:column;align-items:center;justify-content:center;gap:16px}.contact-image-viewer>img{display:block;max-width:min(760px,100%);max-height:calc(100dvh - 220px);object-fit:contain;border-radius:14px}.contact-image-viewer .row{flex-wrap:wrap;justify-content:center}@media(max-width:767px){.support-contacts-dialog{margin-top:max(12px,env(safe-area-inset-top))!important}.support-contacts-dialog .el-dialog__body{padding:8px 14px 20px}}
</style>
