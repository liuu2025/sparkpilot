<script setup lang="ts">
import { ref } from 'vue'
import {
  FolderCog,
  Activity,
  FileCheck,
  WalletCards,
  ContactRound,
  SmilePlus,
} from 'lucide-vue-next'
import { ElMessage, ElMessageBox } from 'element-plus'
import PageHeader from '@/shared/components/PageHeader.vue'
import { useResource } from '@/shared/composables/useResource'
import { adminApi } from '../adapters/api'
import { errorText } from '@/shared/lib/format'
import { invalidateResourceCache } from '@/shared/lib/resourceCache'
const { data, error, load } = useResource(
  adminApi.sending,
  { real_sending_enabled: false },
  0,
  undefined,
  { key: 'admin:sending-status', staleTime: 30_000 },
)
const busy = ref(false)
const links = [
  { path: 'users', title: '账号管理', desc: '平台账号、抖音号、归属历史与添加记录', icon: FolderCog },
  { path: 'runs', title: '运行管理', desc: '查看全局运行记录和任务队列', icon: Activity },
  { path: 'packages', title: '权益管理', desc: '管理套餐、额度、授权和兑换卡密', icon: WalletCards },
  { path: 'official-emojis', title: '官方表情', desc: '实时同步抖音官方表情并控制用户可选范围', icon: SmilePlus },
  { path: 'contacts', title: '联系方式管理', desc: '管理用户可见的QQ群、微信群和其他联系渠道', icon: ContactRound },
  { path: 'audit', title: '操作审计', desc: '查看管理员操作记录', icon: FileCheck },
]
async function toggle(value: boolean) {
  try {
    await ElMessageBox.confirm(
      value
        ? '开启后，已配置的定时任务可以正常入队并真实发送。'
        : '暂停后不再创建新发送任务，正在执行的任务按原规则处理。',
      '系统发送开关',
      { confirmButtonText: value ? '开启' : '暂停', cancelButtonText: '取消' },
    )
    busy.value = true
    data.value = await adminApi.setSending(value)
    invalidateResourceCache('admin:sending-status')
    invalidateResourceCache('settings:global-status')
    invalidateResourceCache('accounts:')
  } catch (e) {
    if (e !== 'cancel' && e !== 'close') ElMessage.error(errorText(e))
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <div class="stack">
    <PageHeader title="管理中心" description="查看全局运行情况，协助用户管理抖音号。" />
    <section class="panel">
      <div class="row between">
        <div>
          <h2>系统发送器</h2>
          <p class="muted small" style="margin-top: 6px">
            {{
              data.real_sending_enabled ? '已启用 · 用户按自己的设置发送' : '已暂停 · 设置仍可保存'
            }}
          </p>
        </div>
        <el-switch
          :model-value="data.real_sending_enabled"
          :disabled="!!error || busy"
          :loading="busy"
          aria-label="系统发送器"
          @change="(v: boolean | string | number) => toggle(Boolean(v))"
        />
      </div>
      <button v-if="error" class="text-button" @click="load()">重新获取开关状态</button>
    </section>
    <div class="link-grid">
      <RouterLink
        v-for="link in links"
        :key="link.path"
        :to="'/admin/' + link.path"
        class="panel link-card"
      >
        <component :is="link.icon" :size="24" />
        <h3>{{ link.title }}</h3>
        <p>{{ link.desc }}</p>
      </RouterLink>
    </div>
  </div>
</template>
