<script setup lang="ts">
import { ref } from 'vue'
import type { components } from '@/shared/api/schema'
defineProps<{ errors?: components['schemas']['ErrorRecord'][] }>()
const viewing = ref(''),
  imageFailed = ref(false)
function openScreenshot(url: string) {
  viewing.value = url
  imageFailed.value = false
}
</script>
<template>
  <div v-for="(error, index) in errors" :key="index" class="error-evidence">
    <p>{{ error.message }}</p>
    <button
      v-if="error.screenshot_url"
      class="text-button"
      @click="openScreenshot(error.screenshot_url)"
    >
      查看错误截图 ↗
    </button>
    <span v-else class="muted small">此错误没有可用截图</span>
  </div>
  <el-dialog
    :model-value="!!viewing"
    title="错误现场截图"
    class="screenshot-dialog"
    fullscreen
    destroy-on-close
    @close="viewing = ''"
  >
    <p class="muted">可使用浏览器双指缩放查看细节。截图保存30天。</p>
    <p v-if="imageFailed" role="alert">截图已过期或暂时无法加载。</p>
    <img
      v-else-if="viewing"
      class="evidence-image"
      :src="viewing"
      alt="错误发生时的浏览器画面"
      @error="imageFailed = true"
    >
    <a
      v-if="viewing && !imageFailed"
      class="btn secondary"
      :href="viewing"
      target="_blank"
      rel="noopener"
      >打开原图</a
    >
  </el-dialog>
</template>
