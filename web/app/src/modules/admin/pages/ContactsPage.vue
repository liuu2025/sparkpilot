<script setup lang="ts">
import { reactive, ref } from 'vue'
import { ArrowDown, ArrowUp, Eye, EyeOff, Plus, Trash2 } from 'lucide-vue-next'
import { ElMessage } from 'element-plus'
import PageHeader from '@/shared/components/PageHeader.vue'
import StatePanel from '@/shared/components/StatePanel.vue'
import { errorText } from '@/shared/lib/format'
import { supportApi, contactImage, type ContactInput, type SupportContact } from '@/modules/support/adapters/api'

const contacts=ref<SupportContact[]>([]), loading=ref(false), error=ref(''), editing=ref<SupportContact|null>(null), editorOpen=ref(false), image=ref<File|null>(null), busy=ref(false)
const form=reactive<ContactInput>({kind:'qq_group',title:'',summary:'',description:'',visible:true,fields:[]})
async function load(){loading.value=true;error.value='';try{contacts.value=(await supportApi.adminContacts()).contacts}catch(e){error.value=errorText(e)}finally{loading.value=false}}
function edit(item?:SupportContact){editing.value=item||null;editorOpen.value=true;Object.assign(form,item?{kind:item.kind,title:item.title,summary:item.summary,description:item.description,visible:item.visible,fields:item.fields.map(v=>({...v}))}:{kind:'qq_group',title:'',summary:'',description:'',visible:true,fields:[]});image.value=null}
function addField(){form.fields.push({label:'',value:'',button_label:'复制'})}
function pick(e:Event){image.value=(e.target as HTMLInputElement).files?.[0]||null}
async function save(){busy.value=true;try{let id=editing.value?.id;if(id)await supportApi.update(id,form);else id=(await supportApi.create(form)).id;if(image.value)await supportApi.uploadImage(id,image.value);ElMessage.success('联系方式已保存');editorOpen.value=false;editing.value=null;await load()}catch(e){ElMessage.error(errorText(e))}finally{busy.value=false}}
async function visibility(item:SupportContact){try{await supportApi.update(item.id,{kind:item.kind,title:item.title,summary:item.summary,description:item.description,visible:!item.visible,fields:item.fields});await load()}catch(e){ElMessage.error(errorText(e))}}
async function move(item:SupportContact,direction:'up'|'down'){try{await supportApi.move(item.id,direction);await load()}catch(e){ElMessage.error(errorText(e))}}
async function clearImage(){if(!editing.value)return;try{await supportApi.deleteImage(editing.value.id);editing.value.has_image=false;image.value=null;ElMessage.success('图片已删除')}catch(e){ElMessage.error(errorText(e))}}
void load()
</script>

<template>
  <div class="content-page stack">
<PageHeader title="联系方式管理" back="/admin" description="管理用户可见的QQ群、微信群和其他联系渠道"><button class="btn" @click="edit()"><Plus :size="17" />新增联系方式</button></PageHeader>
    <StatePanel :loading="loading" :error="error" :empty="!contacts.length" text="暂时没有联系方式" @retry="load" />
    <div v-if="!loading&&!error" class="contact-admin-list">
      <article v-for="(item,index) in contacts" :key="item.id" class="panel contact-admin-card">
        <div class="row between"><div><div class="row"><strong>{{ item.title }}</strong><span class="badge" :class="{good:item.visible}">{{ item.visible?'显示中':'已隐藏' }}</span></div><p class="small muted">{{ item.summary || '没有折叠摘要' }}</p></div><img v-if="item.has_image" :src="contactImage(item)" :alt="item.title"></div>
        <div class="row actions"><button class="text-button" @click="edit(item)">编辑</button><button class="text-button" @click="visibility(item)"><component :is="item.visible?EyeOff:Eye" :size="15" />{{ item.visible?'隐藏':'显示' }}</button><button class="text-button" :disabled="index===0" @click="move(item,'up')"><ArrowUp :size="15" />上移</button><button class="text-button" :disabled="index===contacts.length-1" @click="move(item,'down')"><ArrowDown :size="15" />下移</button></div>
      </article>
    </div>
    <el-dialog v-model="editorOpen" :title="editing?.id?'编辑联系方式':'新增联系方式'" width="min(620px, calc(100vw - 24px))" append-to-body>
      <form class="form" @submit.prevent="save">
        <label class="field">类型<select v-model="form.kind"><option value="qq_group">QQ群</option><option value="wechat_group">微信群</option><option value="official_account">公众号</option><option value="other">其他</option></select></label>
        <label class="field">显示标题<input v-model.trim="form.title" required maxlength="100" placeholder="例如 Sparkpilot 用户微信群"></label>
        <label class="field">折叠摘要<input v-model.trim="form.summary" maxlength="200" placeholder="例如 微信群 · 扫码加入"></label>
        <label class="field">详细说明<textarea v-model="form.description" maxlength="2000" placeholder="支持换行，不支持HTML" /></label>
        <label class="field">图片（JPG/PNG，不超过2MB）<input type="file" accept="image/jpeg,image/png" @change="pick"></label>
        <button v-if="editing?.has_image" type="button" class="text-button danger" @click="clearImage"><Trash2 :size="15" />删除现有图片</button>
        <div class="stack"><div class="row between"><strong>可复制内容</strong><button type="button" class="text-button" @click="addField"><Plus :size="15" />增加一项</button></div><div v-for="(field,index) in form.fields" :key="index" class="field-row"><input v-model.trim="field.label" required placeholder="名称，如QQ群号"><input v-model.trim="field.value" required placeholder="内容"><input v-model.trim="field.button_label" placeholder="按钮文字"><button type="button" class="text-button danger" @click="form.fields.splice(index,1)"><Trash2 :size="16" /></button></div></div>
        <label class="row"><input v-model="form.visible" type="checkbox">保存后向用户显示</label><button class="btn full" :disabled="busy">{{ busy?'正在保存…':'保存联系方式' }}</button>
      </form>
    </el-dialog>
  </div>
</template>
<style scoped>.contact-admin-list{display:grid;gap:12px}.contact-admin-card{display:grid;gap:14px}.contact-admin-card img{width:86px;height:86px;object-fit:cover;border-radius:10px}.actions{flex-wrap:wrap}.field-row{display:grid;grid-template-columns:1fr 1.5fr 1fr auto;gap:8px}.danger{color:var(--danger)}@media(max-width:767px){.field-row{grid-template-columns:1fr}.field-row button{justify-self:start}}</style>
