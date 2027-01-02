<script setup lang="ts">
import { ref } from 'vue'
import type { Target } from '../domain/types'
import { dateTime, duration } from '@/shared/lib/format'
import StatusBadge from '@/shared/components/StatusBadge.vue'
import ErrorEvidence from '@/shared/components/ErrorEvidence.vue'
defineProps<{ targets: Target[] }>()
const viewing = ref('')
const imageFailed = ref(false)
function openScreenshot(url: string) {
  viewing.value = url
  imageFailed.value = false
}
</script>
<template>
  <div class="target-list">
    <article
      v-for="(target, index) in targets"
      :key="target.snapshot_index ?? index"
      class="target-card"
    >
      <div class="row between">
        <h3 class="grow break">{{ target.display_name || '名称未获取' }}</h3>
        <StatusBadge :status="target.status" />
      </div>
      <div class="meta">
        <span>{{ target.conversation_type === 2 ? '群聊' : '私聊' }}</span
        ><span>{{
          target.locate_method === 'direct_open'
            ? '直开切换'
            : target.locate_method === 'scroll_click_fallback'
              ? '滚动兜底'
              : target.locate_method === 'precise_fallback'
                ? '精确兜底'
                : target.locate_method === 'fast_scan'
                  ? '快速扫描'
                  : '尚未定位'
        }}</span
        ><span>定位 {{ target.locate_attempts }} 次</span
        ><span>耗时 {{ duration(target.timing.total_elapsed_ms) }}</span>
        <span v-if="target.content_kind === 'emoji' && target.content_summary" class="content-tag">
          表情：{{ target.content_summary }}
        </span>
      </div>
      <p v-if="target.sent_at" class="small muted" style="margin-top: 8px">
        实际发送：{{ dateTime(target.sent_at) }}
      </p>
      <p v-else-if="target.failed_at" class="small muted" style="margin-top: 8px">
        结束时间：{{ dateTime(target.failed_at) }}
      </p>
      <div v-if="target.screenshot_url" style="margin-top: 6px">
        <button class="text-button" @click="openScreenshot(target.screenshot_url)">
          查看发送截图 ↗
        </button>
      </div>
      <ErrorEvidence :errors="target.errors" />
    </article>
  </div>
  <el-dialog
    :model-value="!!viewing"
    title="发送后聊天页截图"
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
      alt="消息发送后的聊天页画面"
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
