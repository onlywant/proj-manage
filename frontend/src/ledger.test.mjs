import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import ts from 'typescript'

function moduleURL(source) {
  const code = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.ESNext } }).outputText
  return `data:text/javascript;base64,${Buffer.from(code).toString('base64')}`
}
const detailURL = moduleURL(readFileSync(new URL('./detail.ts', import.meta.url), 'utf8'))
const ledgerSource = readFileSync(new URL('./ledger.ts', import.meta.url), 'utf8').replace("from './detail'", `from '${detailURL}'`)
const { matchingProjects, sortedProjects, dateConditionError, normalizeDateCondition, dateConditionLabel, ledgerValues, ledgerExportTable, defaultLedgerKeys } = await import(moduleURL(ledgerSource))

const projects = Array.from({ length: 305 }, (_, index) => ({
  projectName: `项目${index + 1}`, wbs: `WBS-${index + 1}`, projectType: index % 2 ? '科技' : '研发',
  responsibleDepartment: '研究部', projectManager: index === 304 ? 'Alice' : '张三',
  latestProgress: index === 304 ? '完成核对' : '', tags: index === 304 ? [{ name: '自定义方向' }] : [],
}))

test('column matching includes projects beyond legacy page limits and ANDs column conditions', () => {
  assert.equal(matchingProjects(projects, {}).length, 305)
  assert.deepEqual(matchingProjects(projects, { people: ' alice ', name: ' wbs-305 ', progress: '核对' }).map(p => p.projectName), ['项目305'])
  assert.equal(matchingProjects(projects, { people: 'Alice', type: '科技' }).length, 0)
})

test('combined fields match any component, tags match names, and blank keywords cancel conditions', () => {
  assert.equal(matchingProjects(projects, { people: '研究部' }).length, 305)
  assert.equal(matchingProjects(projects, { tags: '定义' }).length, 1)
  assert.equal(matchingProjects(projects, { progress: '  ' }).length, 305)
  assert.equal(matchingProjects(projects, { progress: 'Alice' }).length, 0)
})

test('multi-select filters OR values in one field, AND separate fields and match selected values exactly', () => {
  const options = [
    { projectName: '甲', projectType: '科技', specificType: '智能制造', supervisingUnit: '主管甲' },
    { projectName: '乙', projectType: '研发', specificType: '重点研发', supervisingUnit: '主管乙' },
    { projectName: '丙', projectType: '研发', specificType: '通用研发', supervisingUnit: '主管乙' },
  ]
  assert.deepEqual(
    matchingProjects(options, {}, [], { type: ['科技', '重点研发'], supervisingUnit: ['主管乙'] }).map(p => p.projectName),
    ['乙'],
  )
  assert.deepEqual(matchingProjects(options, {}, [], { type: ['科'] }), [])
})

test('sorting keeps missing values last in either direction and does not mutate source rows', () => {
  const input = [{ projectName: '项目10', projectSource: '' }, { projectName: '项目2', projectSource: 'B' }, { projectName: '项目1', projectSource: 'A' }]
  assert.deepEqual(sortedProjects(input, 'name', 'asc').map(p => p.projectName), ['项目1', '项目2', '项目10'])
  assert.deepEqual(sortedProjects(input, 'projectSource', 'desc').map(p => p.projectName), ['项目2', '项目1', '项目10'])
  assert.equal(input[0].projectName, '项目10')
})

const datedProjects = [
  { projectName: '起日', projectType: '研发', successDate: '2025-01-01', plannedEndDate: '2026-10-01', lastStatusAt: '2026-10-13T23:59:59+08:00' },
  { projectName: '止日', projectType: '科技', successDate: '2025-12-31', plannedEndDate: '2026-12-31', lastStatusAt: '2026-10-13T00:00:00+08:00' },
  { projectName: '范围外', successDate: '2026-01-01', plannedEndDate: '2027-01-01', lastStatusAt: '2026-10-14T00:00:00+08:00' },
  { projectName: '缺失', successDate: '' },
]
function condition(field, operator = 'range', from = '', to = '') { return { field, operator, from, to } }
const names = rows => rows.map(project => project.projectName)

