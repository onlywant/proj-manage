<script setup lang="ts">
import { computed, ref } from 'vue'
import { api } from './api'
import type { Actual, Milestone, ProjectDetail, Requirement, StatusRecord } from './types'

const props = defineProps<{ detail: ProjectDetail; today: string; expandNodes?: boolean }>()
const emit = defineEmits<{ close: []; saved: [] }>()
const date = ref(props.today), saving = ref(false), error = ref('')
const nodes = ref(props.detail.milestones.map(m => ({ ...m })))
const funding=ref<any[]>([])
 function addFunding(){funding.value.push({date:date.value,kind:'receipt',scope:'company',source:'national',amount:'',description:'',reference:''})}
 const extraOutcomes=ref<any[]>([])
 function addOutcome(){extraOutcomes.value.push({outcomeCategory:'',outcomeName:'',unit:'项',value:'',reference:''})}

const goalMap = new Map<string, Requirement>()
for (const r of props.detail.requirements) if (r.metricCategory === '成果') goalMap.set(JSON.stringify([r.outcomeCategory, r.outcomeName, r.unit]), r)
const outcomes = ref([...goalMap.values()].map(goal => ({ goal, value: '' })))
const dynamic = ref({ currentSituation: '', riskLevel: '无风险', riskDescription: '', actionsTaken: '', actionResult: '', nextPlan: '' })
const pendingRiskCount = computed(() => props.detail.statuses.filter(s => (s.riskLevel !== '无风险' || s.needsAttention) && !s.riskClosedDate).length)
function changed(m: Milestone) { const old = props.detail.milestones.find(item => item.id === m.id)!; return ['plannedDate', 'actualCompletionDate', 'status', 'description'].some(key => m[key as keyof Milestone] !== old[key as keyof Milestone]) }
function complete(m: Milestone) { m.status = m.actualCompletionDate ? '已完成' : '未开始' }
async function save() {
  saving.value = true; error.value = ''
  try {
    const actuals: Partial<Actual>[] = []

    for (const row of outcomes.value) if (row.value !== '') actuals.push({ occurredDate: date.value, metricCategory: '成果', outcomeCategory: row.goal.outcomeCategory, outcomeName: row.goal.outcomeName, unit: row.goal.unit, actualValue: Number(row.value) })
    for(const row of extraOutcomes.value) {if(!row.outcomeCategory.trim()||!row.outcomeName.trim()||row.value==='')throw new Error('请填写成果类别、名称和数量');actuals.push({occurredDate:date.value,metricCategory:'成果',outcomeCategory:row.outcomeCategory,outcomeName:row.outcomeName,unit:row.unit,actualValue:Number(row.value),reference:row.reference})}
    let status: Partial<StatusRecord> | undefined
    if ([dynamic.value.currentSituation, dynamic.value.nextPlan, dynamic.value.riskDescription, dynamic.value.actionsTaken, dynamic.value.actionResult].some(value => value.trim())) status = { ...dynamic.value, riskLevel: dynamic.value.riskLevel as StatusRecord['riskLevel'], recordedAt: `${date.value}T12:00:00+08:00`, needsAttention: dynamic.value.riskLevel !== '无风险' }
    if (dynamic.value.riskLevel !== '无风险' && !dynamic.value.riskDescription.trim()) throw new Error('请填写风险说明')
    if (!status && !nodes.value.some(changed) && !actuals.length && !funding.value.length) throw new Error('请填写进展或更新记录')
    await api.updateProgress(props.detail.project.id!, props.detail.project.version!, nodes.value.filter(changed), actuals, status, funding.value)
    emit('saved')
  } catch (e) { error.value = e instanceof Error ? e.message : '更新失败' }
  finally { saving.value = false }
}
</script>

