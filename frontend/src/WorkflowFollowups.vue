<script setup lang="ts">
import { computed, onBeforeUnmount, reactive, ref, watch } from 'vue'
import { api, ApiError } from './api'
import type { StandardWorkflow, WorkflowFollowup } from './types'
const props = defineProps<{ projectId: string; workflow: StandardWorkflow; today: string }>()
const emit = defineEmits<{ changed: []; dirty: [boolean]; busy: [boolean] }>()
const editor = ref<'settings' | 'record' | null>(null), editing = ref<WorkflowFollowup | null>(null)
const busy = ref(false), error = ref(''), baseline = ref(''), settingsVersion = ref(0)
const settings = reactive({ months: 3, start: '' })
const record = reactive({ version: 0, status: '已完成', actualDate: '', result: '' })
const state = computed(() => JSON.stringify(editor.value === 'settings' ? settings : record))
const dirty = computed(() => !!editor.value && state.value !== baseline.value)
watch(dirty, value => emit('dirty', value))
watch(busy, value => emit('busy', value))
onBeforeUnmount(() => { emit('dirty', false); emit('busy', false) })
function openSettings() { if (busy.value || (dirty.value && !window.confirm('有未保存的修改，确定放弃吗？'))) return; Object.assign(settings, { months: props.workflow.followupMonths || 3, start: props.workflow.followupStart }); settingsVersion.value = props.workflow.version; editor.value = 'settings'; baseline.value = state.value; error.value = '' }
function openRecord(f: WorkflowFollowup, complete = false) { if (busy.value || (dirty.value && !window.confirm('有未保存的修改，确定放弃吗？'))) return; editing.value = f; Object.assign(record, { version: f.version, status: complete ? '已完成' : f.status, actualDate: f.actualDate || props.today, result: f.result }); editor.value = 'record'; baseline.value = state.value; error.value = '' }
defineExpose({ openRecord, openSettings })
function close() { if (busy.value || (dirty.value && !window.confirm('有未保存的修改，确定放弃吗？'))) return; editor.value = null; error.value = '' }
async function save() {
  if (editor.value === 'settings' && (!Number.isInteger(settings.months) || !settings.months || settings.months < 1 || settings.months > 120)) { error.value = '请填写1至120个月的跟进周期'; return }
  busy.value = true; error.value = ''
  try {
    if (editor.value === 'settings') await api.configureWorkflowFollowups({ projectId: props.projectId, version: settingsVersion.value, months: settings.months!, start: settings.start })
    else if (editing.value) await api.updateWorkflowFollowup(editing.value.id, { ...record, actualDate: record.status === '已完成' ? record.actualDate : '' })
    editor.value = null; emit('changed')
  } catch (e) { error.value = e instanceof ApiError ? e.message : '跟进保存失败' } finally { busy.value = false }
}
</script>

<template>
  <div v-if="editor" class="followup-overlay" @mousedown.self="close"><form class="followup-dialog" role="dialog" aria-modal="true" :aria-label="editor === 'settings' ? '修改跟进周期' : '记录进度跟进'" @submit.prevent="save" @keydown.esc.prevent="close"><header><h3>{{ editor === 'settings' ? '修改跟进周期' : '记录进度跟进' }}</h3><button type="button" class="text-button" @click="close">关闭</button></header><div class="body"><p v-if="error" class="error" role="alert">{{ error }}</p><template v-if="editor === 'settings'"><label>每多少个月跟进一次<input v-model.number="settings.months" type="number" min="1" max="120" required /></label><label>起算日期<input v-model="settings.start" type="date" :max="today" /></label><p class="hint">默认每三个月跟进一次，起算日期采用建项实际日期，可直接修改。修改后未开展的旧节点直接删除并重新安排。填写结题日期后，每隔一个周期生成一个节点，直到结题之前；结题日期未填时先安排下一期。</p></template><template v-else><p>计划跟进日期：{{ editing?.plannedDate }}</p><label>状态<select v-model="record.status"><template v-if="editing && ['已完成','已跳过','已取消'].includes(editing.status)"><option>{{ editing.status }}</option></template><template v-else><option value="未完成">未开始</option><option>进行中</option><option>已完成</option><option>已跳过</option></template></select></label><label v-if="record.status === '已完成'">实际跟进日期<input v-model="record.actualDate" type="date" :max="workflow.followupStop || today" required /></label><label>{{ record.status === '已跳过' ? '跳过原因' : '跟进结果' }}<textarea v-model="record.result" rows="4" :required="['已完成','已跳过'].includes(record.status)" /></label></template></div><footer><button type="button" class="secondary" @click="close">取消</button><button class="primary" :disabled="busy">{{ busy ? '保存中…' : '保存' }}</button></footer></form></div>
</template>

<style scoped>
.followup-dialog>header{display:flex;justify-content:space-between;align-items:center;gap:12px}.followup-dialog h3{margin:0;font-size:17px}.hint{font-size:13px;color:#778392;line-height:1.7}.followup-overlay{position:fixed;inset:0;z-index:60;background:#18253466;display:flex;justify-content:flex-end}.followup-dialog{background:#fff;width:min(560px,100%);height:100%;display:flex;flex-direction:column}.followup-dialog>header,.body,.followup-dialog>footer{padding:20px 24px}.body{flex:1;overflow:auto;display:flex;flex-direction:column;gap:16px}.body label{display:grid;gap:7px;font-size:14px}.body input,.body select,.body textarea{padding:10px;border:1px solid #d8dfe8;border-radius:5px;font:inherit;box-sizing:border-box;width:100%}.followup-dialog>footer{display:flex;justify-content:flex-end;gap:10px;border-top:1px solid #e1e6ed}.error{color:#aa4545;font-size:14px}.text-button{border:0;background:none;color:#446b99;font:inherit;cursor:pointer}.secondary,.primary{border:1px solid #d8dfe8;border-radius:5px;background:#fff;color:#446b99;padding:8px 13px;font:inherit;cursor:pointer}.primary{background:#446b99;color:white;border-color:#446b99}button:disabled{opacity:.5;cursor:default}
</style>
