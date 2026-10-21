<script setup lang="ts">
import { useRoute, useRouter } from 'vue-router'
import PageHeader from '@/shared/components/PageHeader.vue'

const route = useRoute()
const router = useRouter()
</script>

<template>
  <PageHeader
    title="卡密管理"
    back="/admin"
    description="生成和查询套餐卡密、永久额度卡密。"
  />
  <nav class="pills card-type-tabs" aria-label="卡密类型">
    <button :class="{ active: route.path === '/admin/codes' }" @click="router.push('/admin/codes')">套餐卡密</button>
    <button :class="{ active: route.path === '/admin/quota-codes' }" @click="router.push('/admin/quota-codes')">额度卡密</button>
    <button :class="{ active: route.path === '/admin/hub-redemptions' }" @click="router.push('/admin/hub-redemptions')">中枢兑换记录</button>
  </nav>
</template>

<style scoped>
.card-type-tabs {
  align-self: start;
}

</style>
