<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { dateConditionError, dateConditionLabel, ledgerDateFields, ledgerDateOperators, normalizeDateCondition } from './ledger'
import type { LedgerDateCondition } from './ledger'

const props = defineProps<{ modelValue: LedgerDateCondition[] }>()
const emit = defineEmits<{ 'update:modelValue': [conditions: LedgerDateCondition[]] }>()
let nextId = 0
const expanded = ref(false)
const searchedField = ref('')
const submitted = ref(false)
const draft = ref<Array<LedgerDateCondition & { id: number }>>([])
const groups = [...new Set(ledgerDateFields.map(field => field.group))]
const errors = computed(() => draft.value.map(dateConditionError))
function addCondition() { draft.value.push({ id: nextId++, field: 'successDate', operator: 'range', from: '', to: '' }) }
function resetDraft() {
  draft.value = props.modelValue.map(condition => ({ ...condition, id: nextId++ }))
  if (!draft.value.length) addCondition()
  submitted.value = false
}
watch(() => props.modelValue, resetDraft, { immediate: true })
function toggle() { if (!expanded.value) { resetDraft(); searchedField.value = '' }; expanded.value = !expanded.value }
function apply() {
  submitted.value = true
  if (errors.value.some(Boolean)) return
  emit('update:modelValue', draft.value.map(({ id, ...condition }) => normalizeDateCondition(condition)))
  expanded.value = false
}
function remove(index: number) { emit('update:modelValue', props.modelValue.filter((_, i) => i !== index)) }
function fillRange(index: number, period: 'year' | 'month') {
  const now = new Date(), year = now.getFullYear(), month = now.getMonth()
  const row = draft.value[index]!
  row.operator = 'range'
  row.from = `${year}-${period === 'year' ? '01' : String(month + 1).padStart(2, '0')}-01`
  row.to = period === 'year' ? `${year}-12-31` : `${year}-${String(month + 1).padStart(2, '0')}-${new Date(year, month + 1, 0).getDate()}`
}
function availableFields(group: string, selected: string) {
  const keyword = searchedField.value.trim()
  return ledgerDateFields.filter(field => field.group === group && (!keyword || field.label.includes(keyword) || field.key === selected))
}
</script>

<template>
  <div class="ledger-time-filters">
    <div class="time-filter-toolbar">
      <button type="button" :aria-expanded="expanded" aria-controls="ledger-time-conditions" @click="toggle">{{ expanded ? '收起时间筛选' : '时间筛选' }}<span v-if="modelValue.length">（{{ modelValue.length }}）</span></button>
      <span v-for="(condition, index) in modelValue" :key="index" class="time-filter-chip">{{ dateConditionLabel(condition) }}<button type="button" :aria-label="'移除' + dateConditionLabel(condition)" @click="remove(index)">×</button></span>
    </div>
    <div v-if="expanded" id="ledger-time-conditions" class="time-filter-editor">
      <div class="time-filter-heading"><span>多个时间条件须同时满足</span><label>查找日期字段<input v-model="searchedField" type="search" placeholder="输入日期字段关键词"></label></div>
      <div v-for="(condition, index) in draft" :key="condition.id" class="time-filter-condition">
        <div class="time-filter-row">
          <label class="date-field-select">日期字段<select v-model="condition.field" :aria-label="'时间条件' + (index + 1) + '日期字段'"><template v-for="group in groups" :key="group"><optgroup v-if="availableFields(group, condition.field).length || group === '结题验收相关'" :label="group"><option v-for="field in availableFields(group, condition.field)" :key="field.key" :value="field.key">{{ field.label }}</option><option v-if="group === '结题验收相关' && (!searchedField.trim() || '延期结题时间'.includes(searchedField.trim()))" disabled>延期结题时间（尚未接入）</option></optgroup></template></select></label>
          <label>条件<select v-model="condition.operator" :aria-label="'时间条件' + (index + 1) + '匹配方式'"><option v-for="operator in ledgerDateOperators" :key="operator.key" :value="operator.key">{{ operator.label }}</option></select></label>
          <label v-if="condition.operator === 'range' || condition.operator === 'from'" class="filter-date">开始日期<div class="date-entry"><input v-model="condition.from" placeholder="YYYY-MM-DD" inputmode="numeric" :aria-label="'时间条件' + (index + 1) + '开始日期'" :aria-invalid="submitted && !!errors[index]" :aria-describedby="submitted && errors[index] ? 'time-error-' + condition.id : undefined"><label class="calendar-pick">日历<input type="date" :value="normalizeDateCondition(condition).from" :aria-label="'时间条件' + (index + 1) + '开始日期日历'" @change="condition.from = ($event.target as HTMLInputElement).value"></label></div></label>
          <label v-if="condition.operator === 'range' || condition.operator === 'to'" class="filter-date">结束日期<div class="date-entry"><input v-model="condition.to" placeholder="YYYY-MM-DD" inputmode="numeric" :aria-label="'时间条件' + (index + 1) + '结束日期'" :aria-invalid="submitted && !!errors[index]" :aria-describedby="submitted && errors[index] ? 'time-error-' + condition.id : undefined"><label class="calendar-pick">日历<input type="date" :value="normalizeDateCondition(condition).to" :aria-label="'时间条件' + (index + 1) + '结束日期日历'" @change="condition.to = ($event.target as HTMLInputElement).value"></label></div></label>
          <div class="time-row-actions"><template v-if="!['empty', 'filled'].includes(condition.operator)"><button type="button" @click="fillRange(index, 'year')">今年</button><button type="button" @click="fillRange(index, 'month')">本月</button></template><button type="button" :aria-label="'删除时间条件' + (index + 1)" @click="draft.splice(index, 1)">删除</button></div>
        </div>
        <p v-if="submitted && errors[index]" :id="'time-error-' + condition.id" class="time-condition-error" role="alert">{{ errors[index] }}</p>
      </div>
      <div class="time-editor-actions"><button type="button" @click="addCondition">添加时间条件</button><span>日期支持 YYYY-MM-DD、YYYY/MM/DD 或 YYYYMMDD</span><button type="button" @click="expanded = false">取消</button><button type="button" class="primary" @click="apply">应用时间筛选</button></div>
    </div>
  </div>
