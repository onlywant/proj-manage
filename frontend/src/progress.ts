import type { Milestone, Project } from './types'

export function daysBetween(from: string, to: string): number {
  return Math.round((Date.parse(to) - Date.parse(from)) / 86400000)
}

export function projectPeriod(project: Project) {
  const start = Date.parse(project.plannedStartDate || '')
  const end = Date.parse(project.plannedEndDate || '')
  return Number.isFinite(start) && Number.isFinite(end) && end > start ? { start, end } : undefined
}

// Historical state changes are not available: only dated completion is reconstructable.
export function milestoneState(item: Milestone, asOf: string, today: string): string {
  if (asOf < today) {
    if (item.actualCompletionDate && item.actualCompletionDate <= asOf && item.status === '已完成') return '已完成'
    return '历史状态未知'
  }
  if (item.status === '已取消') return '已取消'
  if (item.status === '已完成' && (!item.actualCompletionDate || item.actualCompletionDate <= asOf)) return '已完成'
  if (item.plannedDate < asOf) return asOf > today ? '届时到期' : '已延期'
  return item.status === '已完成' ? '未开始' : item.status
}

export function milestoneSummary(items: Milestone[], asOf: string, today: string) {
  const active = items.filter(item => item.status !== '已取消')
  const completed = active.filter(item => milestoneState(item, asOf, today) === '已完成')
  // Partial weight configuration must not silently give other milestones zero weight.
  const weighted = active.length > 0 && active.every(item => item.weight != null && item.weight > 0)
  const weight = (item: Milestone) => weighted ? item.weight! : 1
  const total = active.reduce((sum, item) => sum + weight(item), 0)
  return {
    completed: completed.length,
    total: active.length,
    weighted,
    rate: total && asOf >= today ? completed.reduce((sum, item) => sum + weight(item), 0) / total : undefined,
    due: active.filter(item => item.plannedDate <= asOf).length,
    delayed: asOf === today ? active.filter(item => milestoneState(item, asOf, today) === '已延期') : [],
  }
}
