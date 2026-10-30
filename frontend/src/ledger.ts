import type { ProjectSummary } from './types'
import { normalizeDetailDate } from './detail'

export const ledgerDateFields = [
  { key: 'applicationDate', label: '申报日期', group: '申报相关' },
  { key: 'successDate', label: '申报成功日期', group: '申报相关' },
  { key: 'reportingDate', label: '申报报备时间', group: '申报相关' },
  { key: 'decisionDate', label: '申报决策时间', group: '申报相关' },
  { key: 'startDate', label: '开始时间', group: '启动建项相关' },
  { key: 'confidentialityDate', label: '签署保密协议书时间', group: '启动建项相关' },
  { key: 'establishmentDate', label: '建项时间', group: '启动建项相关' },
  { key: 'plannedMidtermDate', label: '计划中期时间', group: '中期相关' },
  { key: 'actualMidtermDate', label: '实际中期时间', group: '中期相关' },
  { key: 'plannedEndDate', label: '计划结题时间', group: '结题验收相关' },
  { key: 'actualEndDate', label: '实际结题时间', group: '结题验收相关' },
  { key: 'acceptanceDate', label: '验收时间', group: '结题验收相关' },
  { key: 'lastStatusAt', label: '最新跟进日期', group: '跟进与系统时间' },
  { key: 'createdAt', label: '创建时间', group: '跟进与系统时间' },
  { key: 'updatedAt', label: '最近修改时间', group: '跟进与系统时间' },
] as const
export type LedgerDateKey = typeof ledgerDateFields[number]['key']
export const ledgerDateOperators = [
  { key: 'range', label: '在范围内' }, { key: 'from', label: '当日及以后' },
  { key: 'to', label: '当日及以前' }, { key: 'empty', label: '未填写' }, { key: 'filled', label: '已填写' },
] as const
export interface LedgerDateCondition { field: LedgerDateKey; operator: typeof ledgerDateOperators[number]['key']; from: string; to: string }
export function dateConditionError(condition: LedgerDateCondition): string {
  if (!ledgerDateFields.some(field => field.key === condition.field)) return '请选择日期字段'
  if (!ledgerDateOperators.some(operator => operator.key === condition.operator)) return '请选择时间条件'
  if (condition.operator === 'empty' || condition.operator === 'filled') return ''
  const from = normalizeDetailDate(condition.from), to = normalizeDetailDate(condition.to)
  if (condition.operator !== 'to' && !from) return '请填写有效的开始日期（YYYY-MM-DD）'
  if (condition.operator !== 'from' && !to) return '请填写有效的结束日期（YYYY-MM-DD）'
  if (condition.operator === 'range' && from! > to!) return '开始日期不能晚于结束日期'
  return ''
}
export function normalizeDateCondition(condition: LedgerDateCondition): LedgerDateCondition {
  return { ...condition,
    from: condition.operator === 'range' || condition.operator === 'from' ? normalizeDetailDate(condition.from) || '' : '',
    to: condition.operator === 'range' || condition.operator === 'to' ? normalizeDetailDate(condition.to) || '' : '',
  }
}
export function dateConditionLabel(condition: LedgerDateCondition): string {
  const label = ledgerDateFields.find(field => field.key === condition.field)?.label || condition.field
  const normalized = normalizeDateCondition(condition)
  const value = condition.operator === 'range' ? `${normalized.from} 至 ${normalized.to}`
    : condition.operator === 'from' ? `${normalized.from} 及以后` : condition.operator === 'to' ? `${normalized.to} 及以前`
    : condition.operator === 'empty' ? '未填写' : '已填写'
  return `${label}：${value}`
}
export function ledgerDateValue(project: ProjectSummary, key: LedgerDateKey): string {
  return (project[key] || '').trim().slice(0, 10)
}

