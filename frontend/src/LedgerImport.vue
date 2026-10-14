<script setup lang="ts">
import { computed, ref } from 'vue'
import { api } from './api'
const emit = defineEmits<{ imported: [] }>()
const open = ref(false), busy = ref(false), message = ref('')
const rows = ref<Awaited<ReturnType<typeof api.previewImport>>>([])
const errors = computed(() => rows.value.reduce((n, r) => n + r.errors.length, 0))
const existing = computed(() => rows.value.filter(r => r.exists).length)
const filename = ref('')
async function downloadTemplate() {
  busy.value = true; message.value = ''
  try { const blob = await api.importTemplate(), url = URL.createObjectURL(blob); const a = document.createElement('a'); a.href = url; a.download = '政府项目台账导入模板.xlsx'; document.body.appendChild(a); a.click(); a.remove(); window.setTimeout(() => URL.revokeObjectURL(url), 1000) } catch (e) { message.value = e instanceof Error ? e.message : '下载失败' } finally { busy.value = false }
}
async function preview(e: Event) {
  const file = (e.target as HTMLInputElement).files?.[0]
  if (!file) return
  filename.value = file.name; rows.value = []
  ;(e.target as HTMLInputElement).value = ''
  if (!/\.xlsx$/i.test(file.name) || file.size > 12 * 1024 * 1024) { message.value = '请选择不超过 12MB 的 .xlsx 文件'; return }
  busy.value = true; message.value = ''; rows.value = []
  try { rows.value = await api.previewImport(file) } catch (e) { message.value = e instanceof Error ? e.message : '读取失败' } finally { busy.value = false }
}
async function commit() {
  if (busy.value || !rows.value.length || errors.value || existing.value) return

  busy.value = true; message.value = ''
  try { const result = await api.commitImport(rows.value.map(r => r.project), false, rows.value.map(r => r.milestones)); message.value = `已导入 ${result.imported} 个项目`; rows.value = []; emit('imported') } catch (e) { message.value = e instanceof Error ? e.message : '导入失败' } finally { busy.value = false }
}
</script>

<template>
  <button class="secondary" @click="open = true">导入台账</button>
  <Teleport to="body"><div v-if="open" class="modal-backdrop" @mousedown.self="!busy && (open = false)">
    <section class="modal import-panel" role="dialog" aria-modal="true" aria-labelledby="import-title">
      <header><div><h2 id="import-title">表格导入台账</h2><p>上传 Excel → 检查数据 → 确认导入</p></div><button :disabled="busy" aria-label="关闭导入" @click="open = false">×</button></header>
    <div class="import-body">
      <p>金额单位：万元 · 日期：YYYY-MM-DD · 最多 5000 个项目</p>
      <button :disabled="busy" @click="downloadTemplate">下载导入模板</button>
      <input type="file" accept=".xlsx" :disabled="busy" @change="preview">
      <p v-if="filename">当前文件：{{ filename }}</p>
      <p role="status">{{ busy ? '正在处理…' : message }}</p>
      <template v-if="rows.length">
        <p>共 {{ rows.length }} 行 · {{ errors }} 个错误 · {{ existing }} 个项目已存在。警告保留原值，请核实后导入。</p>
        <p v-if="errors" class="error">请修改原表中的错误后重新上传；项目名称必须唯一，申报成功日期可空；重名或错误阻止整批写入。</p>
        <p v-if="existing" class="error">与已有项目重名，不能覆盖。请修改原表后重新预检。</p>
        <div class="preview"><table><thead><tr><th>Excel 行号</th><th>项目名称</th><th>申报成功日期</th><th>我司国拨（万元）</th><th>我司自筹（万元）</th><th>我司国网配套（万元）</th><th>中期计划</th><th>中期实际</th><th>结题计划</th><th>结题实际</th><th>验收实际</th><th>检查结果</th></tr></thead><tbody><tr v-for="r in rows" :key="r.row"><td>{{ r.row }}</td><td>{{ r.project.projectName }}</td><td>{{ r.project.successDate || '未填写' }}</td><td>{{ r.project.companyNationalFunding || '未填写' }}</td><td>{{ r.project.companySelfFunding || '未填写' }}</td><td>{{ r.project.companyMatchingFunding || '未填写' }}</td><td>{{ r.milestones.find(m => m.name === '中期')?.plannedDate || '未填写' }}</td><td>{{ r.milestones.find(m => m.name === '中期')?.actualCompletionDate || '未填写' }}</td><td>{{ r.milestones.find(m => m.name === '结题')?.plannedDate || '未填写' }}</td><td>{{ r.milestones.find(m => m.name === '结题')?.actualCompletionDate || '未填写' }}</td><td>{{ r.milestones.find(m => m.name === '验收')?.actualCompletionDate || '未填写' }}</td><td><div v-for="e in r.errors" :key="e" class="error">{{ e }}</div><div v-for="warning in r.warnings" :key="warning">{{ warning }}</div><span v-if="r.exists">系统中已存在</span><span v-if="!r.errors.length && !r.warnings.length && !r.exists">通过</span></td></tr></tbody></table></div>

      </template>
    </div>
    <footer class="modal-actions"><button :disabled="busy" @click="open = false">关闭</button><button v-if="rows.length" class="primary" :disabled="busy || errors > 0 || existing > 0" @click="commit">确认导入 {{ rows.length }} 个项目</button></footer>
  </section></div></Teleport>
</template>

<style scoped>
.import-panel { width: min(1200px, 96vw); max-height: 90vh; display: flex; flex-direction: column; overflow: hidden; }
.import-body { flex: 1; min-height: 0; overflow-y: auto; padding: 0 24px 20px; }
.preview { max-height: 42vh; overflow: auto; margin: 12px 0; }
table { width: 100%; min-width: 900px; }
td, th { padding: 10px; text-align: left; white-space: normal; }
th { position: sticky; top: 0; background: #edf5f3; }
td:nth-child(2), td:last-child { min-width: 220px; }
.error { color: #b33131; }
label { display: flex; align-items: center; gap: 8px; margin: 12px 0; }
input[type=checkbox] { width: auto; }
.import-panel > .modal-actions { flex-shrink: 0; border-top: 1px solid #dbe5e2; background: #fff; position: sticky; bottom: 0; z-index: 2; }
@media(max-width:720px) { .import-panel { width: 100%; } .import-body { padding: 0 16px 16px; } }
</style>
