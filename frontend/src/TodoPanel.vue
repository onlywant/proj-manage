<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { api } from './api'
import type { Project, TodoItem, User } from './types'

defineProps<{ departments: string[]; managers: User[] }>()
defineEmits<{ progress: [project: Project, expandNodes: boolean]; detail: [project: Project] }>()
const filters = reactive({ projectName: '', responsibleDepartment: '', managerId: '', page: 1, pageSize: 20 })
const applied = ref({ ...filters })
const items = ref<TodoItem[]>([]), total = ref(0), loading = ref(false), error = ref(''), asOfDate = ref('')
let requestVersion = 0
async function load() {
  const current = ++requestVersion
  loading.value = true; error.value = ''
  try {
    const result = await api.todos(applied.value)
    if (current !== requestVersion) return
    items.value = result.items; total.value = result.total; asOfDate.value = result.asOfDate
    if (!items.value.length && total.value && applied.value.page > 1) {
      applied.value.page = Math.max(1, Math.ceil(total.value / applied.value.pageSize)); filters.page = applied.value.page
      await load()
    }
  } catch (e) { if (current === requestVersion) error.value = e instanceof Error ? e.message : '待办加载失败' }
  finally { if (current === requestVersion) loading.value = false }
}
function search() { filters.page = 1; applied.value = { ...filters }; load() }
function clear() { Object.assign(filters, { projectName: '', responsibleDepartment: '', managerId: '', page: 1 }); search() }
function page(delta: number) { filters.page = applied.value.page + delta; applied.value = { ...applied.value, page: filters.page }; load() }
defineExpose({ refresh: load })
onMounted(load)
</script>

<template>
  <section class="page-shell todo-workspace">
    <div class="page-heading"><h1>待办工作台</h1><span v-if="asOfDate" class="muted">{{ asOfDate }}</span></div>
    <form class="todo-filters" @submit.prevent="search">
      <label>项目名称<input v-model="filters.projectName" placeholder="搜索项目"></label>
      <label>公司内牵头部门<select v-model="filters.responsibleDepartment"><option value="">全部</option><option v-for="department in departments" :key="department">{{ department }}</option></select></label>
      <label>项目管理人员<select v-model="filters.managerId"><option value="">全部</option><option v-for="manager in managers" :key="manager.id" :value="manager.id">{{ manager.name }}</option></select></label>
      <div class="todo-filter-actions"><button class="primary" :disabled="loading">查询</button><button type="button" @click="clear">清除筛选</button></div>
    </form>
    <p v-if="error" class="form-error" role="alert">{{ error }} <button @click="load">重试</button></p>
    <div v-if="loading" class="state-panel">正在加载待办…</div>
    <div v-else-if="!error && !items.length" class="state-panel"><strong>暂无到期待办</strong><span>没有符合筛选条件的当天到期或逾期事项。</span></div>
    <template v-else-if="!error">
      <div class="todo-desktop table-scroll"><table><thead><tr><th>项目名称</th><th>部门与负责人</th><th>事项</th><th>计划日期</th><th>到期情况</th><th>操作</th></tr></thead><tbody><tr v-for="item in items" :key="item.milestone.id"><td><button class="project-link" @click="$emit('detail', item.project)">{{ item.project.projectName }}</button></td><td>{{ item.project.responsibleDepartment || '部门未设置' }}<small>{{ item.project.projectManager || '负责人未设置' }}</small></td><td>{{ item.milestone.name }}</td><td>{{ item.dueDate }}</td><td><span class="badge" :class="item.overdueDays ? 'danger' : 'warning'">{{ item.overdueDays ? '逾期 ' + item.overdueDays + ' 天' : '当天到期' }}</span></td><td><div class="todo-row-actions"><button class="primary" @click="$emit('progress', item.project, false)">更新进展</button><button @click="$emit('progress', item.project, true)">维护节点</button></div></td></tr></tbody></table></div>
      <div class="todo-mobile"><article v-for="item in items" :key="item.milestone.id"><div class="todo-mobile-heading"><button class="project-link" @click="$emit('detail', item.project)">{{ item.project.projectName }}</button><span class="badge" :class="item.overdueDays ? 'danger' : 'warning'">{{ item.overdueDays ? '逾期 ' + item.overdueDays + ' 天' : '当天到期' }}</span></div><p>{{ item.project.responsibleDepartment || '部门未设置' }} · {{ item.project.projectManager || '负责人未设置' }}</p><p><strong>{{ item.milestone.name }}</strong> · 计划 {{ item.dueDate }}</p><div class="todo-row-actions"><button class="primary" @click="$emit('progress', item.project, false)">更新进展</button><button @click="$emit('progress', item.project, true)">维护节点</button></div></article></div>
      <div class="pagination"><span>共 {{ total }} 项</span><button :disabled="applied.page <= 1" @click="page(-1)">上一页</button><span>{{ applied.page }} / {{ Math.max(1, Math.ceil(total / applied.pageSize)) }}</span><button :disabled="applied.page * applied.pageSize >= total" @click="page(1)">下一页</button></div>
    </template>
  </section>
</template>

<style scoped>
.todo-filters { display: grid; grid-template-columns: minmax(180px, 2fr) repeat(2, minmax(150px, 1fr)) auto; align-items: end; gap: 12px; padding: 16px 0; border-block: 1px solid #dce5e6; margin-bottom: 16px; }
.todo-filter-actions, .todo-row-actions { display: flex; gap: 8px; flex-wrap: wrap; }
.todo-filter-actions button, .todo-row-actions button { padding: 8px 12px; font-size: 13px; }
.todo-desktop table { min-width: 960px; }
.todo-desktop th:first-child { width: 30%; }
.project-link { color: #17675e; background: transparent; border: 0; padding: 0; text-align: left; font-weight: 600; white-space: normal; overflow-wrap: anywhere; }
.todo-mobile { display: none; }
@media (max-width: 800px) {
  .todo-filters { grid-template-columns: 1fr 1fr; }
  .todo-filters label:first-child, .todo-filter-actions { grid-column: 1 / -1; }
  .todo-desktop { display: none; }
  .todo-mobile { display: grid; gap: 0; }
  .todo-mobile article { padding: 16px 0; border-bottom: 1px solid #dce5e6; }
  .todo-mobile-heading { display: flex; align-items: flex-start; gap: 12px; justify-content: space-between; }
  .todo-mobile-heading .badge { flex-shrink: 0; }
  .todo-mobile p { font-size: 13px; color: #65777b; overflow-wrap: anywhere; }
}
</style>
