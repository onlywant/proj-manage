import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import ts from 'typescript'

const storage = new Map()
globalThis.localStorage = { getItem: key => storage.get(key) ?? null, setItem: (key, value) => storage.set(key, value), removeItem: key => storage.delete(key) }
const source = ts.transpileModule(readFileSync(new URL('./api.ts', import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2020 } }).outputText
const { api, setAccessToken, setSessionExpiredHandler } = await import(`data:text/javascript;base64,${Buffer.from(source).toString('base64')}`)
let expired = 0
setSessionExpiredHandler(() => { expired++ })
const response = status => new Response(JSON.stringify({ error: '请求失败' }), { status })

test('null response data stays null instead of becoming an envelope object', async () => {
  globalThis.fetch = async () => new Response(JSON.stringify({ data: null }))
  assert.equal(await api.planTemplates(), null)
})

test('detail exposes pending initialization and initialization submits explicit starting point and reset confirmation', async () => {
  globalThis.fetch = async () => new Response(JSON.stringify({ data: { project: { id: 'p-history', projectName: '历史项目' }, workflowInitializationRequired: true } }))
  const detail = await api.projectDetail('历史项目', '2026-10-13', '', 'p-history')
  assert.equal(detail.workflowInitializationRequired, true)
  let sent, path, method
  globalThis.fetch = async (url, init) => {
    path = url; method = init.method; sent = JSON.parse(init.body)
    return new Response(JSON.stringify({ data: { id: 1, projectId: 'p-history', initializationRequired: false, nodes: [] } }))
  }
  const input = { projectId: 'p-history', stage: 'accepted', actualDate: '', result: '已确认验收通过', evidence: '', version: 3, confirmReset: true }
  const plan = await api.initializeProjectWorkflow(input)
  assert.equal(path, '/api/project/plan')
  assert.equal(method, 'POST')
  assert.deepEqual(sent, input)
  assert.equal(plan.initializationRequired, false)
})

test('expired session clears persisted identity and notifies the app', async () => {
  setAccessToken('expired')
  storage.set('ledger-user', '{}')
  globalThis.fetch = async () => response(401)
  await assert.rejects(api.dictionaries())
  assert.equal(expired, 1)
  assert.equal(storage.has('ledger-token'), false)
  assert.equal(storage.has('ledger-user'), false)
})
test('invalid login and forbidden operations do not expire the session', async () => {
  setAccessToken('valid')
  globalThis.fetch = async () => response(401)
  await assert.rejects(api.login('user', 'wrong'))
  globalThis.fetch = async () => response(403)
  await assert.rejects(api.users())
  assert.equal(expired, 1)
  assert.equal(storage.get('ledger-token'), 'valid')
})
test('late unauthorized response cannot clear a newer login', async () => {
  let resolve
  globalThis.fetch = () => new Promise(done => { resolve = done })
  const pending = api.dictionaries()
  setAccessToken('new-session')
  resolve(response(401))
  await assert.rejects(pending)
  assert.equal(storage.get('ledger-token'), 'new-session')
  assert.equal(expired, 1)
})

test('project budgets remain decimal strings in 万元 and health fields round trip', async () => {
  let sent
  globalThis.fetch = async (_path, init) => { sent = JSON.parse(init.body); return new Response(JSON.stringify({ data: sent })) }
  const p = await api.createProject({ projectName: '预算', totalFunding: '3129.5903', companyNationalFunding: '0.123456', healthStatus: '有风险', healthReason: '交付不确定' })
  assert.equal(sent.totalFunding, '3129.5903')
  assert.equal(sent.companyNationalFunding, '0.123456')
  assert.equal(p.healthStatus, '有风险')
  assert.equal('totalFundingCents' in sent, false)
})

test('funding execution sends direct 万元 values and independent sources', async () => {
  let sent
  globalThis.fetch = async (_path, init) => { sent = JSON.parse(init.body); return new Response(JSON.stringify({ data: sent })) }
  await api.createRecord('actuals', { projectName: '预算', metricCategory: '经费', fundingSource: 'matching', actualValue: 0.123456, occurredDate: '2026-09-24' })
  assert.equal(sent.value, 0.123456)
  assert.equal(sent.fundingSource, 'matching')
})

test('progress update uses hidden identity and preserves named outcome units', async () => {
  let sent, path
  globalThis.fetch = async (url, init) => { path = url; sent = JSON.parse(init.body); return new Response(JSON.stringify({ data: {} })) }
  await api.updateProgress('p-hidden', 7, [{ id: 12, name: '中期', plannedDate: '2026-10-08', status: '未开始', version: 2 }], [{ metricCategory: '成果', outcomeCategory: '专利', outcomeName: '发明专利', unit: '件', actualValue: 0, occurredDate: '2026-10-08' }], { recordedAt: '2026-10-08T12:00:00+08:00', projectStage: '中期', riskLevel: '无风险' })
  assert.equal(new URL(path, 'http://localhost').searchParams.get('projectId'), 'p-hidden')
  assert.equal(sent.version, 7)
  assert.equal(sent.milestones[0].id, 12)
  assert.equal(sent.actuals[0].value, 0)
  assert.equal(sent.actuals[0].outcomeName, '发明专利')
  assert.equal(sent.actuals[0].unit, '件')
  assert.equal(sent.status.stage, '中期')
})

test('legacy success date metadata remains compatible with name-based requests', async () => {
  const requests = []
  globalThis.fetch = async (path, init = {}) => {
    requests.push({ path, body: init.body ? JSON.parse(init.body) : null })
    if (path === '/api/projects/export') return new Response('workbook')
    return new Response(JSON.stringify({ data: { project: { projectName: '同名', successDate: '2024' } } }))
  }
  await api.projectDetail('同名', '2026-09-24', '2024')
  await api.projectDetail('同名', '2026-09-24', '2025-06-01')
  assert.equal(new URL(requests[0].path, 'http://localhost').searchParams.get('successDate'), '2024')
  assert.equal(new URL(requests[1].path, 'http://localhost').searchParams.get('successDate'), '2025-06-01')
  const projects = [{ projectName: '同名', successDate: '2024' }, { projectName: '同名', successDate: '2025-06-01' }]
  await api.exportProjects(projects)
  assert.deepEqual(requests[2].body.projects, projects)
  await api.updateProject({ projectName: '同名', successDate: '2023', version: 1 }, '2024')
  assert.equal(new URL(requests[3].path, 'http://localhost').searchParams.get('successDate'), '2024')
  assert.equal(requests[3].body.successDate, '2023')
})
