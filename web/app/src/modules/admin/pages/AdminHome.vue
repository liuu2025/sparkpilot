<script setup lang="ts">
import { ref } from 'vue'
import {
  ListChecks,
  UsersRound,
  AudioLines,
  Clock3,
  History,
  FileCheck,
  Crown,
  LogIn,
  KeyRound,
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
  { path: 'runs', title: '全部运行记录', desc: '跨账号查询与全局统计', icon: ListChecks },
  { path: 'users', title: '平台账号', desc: '查看用户与账号状态', icon: UsersRound },
  { path: 'accounts', title: '全部抖音号', desc: '查看归属并协助设置', icon: AudioLines },
  { path: 'queue', title: '全局任务队列', desc: '运行中与等待执行的任务', icon: Clock3 },
  { path: 'bindings', title: '归属历史', desc: '查看绑定、转移与注销记录', icon: History },
  {
    path: 'login-attempts',
    title: '添加抖音号记录',
    desc: '查看登录过程、结果与错误现场',
    icon: LogIn,
  },
  { path: 'audit', title: '操作审计', desc: '查看管理员操作记录', icon: FileCheck },
  { path: 'packages', title: '套餐发放', desc: '发放套餐、管理领取活动和查看记录', icon: Crown },
  { path: 'codes', title: '套餐卡密', desc: '生成、查看和作废兑换卡密', icon: KeyRound },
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
