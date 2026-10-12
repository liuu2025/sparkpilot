<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import PageHeader from '@/shared/components/PageHeader.vue'
import StatePanel from '@/shared/components/StatePanel.vue'
import { adminApi } from '../adapters/api'
import { dateTime, errorText } from '@/shared/lib/format'

type View = 'operation' | 'records'
type Authorization = {
  id: number
  platform_account: string
  lifecycle_no: number
  granted_at: string
  revoked_at?: string
  state: 'active' | 'revoked' | 'superseded'
  note?: string
  revocation_reason?: string
}

const route = useRoute()
const router = useRouter()
const view = computed<View>(() => route.query.view === 'records' ? 'records' : 'operation')
const form = reactive({ account: '', note: '' })
const records = ref<Authorization[]>([])
const total = ref(0)
const query = ref('')
const state = ref('')
const busy = ref(false)
const loading = ref(false)
const error = ref('')

async function showView(value: View) {
  await router.replace({ query: { ...route.query, view: value === 'operation' ? undefined : value } })
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    const result = await adminApi.longTermAuthorizations({
      limit: 50,
      offset: 0,
      query: query.value.trim() || undefined,
      state: state.value || undefined,
    })
    records.value = result.authorizations
    total.value = result.total
  } catch (cause) {
    error.value = errorText(cause)
  } finally {
    loading.value = false
  }
}

watch(view, (value) => { if (value === 'records' && !records.value.length) void load() }, { immediate: true })

async function update(action: 'grant' | 'revoke') {
  try {
    await ElMessageBox.confirm(
      action === 'grant'
        ? `确认给平台账号 ${form.account} 开通长期授权？`
        : `确认撤销平台账号 ${form.account} 的长期授权？`,
      action === 'grant' ? '确认开通长期授权' : '确认撤销长期授权',
    )
    busy.value = true
    if (action === 'grant') await adminApi.grantLongTerm(form.account.trim(), form.note.trim())
    else await adminApi.revokeLongTerm(form.account.trim(), form.note.trim())
    ElMessage.success(action === 'grant' ? '长期授权已开通' : '长期授权已撤销')
    form.note = ''
    records.value = []
  } catch (cause) {
    if (cause !== 'cancel' && cause !== 'close') ElMessage.error(errorText(cause))
  } finally {
    busy.value = false
  }
}

function stateText(value: Authorization['state']) {
  return value === 'active' ? '生效中' : value === 'revoked' ? '已撤销' : '注册周期已失效'
}
</script>

<template>
  <div class="content-page stack">
    <PageHeader title="长期授权" back="/admin" description="开通或撤销长期发送资格，并查询授权历史。" />
    <div class="pills authorization-tabs" role="tablist" aria-label="长期授权管理内容">
      <button :class="{ active: view === 'operation' }" @click="showView('operation')">授权操作</button>
      <button :class="{ active: view === 'records' }" @click="showView('records')">授权记录</button>
    </div>

    <section v-if="view === 'operation'" class="panel form stack">
      <div><h2>授权操作</h2><p class="small muted">长期授权只激活发送资格和每日免费额度，不暂停或延长已有周卡、月卡、季卡。</p></div>
      <label class="field">平台账号<input v-model.trim="form.account" inputmode="numeric"></label>
      <label class="field">备注或撤销原因（选填）<input v-model="form.note" maxlength="500"></label>
      <div class="row wrap"><button class="btn" :disabled="busy || !form.account" @click="update('grant')">开通长期授权</button><button class="btn secondary" :disabled="busy || !form.account" @click="update('revoke')">撤销长期授权</button></div>
    </section>

    <section v-else class="panel records-panel">
      <div class="records-top">
        <div class="section-head"><div><h2>授权记录</h2><p class="small muted">“注册周期已失效”表示用户注销后重新注册，旧授权不会带入新账号周期。</p></div></div>
        <form class="filter-panel" @submit.prevent="load"><label class="field">平台账号<input v-model.trim="query" inputmode="numeric" placeholder="部分内容即可"></label><label class="field">授权状态<select v-model="state"><option value="">全部状态</option><option value="active">生效中</option><option value="revoked">已撤销</option><option value="superseded">注册周期已失效</option></select></label><button class="btn secondary">查询</button></form>
      </div>
      <StatePanel :loading="loading" :error="error" :empty="!records.length" text="暂时没有授权记录" @retry="load" />
      <template v-if="!loading && !error && records.length">
        <div class="desktop-table table-scroll"><table class="data-table"><thead><tr><th>平台账号</th><th>注册周期</th><th>开通时间</th><th>状态</th><th>备注 / 撤销原因</th></tr></thead><tbody><tr v-for="item in records" :key="item.id"><td>{{ item.platform_account }}</td><td>{{ item.lifecycle_no }}</td><td>{{ dateTime(item.granted_at, true) }}</td><td>{{ stateText(item.state) }}</td><td>{{ item.revocation_reason || item.note || '—' }}</td></tr></tbody></table></div>
        <div class="mobile-records"><article v-for="item in records" :key="item.id" class="record-card"><div class="row between"><strong>{{ item.platform_account }}</strong><span class="badge">{{ stateText(item.state) }}</span></div><p class="small muted">注册周期 {{ item.lifecycle_no }} · {{ dateTime(item.granted_at) }}<template v-if="item.revocation_reason || item.note"><br>{{ item.revocation_reason || item.note }}</template></p></article></div>
        <p class="small muted">共 {{ total }} 条，当前显示最近 {{ records.length }} 条。</p>
      </template>
    </section>
  </div>
</template>

<style scoped>
.authorization-tabs {
  align-self: start;
}
.form {
  width: min(100%, 720px);
}
</style>