export const ledgerFields = [
  { key: 'name', label: '项目名称', width: 280 },
  { key: 'status', label: '项目状态', width: 150 },
  { key: 'type', label: '项目类型', width: 150 },
  { key: 'people', label: '部门／负责人', width: 180 },
  { key: 'progress', label: '最新跟进', width: 320 },
  { key: 'projectClassification', label: '项目分类', width: 150 },
  { key: 'supervisingUnit', label: '主管部门', width: 180 },
  { key: 'projectSource', label: '所属专项', width: 180 },
  { key: 'projectCode', label: '相关编号', width: 160 },
  { key: 'undertakingRole', label: '本单位角色', width: 140 },
  { key: 'tags', label: '标签', width: 180 },
] as const
export type LedgerKey = typeof ledgerFields[number]['key']
export type LedgerMultiSelectKey = 'status' | 'type' | 'projectClassification' | 'supervisingUnit' | 'projectSource'
export type LedgerSelectedFilters = Partial<Record<LedgerMultiSelectKey, string[]>>
export type LedgerColumnKey = LedgerKey | LedgerDateKey
export const defaultLedgerKeys: LedgerKey[] = ['name', 'status', 'type', 'people', 'progress']
export function ledgerExportTable(projects: ProjectSummary[], keys: LedgerColumnKey[]): string[][] {
  const fields = [...ledgerFields, ...ledgerDateFields]
  const columns = keys.flatMap(key => {
    switch (key) {
      case 'name': return [{ label:'项目名称', value:(p:ProjectSummary)=>p.projectName }]
      case 'status': return [{ label:'项目状态', value:(p:ProjectSummary)=>p.projectStatus || '' }]
      case 'type': return [{ label:'项目类型', value:(p:ProjectSummary)=>p.projectType || '' }]
      case 'people': return [{ label:'公司内牵头部门', value:(p:ProjectSummary)=>p.responsibleDepartment || '' }, { label:'公司内项目负责人', value:(p:ProjectSummary)=>p.projectManager || '' }]
      case 'progress': return [{ label:'最新进展', value:(p:ProjectSummary)=>p.latestProgress || '' }, { label:'跟进日期', value:(p:ProjectSummary)=>(p.lastStatusAt || '').slice(0,10) }]
      default: return [{ label:fields.find(field=>field.key===key)!.label, value:(p:ProjectSummary)=>ledgerValues(p,key).filter(Boolean).join('；') }]
    }
  })
  return [columns.map(c=>c.label),...projects.map(p=>columns.map(c=>c.value(p)))]
}
export function ledgerValues(project: ProjectSummary, key: LedgerColumnKey): string[] {
  if (ledgerDateFields.some(field => field.key === key)) return [ledgerDateValue(project, key as LedgerDateKey)]
  switch (key) {
    case 'name': return [project.projectName, project.wbs || '', project.projectCode || '']
    case 'status': return [project.projectStatus || '']
    case 'type': return [project.projectType || '', project.specificType || '']
    case 'people': return [project.responsibleDepartment || '', project.projectManager || '']
    case 'progress': return [project.latestProgress || '']
    case 'tags': return (project.tags || []).map(tag => typeof tag === 'string' ? tag : tag.name || '')
    default: return [project[key] || '']
  }
}
export function matchingProjects(projects: ProjectSummary[], keywords: Partial<Record<LedgerKey, string>>, dateConditions: LedgerDateCondition[] = [], selectedFilters: LedgerSelectedFilters = {}): ProjectSummary[] {
  if (dateConditions.some(condition => dateConditionError(condition))) return []
  const conditions = dateConditions.map(normalizeDateCondition)
  return projects.filter(project => ledgerFields.every(({ key }) => {
    const selected = selectedFilters[key as LedgerMultiSelectKey]
    if (selected?.length) return ledgerValues(project, key).some(value => selected.includes(value))
    const keyword = (keywords[key] || '').trim().toLocaleLowerCase()
    return !keyword || ledgerValues(project, key).some(value => value.toLocaleLowerCase().includes(keyword))
  }) && conditions.every(condition => {
    const value = ledgerDateValue(project, condition.field)
    if (condition.operator === 'empty') return !value
    if (condition.operator === 'filled') return !!value
    return !!value && (!condition.from || value >= condition.from) && (!condition.to || value <= condition.to)
  }))
}
export function sortedProjects(projects: ProjectSummary[], key: LedgerColumnKey, order: 'asc' | 'desc'): ProjectSummary[] {
  return [...projects].sort((a, b) => {
    const left = ledgerValues(a, key).filter(Boolean).join(' / ')
    const right = ledgerValues(b, key).filter(Boolean).join(' / ')
    if (!left || !right) return left ? -1 : right ? 1 : 0
    return left.localeCompare(right, 'zh-CN', { numeric: true }) * (order === 'asc' ? 1 : -1)
  })
}
