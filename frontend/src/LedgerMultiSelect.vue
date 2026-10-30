<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'

const props = defineProps<{ label: string; options: string[]; modelValue: string[] }>()
const emit = defineEmits<{ 'update:modelValue': [value: string[]] }>()
const root = ref<HTMLElement | null>(null)
const open = ref(false)
const alignRight = ref(false)
const query = ref('')
const draft = ref<string[]>([])
const searchable = computed(() => props.options.length > 10)
const visibleOptions = computed(() => {
  const keyword = query.value.trim().toLocaleLowerCase()
  return keyword ? props.options.filter(value => value.toLocaleLowerCase().includes(keyword)) : props.options
})
const triggerLabel = computed(() => {
  if (!props.modelValue.length) return '全部'
  if (props.modelValue.length === 1) return props.modelValue[0]
  return `已选 ${props.modelValue.length} 项`
})

function show() {
  draft.value = [...props.modelValue]
  query.value = ''
  const bounds = root.value?.getBoundingClientRect()
  const menuWidth = Math.min(340, window.innerWidth - 32)
  alignRight.value = !!bounds && bounds.left + menuWidth > window.innerWidth - 16
  open.value = true
}
function toggle() {
  if (open.value) open.value = false
  else show()
}
function setVisible(checked: boolean) {
  const visible = new Set(visibleOptions.value)
  draft.value = checked
    ? [...new Set([...draft.value, ...visibleOptions.value])]
    : draft.value.filter(value => !visible.has(value))
}
function invertVisible() {
  const selected = new Set(draft.value)
  for (const value of visibleOptions.value) {
    if (selected.has(value)) selected.delete(value)
    else selected.add(value)
  }
  draft.value = [...selected]
}
function cancel() { open.value = false }
function apply() {
  emit('update:modelValue', [...draft.value])
  open.value = false
}
function onDocumentPointer(event: PointerEvent) {
  if (open.value && !root.value?.contains(event.target as Node)) cancel()
}
function onDocumentKey(event: KeyboardEvent) {
  if (open.value && event.key === 'Escape') { event.preventDefault(); cancel() }
}
watch(() => props.modelValue, values => { if (open.value) draft.value = [...values] }, { deep: true })
onMounted(() => {
  document.addEventListener('pointerdown', onDocumentPointer)
  document.addEventListener('keydown', onDocumentKey)
})
onBeforeUnmount(() => {
  document.removeEventListener('pointerdown', onDocumentPointer)
  document.removeEventListener('keydown', onDocumentKey)
})
</script>

<template>
  <div ref="root" class="ledger-multi-select">
    <span class="multi-select-label">{{ label }}</span>
    <button class="multi-select-trigger" :class="{ 'has-selection': modelValue.length > 0 }" type="button" :aria-label="label + '筛选' + (modelValue.length ? `，已选 ${modelValue.length} 项` : '')" :aria-expanded="open" @click="toggle">
      <span class="trigger-value" :class="{ placeholder: !modelValue.length }">{{ triggerLabel }}</span><span class="trigger-chevron" aria-hidden="true"></span>
    </button>
    <div v-if="open" class="multi-select-menu" :class="{ 'align-right': alignRight }" role="dialog" :aria-label="label + '筛选选项'" @pointerdown.stop>
      <label v-if="searchable" class="multi-select-search"><svg class="search-icon" viewBox="0 0 20 20" aria-hidden="true"><circle cx="8.7" cy="8.7" r="5.7"/><path d="m13 13 4 4"/></svg><input v-model="query" :aria-label="'搜索' + label" :placeholder="'搜索' + label" type="text"><button v-if="query" type="button" class="search-clear" aria-label="清除搜索" title="清除搜索" @click="query = ''"><svg viewBox="0 0 16 16" aria-hidden="true"><path d="m4 4 8 8M12 4l-8 8"/></svg></button></label>
      <div class="multi-select-tools">
        <div class="multi-select-bulk-actions"><button type="button" :disabled="!visibleOptions.length" title="勾选当前显示的全部选项" @click="setVisible(true)">全选当前结果</button><button type="button" :disabled="!visibleOptions.length" title="反转当前显示选项的勾选状态" @click="invertVisible">反选当前结果</button></div>
        <span class="selected-count"><strong>{{ draft.length }}</strong> 项已选</span>
      </div>
      <div class="multi-select-list-caption">{{ searchable && query ? `匹配 ${visibleOptions.length} 项` : `共 ${props.options.length} 项` }}</div>
      <div class="multi-select-options" role="group" :aria-label="label + '可选项'">
        <label v-for="option in visibleOptions" :key="option" class="multi-select-option">
          <input v-model="draft" type="checkbox" :value="option"><span>{{ option }}</span>
        </label>
        <p v-if="!visibleOptions.length" class="multi-select-empty">没有匹配的选项</p>
      </div>
      <footer class="multi-select-footer">
        <button class="multi-select-clear" type="button" :disabled="!draft.length" @click="draft = []">清除已选</button>
        <div><button class="multi-select-cancel" type="button" @click="cancel">取消</button><button class="multi-select-apply" type="button" @click="apply">确定</button></div>
      </footer>
    </div>
  </div>
</template>