<template>
  <div class="modal-backdrop" @mousedown.self="!saving && $emit('close')"><form class="modal progress-modal" @submit.prevent="save">
    <header><h2>更新进展</h2><button type="button" class="close-button" :disabled="saving" title="关闭" @click="$emit('close')">×</button></header>
    <section class="progress-primary"><strong>{{ detail.project.projectName }}</strong><div class="form-grid"><label>业务发生日期<input v-model="date" type="date" :max="today" required></label><label>新增风险<select v-model="dynamic.riskLevel"><option>无风险</option><option>低</option><option>中</option><option>高</option></select></label><label class="span-2">当前进展<textarea v-model="dynamic.currentSituation" rows="3"></textarea></label><label class="span-2">问题或风险<textarea v-model="dynamic.riskDescription" :required="dynamic.riskLevel !== '无风险'"></textarea></label><label>管理手段<textarea v-model="dynamic.actionsTaken" rows="2"></textarea></label><label>管理结果<textarea v-model="dynamic.actionResult" rows="2"></textarea></label><label class="span-2">下一步计划<textarea v-model="dynamic.nextPlan" rows="2"></textarea></label></div><p v-if="pendingRiskCount" class="muted">未解决风险：{{ pendingRiskCount }} 项</p></section>
    <details :open="expandNodes"><summary>节点日期</summary><div class="table-scroll"><table><thead><tr><th>节点</th><th>计划日期</th><th>实际完成日期</th></tr></thead><tbody><tr v-for="m in nodes" :key="m.id"><td>{{ m.name }}</td><td><input v-if="m.name !== '验收'" v-model="m.plannedDate" type="date" :aria-label="m.name + '计划日期'"><span v-else>—</span></td><td><input v-model="m.actualCompletionDate" type="date" :max="today" :aria-label="m.name + '实际完成日期'" @change="complete(m)"></td></tr></tbody></table></div></details>
    <details><summary>经费明细（万元）</summary><button type="button" class="secondary" @click="addFunding">新增经费记录</button><div v-for="(f,index) in funding" :key="index" class="form-grid"><label>类型<select v-model="f.kind"><option value="receipt">到账</option><option value="expense">支出</option><option value="budget">预算</option><option value="adjustment">预算调整</option></select></label><label>范围<select v-model="f.scope"><option value="company">我司</option><option value="project">项目总体</option></select></label><label>来源<select v-model="f.source"><option value="national">国拨</option><option value="self">自筹</option><option value="matching">国网配套</option></select></label><label>发生日期<input v-model="f.date" type="date" required></label><label>金额<input v-model="f.amount" inputmode="decimal" required></label><label>说明<input v-model="f.description" :required="f.kind==='adjustment'"></label><label>凭证引用<input v-model="f.reference"></label><button type="button" @click="funding.splice(index,1)">移除</button></div></details>
    <details><summary>本次新增成果</summary><button type="button" class="secondary" @click="addOutcome">新增成果（不要求目标）</button><div v-for="(row,index) in extraOutcomes" :key="index" class="form-grid"><label>类别<input v-model="row.outcomeCategory" required></label><label>名称<input v-model="row.outcomeName" required></label><label>数量<input v-model="row.value" type="number" min="0" step="0.000001" required></label><label>单位<input v-model="row.unit" required></label><label>证明引用<input v-model="row.reference"></label><button type="button" @click="extraOutcomes.splice(index,1)">移除</button></div><div v-if="outcomes.length" class="form-grid"><label v-for="row in outcomes" :key="row.goal.id">{{ row.goal.outcomeName }}（{{ row.goal.unit }}）<input v-model="row.value" type="number" min="0" step="0.000001"></label></div></details>

    <p v-if="error" class="form-error" role="alert">{{ error }}</p>
    <footer class="modal-actions"><button type="button" :disabled="saving" @click="$emit('close')">取消</button><button class="primary" :disabled="saving">{{ saving ? '保存中…' : '保存进展' }}</button></footer>
  </form></div>
</template>

<style scoped>
.progress-modal { width: min(850px,100%); display: block; overflow: auto; border-radius: 8px; }
.progress-modal > header { position: sticky; top: 0; }
.progress-modal .modal-actions { position: sticky; bottom: 0; }
.progress-modal .form-grid { padding: 0; overflow: visible; }
.progress-modal > .form-error { margin: 16px var(--modal-gutter); }
section, details { margin: 16px var(--modal-gutter); padding-top: 12px; border-top: 1px solid #dce1e0; }
summary { cursor: pointer; font-weight: 600; padding-bottom: 12px; }
.progress-primary { border-top: 0; }
.progress-primary > strong { display: block; margin-bottom: 14px; }
h3 { font-size: 15px; margin: 0 0 12px; }
table { width: 100%; min-width: 620px; font-size: 13px; }
td input, td select { width: 100%; min-width: 120px; }
</style>
