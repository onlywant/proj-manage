import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import ts from 'typescript'
const source = ts.transpileModule(readFileSync(new URL('./timeline.ts', import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext } }).outputText
const { orderTimelineNodes, timelineConnectionStates } = await import(`data:text/javascript;base64,${Buffer.from(source).toString('base64')}`)
const main = (id, code, date = '') => ({ id, standardCode: code, sortOrder: id, plannedEndDate: date })
const followup = (id, date) => ({ id, followupId: id, standardCode: `followup_${id}`, sortOrder: 1000000000 + id, plannedEndDate: date })

test('dated followups interleave within execution while preserving all main nodes and their order', () => {
  const nodes = [main(1, 'reporting'), main(2, 'establishment'), main(3, 'midterm', '2026-06-01'), main(4, 'closing', '2026-12-01'), main(5, 'acceptance'), main(6, 'evaluation'), followup(11, '2026-09-01'), followup(10, '2026-03-01'), followup(12, '2026-12-01')]
  assert.deepEqual(orderTimelineNodes(nodes).map(n => n.id), [1, 2, 10, 3, 11, 12, 4, 5, 6])
  assert.deepEqual(nodes.slice(-3).map(n => n.id), [11, 10, 12])
})
test('missing main dates still show every followup after establishment and before closing', () => {
  const nodes = [main(1, 'establishment'), main(2, 'midterm'), main(3, 'closing'), main(4, 'acceptance'), followup(10, '2026-03-01'), followup(11, '2026-09-01')]
  assert.deepEqual(orderTimelineNodes(nodes).map(n => n.id), [1, 10, 11, 2, 3, 4])
  nodes[1].plannedEndDate = '2026-06-01'
  assert.deepEqual(orderTimelineNodes(nodes).map(n => n.id), [1, 10, 2, 11, 3, 4])
})
test('actual dates override plans and acceptance-only histories never append followups after evaluation', () => {
  const nodes = [main(1, 'establishment'), { ...main(2, 'midterm', '2026-03-01'), actualEndDate: '2026-09-01' }, main(3, 'acceptance'), followup(10, '2026-06-01')]
  assert.deepEqual(orderTimelineNodes(nodes).map(n => n.id), [1, 10, 2, 3])
  assert.deepEqual(orderTimelineNodes([main(1, 'acceptance'), main(2, 'evaluation'), followup(10, '2026-06-01')]).map(n => n.id), [10, 1, 2])
})

test('pending periodic followups do not interrupt the completed main route', () => {
  const nodes = [
    { ...main(1, 'establishment'), status: '已完成' },
    { ...followup(10, '2026-03-01'), status: '未开始' },
    { ...followup(11, '2026-06-01'), status: '进行中' },
    { ...main(2, 'midterm'), status: '进行中' },
    { ...followup(12, '2026-09-01'), status: '已完成' },
    { ...main(3, 'closing'), status: '未开始' },
  ]
  assert.deepEqual(timelineConnectionStates(nodes), [true, true, true, false, false])
})

test('completed or cancelled periodic followups do not advance an unfinished main route', () => {
  const nodes = [
    { ...followup(10, '2026-03-01'), status: '已完成' },
    { ...main(1, 'establishment'), status: '进行中' },
    { ...followup(11, '2026-06-01'), status: '已取消' },
    { ...main(2, 'midterm'), status: '未开始' },
  ]
  assert.deepEqual(timelineConnectionStates(nodes), [false, false, false])
})