<style scoped>
.ledger-multi-select{position:relative;display:flex;flex:1 1 130px;min-width:0;flex-direction:column;gap:5px;color:#344b4f;font-size:12px}
.multi-select-label{overflow:hidden;color:#67797d;font-size:11px;font-weight:650;line-height:1.2;text-overflow:ellipsis;white-space:nowrap}
.multi-select-trigger{display:flex;align-items:center;justify-content:space-between;gap:8px;width:100%;height:36px;min-width:0;padding:6px 10px;border:1px solid #d2dede;border-radius:5px;background:#fff;color:#344b4f;text-align:left;cursor:pointer;transition:border-color .15s,box-shadow .15s,background .15s}
.multi-select-trigger:hover{border-color:#8cbab4;background:#fcfefe}.multi-select-trigger[aria-expanded=true]{border-color:#328d83;box-shadow:0 0 0 3px #e6f3f0}.multi-select-trigger.has-selection{border-color:#86bdb6;background:#fbfefd}
.trigger-value{min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}.trigger-value.placeholder{color:#849295}.trigger-chevron{position:relative;flex:none;width:8px;height:8px;margin-right:2px;border-right:1.5px solid #718387;border-bottom:1.5px solid #718387;transform:translateY(-2px) rotate(45deg);transition:transform .15s}.multi-select-trigger[aria-expanded=true] .trigger-chevron{transform:translateY(2px) rotate(225deg)}
.multi-select-menu{position:absolute;top:calc(100% + 7px);left:0;z-index:30;width:min(340px,calc(100vw - 32px));padding:13px;background:#fff;border:1px solid #d2dede;border-radius:8px;box-shadow:0 14px 34px #14363820}.multi-select-menu.align-right{right:0;left:auto}
.multi-select-search{display:flex;flex-direction:row;align-items:center;gap:8px;height:36px;padding:0 9px;border:1px solid #d1dddd;border-radius:5px;background:#fbfdfd;color:#7c8c8f;font-size:12px;font-weight:400;transition:border-color .15s,box-shadow .15s}.multi-select-search:focus-within{border-color:#62a79f;box-shadow:0 0 0 3px #e8f4f2}.search-icon{width:16px;height:16px;flex:none;fill:none;stroke:#789094;stroke-linecap:round;stroke-width:1.5}.multi-select-search input{width:100%;height:30px;min-width:0;padding:4px 0;border:0;outline:0;background:transparent;box-shadow:none;color:#344b4f;font:inherit}.multi-select-search input:focus{border:0;box-shadow:none}.multi-select-search input::placeholder{color:#9aa7a9}.search-clear{display:grid;place-items:center;width:22px;height:22px;padding:0;border:0;border-radius:50%;background:transparent;color:#8d9a9c;cursor:pointer}.search-clear:hover{background:#edf4f3;color:#4e6f6d}.search-clear svg{width:13px;height:13px;fill:none;stroke:currentColor;stroke-linecap:round;stroke-width:1.4}
.multi-select-tools{display:flex;align-items:center;justify-content:space-between;gap:12px;padding:12px 1px 8px;color:#89979a;font-size:11px}.multi-select-bulk-actions{display:flex;gap:12px;min-width:0}.multi-select-tools button,.multi-select-clear{padding:0;border:0;background:transparent;color:#287c73;font:inherit;cursor:pointer;white-space:nowrap}.multi-select-tools button:hover,.multi-select-clear:hover{color:#14594f;text-decoration:underline}.multi-select-tools button:disabled{color:#b2bdbd;cursor:default;text-decoration:none}.selected-count{flex:none;color:#718184}.selected-count strong{color:#287c73;font-weight:700}
.multi-select-list-caption{padding:7px 7px 6px;border-top:1px solid #edf2f1;color:#89979a;font-size:11px}
.multi-select-options{max-height:240px;overflow:auto;padding:3px 0;border-bottom:1px solid #edf2f1;overscroll-behavior:contain}.multi-select-option{display:flex;flex-direction:row;align-items:center;gap:9px;min-height:34px;padding:5px 7px;border-radius:5px;color:#344b4f;font-size:12px;font-weight:400;cursor:pointer}.multi-select-option:hover{background:#f0f7f6}.multi-select-option span{min-width:0;overflow-wrap:anywhere}.multi-select-option input{appearance:none;width:16px;height:16px;min-height:0;position:relative;flex:none;margin:0;padding:0;border:1px solid #b8c9c8;border-radius:4px;background:#fff;box-shadow:none;cursor:pointer;transition:background .12s,border-color .12s,box-shadow .12s}.multi-select-option input:hover{border-color:#5d9d96}.multi-select-option input:checked{border-color:#187d72;background:#187d72}.multi-select-option input:checked::after{content:'';position:absolute;left:4px;top:1px;width:5px;height:9px;border:solid #fff;border-width:0 1.5px 1.5px 0;transform:rotate(45deg)}.multi-select-option input:indeterminate{border-color:#187d72;background:#187d72}.multi-select-option input:indeterminate::after{content:'';position:absolute;left:3px;top:6px;width:8px;height:2px;border-radius:1px;background:#fff}.multi-select-option input:focus{box-shadow:none}.multi-select-option input:focus-visible{outline:2px solid #bde2dc;outline-offset:2px}.multi-select-empty{margin:0;padding:20px 8px;text-align:center;color:#879396;font-size:12px}
.multi-select-footer{display:flex;align-items:center;justify-content:space-between;padding-top:12px}.multi-select-footer>div{display:flex;gap:8px}.multi-select-footer button{height:30px;padding:0 12px;border-radius:5px;font-size:12px;cursor:pointer}.multi-select-clear{height:auto!important;padding:0!important;color:#64807e!important}.multi-select-clear:disabled{visibility:hidden;cursor:default}.multi-select-cancel{border:1px solid #d6e0df;background:#fff;color:#546568}.multi-select-cancel:hover{background:#f7fafa}.multi-select-apply{border:1px solid #187d72;background:#187d72;color:#fff;box-shadow:0 1px 2px #157b7030}.multi-select-apply:hover{background:#146d64}
@media(max-width:720px){.multi-select-menu{width:min(340px,calc(100vw - 28px));max-width:calc(100vw - 28px)}.multi-select-options{max-height:min(240px,38dvh)}}
</style>