</template>

<style scoped>
.ledger-time-filters { border-top:1px solid #e8eeee; background:#fff; }
.time-filter-toolbar { display:flex; align-items:center; flex-wrap:wrap; gap:8px; padding:8px 10px; }
button { border:1px solid #ccd8da; border-radius:4px; background:#fff; padding:6px 10px; font-size:12px; }
.time-filter-chip { display:flex; align-items:center; gap:4px; background:#edf3f2; border-radius:3px; padding:3px 6px; font-size:12px; color:#526267; }
.time-filter-chip button { border:0; background:transparent; padding:0 4px; }
.time-filter-editor { padding:4px 10px 10px; max-height:40dvh; overflow:auto; }
.time-filter-heading { display:flex; align-items:center; justify-content:space-between; gap:12px; margin-bottom:8px; font-size:12px; color:#526267; }
.time-filter-heading label { flex-direction:row; align-items:center; gap:8px; }
.time-filter-heading input { width:190px; }
.time-filter-condition { border-top:1px solid #e8eeee; padding:8px 0; }
.time-filter-row { display:flex; align-items:end; gap:10px; flex-wrap:wrap; }
label { display:flex; flex-direction:column; gap:5px; min-width:0; font-size:12px; color:#526267; }
input,select { height:34px; min-height:0; padding:6px 8px; }
.date-field-select { flex:1 1 190px; max-width:260px; }
.filter-date { flex:1 1 180px; max-width:240px; }
.date-entry { display:flex; align-items:center; gap:5px; }
.date-entry>input { min-width:0; flex:1; width:130px; }
.calendar-pick { flex:none; position:relative; padding:8px 5px; color:#157b70; overflow:hidden; cursor:pointer; }
.calendar-pick input { position:absolute; inset:0; width:100%; height:100%; opacity:0; cursor:pointer; }
.calendar-pick:focus-within { outline:2px solid #157b70; }
.time-row-actions,.time-editor-actions { display:flex; align-items:center; gap:6px; flex-wrap:wrap; }
.time-editor-actions { margin-top:8px; }
.time-editor-actions span { margin-right:auto; font-size:12px; color:#718085; }
button.primary { color:#fff; background:#157b70; border-color:#157b70; }
.time-condition-error { color:#a33434; font-size:12px; margin:6px 0 0; }
@media(max-width:800px) { .time-filter-heading { align-items:flex-start; flex-direction:column; } .time-filter-editor { max-height:none; } .date-field-select,.filter-date { max-width:none; } .time-editor-actions span { flex-basis:100%; } }
</style>
