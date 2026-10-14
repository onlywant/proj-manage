import test from 'node:test'
import assert from 'node:assert/strict'
import { daysBetween, milestoneState, milestoneSummary, projectPeriod } from './progress.ts'

const today = '2026-09-22'
const node = (overrides = {}) => ({ id: 1, projectName: '测试项目', name: '中期检查', plannedDate: '2026-09-20', status: '未开始', sortOrder: 1, ...overrides })

test('automatically established nodes without plans are not overdue', () => {
  const missing = node({ plannedDate: '' })
  assert.equal(milestoneState(missing, today, today), '计划待补充')
  const summary = milestoneSummary([missing], today, today)
  assert.equal(summary.delayed.length, 0)
  assert.equal(summary.due, 0)
})

test('elapsed time alone does not make future nodes overdue', () => {
  const summary = milestoneSummary([node({ plannedDate: '2026-10-01' })], today, today)
  assert.equal(summary.delayed.length, 0)
  assert.equal(summary.due, 0)
  assert.equal(summary.rate, 0)
})
test('overdue, same-day, completed, and cancelled nodes are distinguished', () => {
  const summary = milestoneSummary([node(), node({ id: 2, plannedDate: today }), node({ id: 3, status: '已完成' }), node({ id: 4, status: '已取消' })], today, today)
  assert.deepEqual(summary.delayed.map(item => item.id), [1])
  assert.equal(summary.completed, 1)
  assert.equal(summary.total, 3)
  assert.equal(summary.rate, 1 / 3)
})
test('legacy weights never affect completion by node count', () => {
  const completed = node({ status: '已完成', weight: 40 })
  assert.equal(milestoneSummary([completed, node({ id: 2 })], today, today).rate, .5)
  const weighted = milestoneSummary([completed, node({ id: 2, weight: 60 })], today, today)
  assert.equal(weighted.rate, .5)
})
test('missing nodes or invalid project dates do not manufacture a percentage', () => {
  assert.equal(milestoneSummary([], today, today).rate, undefined)
  assert.equal(projectPeriod({ projectName: '空项目' }), undefined)
  assert.equal(projectPeriod({ projectName: '错误周期', plannedStartDate: today, plannedEndDate: '2026-01-01' }), undefined)
  assert.ok(projectPeriod({ projectName: '有效周期', plannedStartDate: '2026-01-01', plannedEndDate: '2026-12-31' }))
})
test('historical views do not project current status backwards', () => {
  const completed = node({ status: '已完成', actualCompletionDate: '2026-09-21' })
  assert.equal(milestoneState(completed, '2026-09-19', today), '历史状态未知')
  assert.equal(milestoneState(completed, '2026-09-21', today), '已完成')
  assert.equal(milestoneState(node({ status: '已取消' }), '2026-09-19', today), '历史状态未知')
  assert.equal(milestoneSummary([completed], '2026-09-21', today).rate, undefined)
  assert.deepEqual(milestoneSummary([node()], '2026-09-21', today).delayed, [])
})
test('future dates describe scheduled due nodes without predicting delay', () => {
  assert.equal(milestoneState(node(), '2026-10-01', today), '届时到期')
  assert.deepEqual(milestoneSummary([node()], '2026-10-01', today).delayed, [])
  assert.equal(daysBetween('2026-09-20', today), 2)
})
