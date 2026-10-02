<script setup lang="ts">
import { ref, watch } from 'vue'
import { ArrowLeft, Copy, ExternalLink, MessageCircle, ZoomIn } from 'lucide-vue-next'
import { ElMessage } from 'element-plus'
import { copyText } from '@/shared/lib/clipboard'
const groupQr = import.meta.env.VITE_SUPPORT_GROUP_QR_URL || ''

const open = defineModel<boolean>({ default: false })
const groupNumber = import.meta.env.VITE_SUPPORT_GROUP_NUMBER || ''
const copied = ref(false)
const enlarged = ref(false)

async function copyGroupNumber() {
  copied.value = await copyText(groupNumber)
  if (copied.value) ElMessage.success('QQ群号已复制')
  else ElMessage.error('自动复制失败，请长按群号复制')
}

watch(open, (value) => {
  if (!value) {
    enlarged.value = false
    copied.value = false
  }
})
</script>

<template>
  <el-dialog
    v-model="open"
    class="support-group-dialog"
    :class="{ 'support-group-dialog--image': enlarged }"
    :title="enlarged ? '官方QQ群二维码' : 'Sparkpilot 官方交流群'"
    width="min(460px, calc(100vw - 24px))"
    :fullscreen="enlarged"
    append-to-body
    destroy-on-close
  >
    <div v-if="enlarged" class="support-group-image-viewer">
      <div class="support-group-image-frame">
        <img :src="groupQr" alt="Sparkpilot 官方QQ群二维码原图">
      </div>
      <div class="support-group-image-actions">
        <button type="button" class="btn secondary" @click="enlarged = false">
          <ArrowLeft :size="18" />返回联系方式
        </button>
        <a class="btn secondary" :href="groupQr" target="_blank" rel="noopener">
          <ExternalLink :size="18" />打开原图
        </a>
      </div>
      <p class="small muted">长按图片可以保存，再使用QQ识别二维码。</p>
    </div>

    <div v-else class="support-group-content">
      <div class="support-group-heading">
        <span class="support-group-icon"><MessageCircle :size="22" /></span>
        <div>
          <strong>使用帮助与问题反馈</strong>
          <p>遇到登录、抖音号、发送任务或套餐问题，可以加入QQ群沟通。</p>
        </div>
      </div>

      <button
        type="button"
        class="support-group-qr-preview"
        aria-label="放大查看官方QQ群二维码"
        @click="enlarged = true"
      >
        <img :src="groupQr" alt="Sparkpilot 官方QQ群二维码，群号123456789">
        <span><ZoomIn :size="17" />点击放大二维码</span>
      </button>

      <div class="support-group-number">
        <span>QQ群号</span>
        <strong>123456789</strong>
      </div>
      <button
        type="button"
        class="btn secondary full"
        :class="{ 'copy-success': copied }"
        @click="copyGroupNumber"
      >
        <Copy :size="18" />{{ copied ? '群号已复制' : '复制QQ群号' }}
      </button>
      <p class="small muted support-group-help">
        可以在QQ中搜索群号加入；手机也可以点击放大二维码，长按保存后使用QQ识别。
      </p>
    </div>
  </el-dialog>
</template>

<style>
.support-group-dialog .el-dialog__body {
  padding-top: 8px;
}
.support-group-content {
  display: grid;
  gap: 16px;
}
.support-group-heading {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr);
  align-items: center;
  gap: 12px;
}
.support-group-heading strong {
  display: block;
  margin-bottom: 4px;
  color: var(--text);
}
.support-group-heading p,
.support-group-help {
  color: var(--muted);
  font-size: 12px;
  line-height: 1.7;
}
.support-group-icon {
  width: 44px;
  height: 44px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border-radius: 12px;
  color: var(--primary);
  background: var(--primary-soft);
}
.support-group-qr-preview {
  position: relative;
  width: min(340px, 88vw);
  aspect-ratio: 0.8;
  justify-self: center;
  padding: 8px;
  overflow: hidden;
  border: 2px solid var(--primary-border);
  border-radius: 18px;
  background: #0d0d0f;
  box-shadow: var(--shadow-soft);
}
.support-group-qr-preview img {
  display: block;
  width: 100%;
  height: 100%;
  border-radius: 10px;
  object-fit: cover;
  object-position: center 46%;
  background: #0d0d0f;
  color-scheme: only light;
}
.support-group-qr-preview span {
  position: absolute;
  right: 16px;
  bottom: 16px;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 7px 10px;
  border-radius: 999px;
  color: #fff;
  background: rgb(10 13 20 / 82%);
  font-size: 12px;
  font-weight: 600;
  backdrop-filter: blur(8px);
}
.support-group-number {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 13px 15px;
  border: 1px solid var(--line);
  border-radius: 11px;
  background: var(--surface-soft);
}
.support-group-number span {
  color: var(--muted);
  font-size: 13px;
}
.support-group-number strong {
  color: var(--text);
  font-size: 20px;
  letter-spacing: 1px;
  font-variant-numeric: tabular-nums;
  user-select: all;
}
.support-group-dialog--image .el-dialog__body {
  min-height: calc(100dvh - 60px);
  padding: 18px;
  background: var(--page-bg);
}
.support-group-image-viewer {
  min-height: calc(100dvh - 104px);
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 16px;
}
.support-group-image-frame {
  width: min(620px, calc((100dvh - 210px) * 0.8), 100%);
  aspect-ratio: 0.8;
  overflow: hidden;
  border: 2px solid var(--primary-border);
  border-radius: 16px;
  background: #0d0d0f;
  box-shadow: var(--shadow-medium);
}
.support-group-image-frame img {
  display: block;
  width: 100%;
  height: 100%;
  object-fit: cover;
  object-position: center 46%;
  background: #0d0d0f;
  color-scheme: only light;
}
.support-group-image-actions {
  display: flex;
  justify-content: center;
  flex-wrap: wrap;
  gap: 10px;
}
@media (max-width: 767px) {
  .support-group-dialog {
    margin-top: max(12px, env(safe-area-inset-top)) !important;
  }
  .support-group-dialog .el-dialog__body {
    padding: 8px 16px 20px;
  }
  .support-group-qr-preview {
    width: min(330px, calc(100vw - 64px));
  }
  .support-group-dialog--image .el-dialog__body {
    padding: 12px 12px calc(18px + env(safe-area-inset-bottom));
  }
  .support-group-image-frame {
    width: min(calc((100dvh - 220px) * 0.8), calc(100vw - 24px));
  }
}
</style>