test('date ranges include both boundaries, exclude missing dates and AND with keywords and other dates', () => {
  const range = condition('successDate', 'range', ' 20250101 ', '2025/12/31')
  assert.deepEqual(names(matchingProjects(datedProjects, {}, [range])), ['起日', '止日'])
  assert.deepEqual(names(matchingProjects(datedProjects, { type: '研发' }, [range])), ['起日'])
  assert.deepEqual(names(matchingProjects(datedProjects, {}, [range, condition('plannedEndDate', 'to', '', '2026-10-01')])), ['起日'])
  assert.deepEqual(names(matchingProjects(datedProjects, {}, [condition('successDate', 'from', '2025-12-31')])), ['止日', '范围外'])
  assert.deepEqual(names(matchingProjects(datedProjects, {}, [condition('successDate', 'from', '2025-12-31'), condition('successDate', 'to', '', '2025-12-31')])), ['止日'])
})

test('empty and filled date conditions do not require boundaries and clear stale range inputs', () => {
  assert.deepEqual(names(matchingProjects(datedProjects, {}, [condition('successDate', 'empty')])), ['缺失'])
  assert.deepEqual(names(matchingProjects(datedProjects, {}, [condition('successDate', 'filled')])), ['起日', '止日', '范围外'])
  assert.deepEqual(normalizeDateCondition(condition('successDate', 'empty', 'invalid', 'invalid')), condition('successDate', 'empty'))
  assert.equal(dateConditionLabel(condition('successDate', 'filled')), '申报成功日期：已填写')
})

test('invalid dates and incomplete or reversed ranges cannot become active filters', () => {
  for (const row of [condition('successDate'), condition('successDate', 'range', '2026-01-01'), condition('successDate', 'range', '2026-02-01', '2026-01-01'), condition('successDate', 'from', '2026-02-29'), condition('successDate', 'to', '', '2026-04-31'), condition('unknown', 'filled'), condition('successDate', 'unknown')]) {
    assert.ok(dateConditionError(row))
    assert.deepEqual(matchingProjects(datedProjects, {}, [row]), [])
  }
  assert.equal(dateConditionError(condition('successDate', 'range', '20240229', '2024/03/01')), '')
})

test('timestamp filtering and date columns use the recorded calendar date and sorting keeps blanks last', () => {
  assert.deepEqual(names(matchingProjects(datedProjects, {}, [condition('lastStatusAt', 'range', '2026-10-13', '2026-10-13')])), ['起日', '止日'])
  assert.deepEqual(ledgerValues(datedProjects[0], 'lastStatusAt'), ['2026-10-13'])
  assert.deepEqual(names(sortedProjects(datedProjects, 'successDate', 'desc')), ['范围外', '止日', '起日', '缺失'])
  assert.equal(dateConditionLabel(condition('successDate', 'range', '20250101', '2025/12/31')), '申报成功日期：2025-01-01 至 2025-12-31')
  assert.equal(matchingProjects(projects, {}, [condition('successDate', 'empty')]).length, 305)
})

test('ledger exports chosen business columns with independent department, owner and followup date',()=>{
 const p={projectName:'项目',wbs:'不应自动导出',projectCode:'不应自动导出',projectStatus:'执行中',projectType:'科技',specificType:'不应自动导出',responsibleDepartment:'研究部',projectManager:'张三',latestProgress:'核对完成',lastStatusAt:'2026-10-13T09:00:00+08:00',id:'internal',version:9}
 assert.deepEqual(ledgerExportTable([p],defaultLedgerKeys),[['项目名称','项目状态','项目类型','公司内牵头部门','公司内项目负责人','最新进展','跟进日期'],['项目','执行中','科技','研究部','张三','核对完成','2026-10-13']])
 assert.deepEqual(ledgerExportTable([p],['name','projectCode']),[['项目名称','相关编号'],['项目','不应自动导出']])
})
