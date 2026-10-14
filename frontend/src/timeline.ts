import type { PlanNode } from './types'

// Followups run independently; they cannot advance or interrupt the main route.
export function timelineConnectionStates(nodes: PlanNode[]): boolean[] {
  let done = false
  return nodes.slice(0, -1).map(node => {
    if (!node.followupId) done = ['已完成', '已取消', '已跳过'].includes(node.status)
    return done
  })
}

// Main nodes retain their serial order. Missing dates do not prevent followups.
export function orderTimelineNodes(nodes: PlanNode[]): PlanNode[] {
  const main = nodes.filter(n => !n.followupId).sort((a, b) => a.sortOrder - b.sortOrder || a.id - b.id)
  const followups = nodes.filter(n => n.followupId).sort((a, b) => a.plannedEndDate.localeCompare(b.plannedEndDate) || a.id - b.id)
  const establishment = main.findIndex(n => n.standardCode === 'establishment')
  const closing = main.findIndex(n => n.standardCode === 'closing')
  const acceptance = main.findIndex(n => n.standardCode === 'acceptance')
  const executionStart = main.findIndex(n => ['confidentiality', 'midterm', 'closing', 'acceptance'].includes(n.standardCode || ''))
  const first = establishment >= 0 ? establishment + 1 : Math.max(0, executionStart)
  const last = closing >= 0 ? closing : acceptance >= 0 ? acceptance : main.length
  const groups = new Map<number, PlanNode[]>()
  for (const f of followups) {
    let slot = Math.min(first, last)
    for (let i = slot; i < last; i++) {
      const n = main[i]!
      const date = n.actualEndDate || n.plannedEndDate || n.actualStartDate
      if (!date) continue
      if (date > f.plannedEndDate) break
      slot = i + 1
    }
    const group = groups.get(slot) || []
    group.push(f); groups.set(slot, group)
  }
  const result: PlanNode[] = []
  for (let i = 0; i <= main.length; i++) {
    result.push(...(groups.get(i) || []))
    if (i < main.length) result.push(main[i]!)
  }
  return result
}
