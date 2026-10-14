<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { api } from './api'
import type { Project } from './types'
const props=defineProps<{project:Project;asOf:string}>()
const emit=defineEmits<{changed:[]}>()
const tags=ref<any[]>([]), selected=ref<number[]>([]), funds=ref<any[]>([]), totals=ref<any[]>([]), error=ref(''),busy=ref(false)
const tagDraft=ref({category:'技术方向',name:'',aliases:''})
const draft=ref<any>({date:props.asOf,kind:'receipt',scope:'company',source:'national',amount:'',description:'',reference:''})
const names:Record<string,string>={national:'国拨',self:'自筹',matching:'国网配套',budget:'预算',receipt:'到账',expense:'支出',adjustment:'预算调整',project:'项目总体',company:'我司'}
async function load(){try{const [t,f]=await Promise.all([api.businessTags(),api.businessFunding(props.project.projectName,props.asOf)]);tags.value=t;selected.value=(props.project.tags||[]).map((t:any)=>t.id);funds.value=f.entries;totals.value=f.totals}catch(e){error.value=String(e)}}
async function saveTags(){busy.value=true;error.value='';try{await api.assignBusinessTags(props.project.projectName,props.project.version!,selected.value);emit('changed')}catch(e){error.value=String(e)}finally{busy.value=false}}
async function addTag(){busy.value=true;error.value='';try{await api.saveBusinessTag({...tagDraft.value,aliases:tagDraft.value.aliases.split(/[,，\n]/).map(s=>s.trim()).filter(Boolean)});await load();tagDraft.value.name=''}catch(e){error.value=String(e)}finally{busy.value=false}}
async function saveFunding(){busy.value=true;error.value='';try{await api.saveBusinessFunding(props.project.projectName,draft.value);draft.value={date:props.asOf,kind:'receipt',scope:'company',source:'national',amount:'',description:'',reference:''};await load();emit('changed')}catch(e){error.value=String(e)}finally{busy.value=false}}
function edit(f:any){draft.value={...f}}
onMounted(load)
</script>
<template>
 <section class="business-panel">
  <h2>标签</h2><p>总体属性：卡脖子 {{project.chokePoint||'尚未确认'}} · 点大面广 {{project.broadImpact||'尚未确认'}}</p>
  <div class="tag-options"><label v-for="tag in tags" :key="tag.id"><input v-model="selected" type="checkbox" :value="tag.id">{{tag.category}} / {{tag.name}}</label><span v-if="!tags.length">尚无标签，可由管理员维护字典。</span></div><button class="secondary" :disabled="busy" @click="saveTags">保存项目标签</button>
  <details v-if="api.isAdmin()"><summary>维护标签字典</summary><form class="business-form" @submit.prevent="addTag"><label>类别<input v-model="tagDraft.category" aria-label="类别" required list="tag-categories"><datalist id="tag-categories"><option>技术方向</option><option>卡脖子</option><option>点大面广</option></datalist></label><label>名称<input v-model="tagDraft.name" required></label><label>同义名称（逗号分隔）<input v-model="tagDraft.aliases"></label><button class="primary" :disabled="busy">新增标签</button></form></details>
  <h2>预算、到账与支出 <small>单位：万元 · 截至 {{asOf}}</small></h2>
  <div class="table-scroll"><table><thead><tr><th>范围</th><th>来源</th><th>调整后预算</th><th>预算调整</th><th>累计到账</th><th>累计支出</th></tr></thead><tbody><tr v-for="row in totals" :key="row.scope+row.source"><td>{{names[row.scope]}}</td><td>{{names[row.source]}}</td><td>{{row.budget||'未知'}}</td><td>{{row.adjustment||'未记录'}}</td><td>{{row.received||'未记录'}}</td><td>{{row.spent||'未记录'}}</td></tr></tbody></table></div>
  <form class="business-form" @submit.prevent="saveFunding"><label>发生日期<input v-model="draft.date" type="date" required></label><label>类型<select v-model="draft.kind"><option value="budget">预算</option><option value="receipt">到账</option><option value="expense">支出</option><option value="adjustment">预算调整</option></select></label><label>范围<select v-model="draft.scope"><option value="company">我司</option><option value="project">项目总体</option></select></label><label>来源<select v-model="draft.source"><option value="national">国拨</option><option value="self">自筹</option><option value="matching">国网配套</option></select></label><label>金额（万元）<input v-model="draft.amount" inputmode="decimal" required placeholder="最多六位小数"></label><label>说明<input v-model="draft.description" :required="draft.kind==='adjustment'||!!draft.id"></label><label>凭证或引用<input v-model="draft.reference"></label><button class="primary" :disabled="busy">{{draft.id?'保存修订':'新增明细'}}</button><button v-if="draft.id" type="button" @click="draft.id=undefined">取消修订</button></form>
  <div class="table-scroll"><table><thead><tr><th>日期</th><th>范围 / 类型</th><th>来源</th><th>金额</th><th>说明 / 引用</th><th>操作</th></tr></thead><tbody><tr v-for="f in funds" :key="f.id"><td>{{f.date}}</td><td>{{names[f.scope]}} / {{names[f.kind]}}</td><td>{{names[f.source]}}</td><td>{{f.amount}}</td><td>{{f.description}} {{f.reference}}</td><td><button @click="edit(f)">修订</button></td></tr></tbody></table></div>
  <p v-if="error" class="form-error" role="alert">{{error}}</p>
 </section>
</template>
<style scoped>
.business-panel{margin:24px 0;padding:20px;border:1px solid #dce5e6;background:#fff}h2{font-size:18px;margin:24px 0 12px}small{font-size:12px;font-weight:400}.business-form{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:12px;margin:18px 0;align-items:end}.business-form button{padding:10px}.tag-options{display:flex;flex-wrap:wrap;gap:14px;margin-bottom:12px}.tag-options label{flex-direction:row;align-items:center}.tag-options input{width:auto}table{width:100%;min-width:650px}td,th{padding:10px;text-align:left}details{margin-top:16px}@media(max-width:700px){.business-form{grid-template-columns:1fr 1fr}.business-panel{padding:12px}}
</style>
