<script setup lang="ts">
import { ref } from 'vue'
import { Crown, MessageCircle } from 'lucide-vue-next'
import { ElMessage } from 'element-plus'
import PageHeader from '@/shared/components/PageHeader.vue'
import StatePanel from '@/shared/components/StatePanel.vue'
import SupportGroupDialog from '@/modules/support/components/SupportGroupDialog.vue'
import { useResource } from '@/shared/composables/useResource'
import { subscriptionApi } from '../adapters/api'
import { dateTime, errorText } from '@/shared/lib/format'
const { data, error, loading, load } = useResource(
  async () => ({
    status: await subscriptionApi.status(),
    offers: (await subscriptionApi.offers()).offers,
  }),
  null,
)
const busy = ref('')
const supportOpen = ref(false)
async function claim(id: string) {
  busy.value = id
  try {
    await subscriptionApi.claim(id)
    ElMessage.success('套餐已领取')
    await load()
  } catch (e) {
    ElMessage.error(errorText(e))
  } finally {
    busy.value = ''
  }
}
</script>
<template>
  <div class="narrow-page stack">
    <PageHeader
      title="我的套餐"
      back="/me"
      description="有效期内，每个抖音号独立使用每日发送额度。"
    /><StatePanel :loading="loading" :error="error" @retry="load()" />
    <template v-if="data && !loading && !error">
      <section class="panel stack">
        <div class="row">
          <span class="avatar"><Crown /></span>
          <div>
            <h2>
              {{
                data.status.unlimited
                  ? '管理员权益'
                  : data.status.active
                    ? '套餐使用中'
                    : '暂无有效套餐'
              }}
            </h2>
            <p class="small muted">
              {{ data.status.unlimited ? '发送目标数量不限' : '每个抖音号每天最多30个目标' }}
            </p>
          </div>
        </div>
        <p v-if="data.status.active_until" class="notice">
          有效至 {{ dateTime(data.status.active_until) }}
        </p>
      </section>
      <section class="panel stack">
        <h2>可领取套餐</h2>
        <p v-if="!data.offers?.length" class="muted small">目前没有可领取的套餐。</p>
        <article v-for="offer in data.offers" :key="offer.id" class="record-card">
          <div class="row between">
            <h3 class="break">{{ offer.name }}</h3>
            <span class="badge">{{
              offer.validity_type === 'duration' ? offer.duration_days + '天' : '活动套餐'
            }}</span>
          </div>
          <p class="small muted">
            {{
              offer.validity_type === 'duration'
                ? '领取后生效，可叠加有效期'
                : '统一结束时间：' + dateTime(offer.fixed_expires_at)
            }}
          </p>
          <button
            class="btn secondary"
            :disabled="offer.claimed || !!busy"
            @click="claim(offer.id)"
          >
            {{ offer.claimed ? '已领取' : busy === offer.id ? '领取中…' : '领取套餐' }}
          </button>
        </article>
      </section>
      <section class="panel stack">
        <h2>套餐记录</h2>
        <p v-if="!data.status.entitlements?.length" class="muted small">暂无套餐记录。</p>
        <article v-for="item in data.status.entitlements" :key="item.id" class="record-card">
          <div class="row between">
            <strong>{{ item.source === 'admin_grant' ? '管理员发放' : '领取套餐' }}</strong
            ><span class="badge" :class="item.currently_active ? 'good' : ''">{{
              item.currently_active ? '生效中' : '未生效或已结束'
            }}</span>
          </div>
          <p class="small muted">
            {{ dateTime(item.starts_at) }}<br>至 {{ dateTime(item.expires_at) }}
          </p>
        </article>
      </section>
    </template>
    <section class="panel stack">
      <div>
        <h2>套餐与使用帮助</h2>
        <p class="small muted" style="margin-top: 6px">
          套餐领取、发送额度或使用过程有疑问，可以加入Sparkpilot官方交流群。
        </p>
      </div>
      <button type="button" class="btn secondary full" @click="supportOpen = true">
        <MessageCircle :size="18" />查看官方QQ群
      </button>
    </section>
    <SupportGroupDialog v-model="supportOpen" />
  </div>
</template>
