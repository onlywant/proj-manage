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
  try { const blob = await api.importTemplate(), url = URL.createObjectURL(blob); const a = document.createElement('a'); a.href = url; a.download = '项目收集模板.xlsx'; document.body.appendChild(a); a.click(); a.remove(); window.setTimeout(() => URL.revokeObjectURL(url), 1000) } catch (e) { message.value = e instanceof Error ? e.message : '下载失败' } finally { busy.value = false }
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
  if (busy.value || !rows.value.length || errors.value) return

  busy.value = true; message.value = ''
  try { const result = await api.commitImport(rows.value); message.value = `已写入 ${result.imported} 条记录`; rows.value = []; emit('imported') } catch (e) { message.value = e instanceof Error ? e.message : '导入失败' } finally { busy.value = false }
}
</script>

<template>
  <button class="secondary" @click="open = true">导入台账</button>
  <Teleport to="body"><div v-if="open" class="modal-backdrop" @mousedown.self="!busy && (open = false)">
    <section class="modal import-panel" role="dialog" aria-modal="true" aria-labelledby="import-title">
      <header><div><h2 id="import-title">表格导入台账</h2><p>上传 Excel → 检查数据 → 确认导入</p></div><button :disabled="busy" aria-label="关闭导入" @click="open = false">×</button></header>
    <div class="import-body">
      <p>金额单位：万元 · 日期：YYYY-MM-DD · 最多 5000 条记录</p>
      <button :disabled="busy" @click="downloadTemplate">下载导入模板</button>
      <input type="file" accept=".xlsx" :disabled="busy" @change="preview">
      <p v-if="filename">当前文件：{{ filename }}</p>
      <p role="status">{{ busy ? '正在处理…' : message }}</p>
      <template v-if="rows.length">
        <p>共 {{ rows.length }} 条记录 · {{ errors }} 个错误 · {{ existing }} 条更新已有项目。空白字段保留原值，请核实后导入。</p>
        <p v-if="errors" class="error">请修改原表中的错误后重新上传；存在错误时整批不写入。</p>
        <div class="preview"><table><thead><tr><th>工作表</th><th>行号</th><th>项目名称</th><th>处理方式</th><th>内容</th><th>检查结果</th></tr></thead><tbody><tr v-for="r in rows" :key="r.sheet+':'+r.row"><td>{{ r.sourceSheet || r.sheet }}</td><td>{{ r.row }}</td><td>{{ r.project.projectName }}</td><td>{{ r.exists?'更新':'新增' }}</td><td>{{ Object.values(r.fields).filter(Boolean).join(' / ') }}</td><td><div v-for="e in r.errors" :key="e" class="error">{{ e }}</div><div v-for="warning in r.warnings" :key="warning">{{ warning }}</div><span v-if="!r.errors.length&&!r.warnings.length">通过</span></td></tr></tbody></table></div>
      </template>
    </div>
    <footer class="modal-actions"><button :disabled="busy" @click="open=false">关闭</button><button class="primary" :disabled="busy || !rows.length || !!errors" @click="commit">确认导入</button></footer>
    </section>
  </div></Teleport>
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
