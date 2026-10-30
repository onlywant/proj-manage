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
  assert.equal(await api.users(), null)
})

test('detail exposes pending initialization and initialization submits explicit starting point and reset confirmation', async () => {
  globalThis.fetch = async () => new Response(JSON.stringify({ data: { project: { projectId: 'p-history', projectName: '历史项目' }, workflowInitializationRequired: true } }))
  const detail = await api.projectDetail('p-history', '2026-10-13')
  assert.equal(detail.workflowInitializationRequired, true)
  let sent, path, method
  globalThis.fetch = async (url, init) => {
    path = url; method = init.method; sent = JSON.parse(init.body)
    return new Response(JSON.stringify({ data: { id: 1, projectId: 'p-history', initializationRequired: false, nodes: [] } }))
  }
  const input = { projectId: 'p-history', stage: 'application_success', executionChoice: '需要执行', lastCompletedCode: 'establishment', evaluationCompleted: false, applicationFailed: false, terminated: false, actualDate: '', result: '已确认建项完成', evidence: '', version: 3, confirmReset: true }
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


test('project requests send current business fields and exclude removed fields', async () => {
 let sent
 globalThis.fetch = async (_path,init) => { sent=JSON.parse(init.body);return new Response(JSON.stringify({data:sent})) }
 const p=await api.createProject({ projectName:'预算',totalFunding:'3129.5903',nationalFunding:'0.123456',healthStatus:'有风险',companyNationalFunding:'9',archived:true })
 assert.equal(sent.totalFunding,'3129.5903')
 assert.equal(p.nationalFunding,'0.123456')
 for(const key of ['healthStatus','companyNationalFunding','archived']) assert.equal(key in sent,false)
})
test('funding modules preserve decimal precision, unknown amounts and stable IDs', async () => {
 let sent,path
 globalThis.fetch = async (url,init) => {path=url;sent=JSON.parse(init.body);return new Response(JSON.stringify({data:sent.record}))}
 await api.saveModuleRecord('p-id',7,{id:'f-id',kind:'funding',topicId:'t-id',version:2,nationalBudget:'0.123456',nationalActual:'0',selfActual:''})
 assert.equal(path,'/api/project/funding?projectId=p-id')
 assert.equal(sent.version,7)
 assert.deepEqual(sent.record,{id:'f-id',kind:'funding',topicId:'t-id',version:2,nationalBudget:'0.123456',nationalActual:'0',selfActual:''})
})
test('progress requests use independent fields and preserve issue links', async () => {
 let sent,path
 globalThis.fetch=async (url,init)=>{path=url;sent=JSON.parse(init.body);return new Response(JSON.stringify({data:{}}))}
 await api.saveProgressRecord('p-hidden',{id:12,version:2,nodeId:1,issueId:3,recordedAt:'2026-10-08T12:00:00+08:00',currentSituation:'进展',actionsTaken:'行动',actionResult:'已处理'},{issueVersion:4})
 assert.equal(path,'/api/project/activity?projectId=p-hidden')
 assert.equal(sent.record.actionTaken,'行动')
 assert.equal(sent.record.issueId,3)
 assert.equal(sent.issueVersion,4)
 assert.equal('riskLevel' in sent.record,false)
})
test('detail, update and export use only stable project identity', async () => {
 const requests=[]
 globalThis.fetch=async(path,init={})=>{requests.push({path,body:init.body?JSON.parse(init.body):null});if(path==='/api/projects/export')return new Response('workbook');return new Response(JSON.stringify({data:{project:{projectId:'p-id',projectName:'项目'}}}))}
 const detail=await api.projectDetail('p-id','2026-10-13')
 assert.equal(detail.project.id,'p-id')
 await api.exportProjects(['p-id'],'2026-10-13',{history:true})
 assert.deepEqual(requests[1].body,{projectIds:['p-id'],asOfDate:'2026-10-13',history:true})
 await api.updateProject({id:'p-id',projectName:'改名',version:1})
 assert.equal(requests[2].path,'/api/project?projectId=p-id')
 assert.equal(requests[2].body.projectName,'改名')
 assert.equal(new URL(requests[0].path,'http://localhost').searchParams.has('successDate'),false)
})

test('ledger download submits selected IDs in order and uses the server filename', async () => {
 let sent, path
 const filename = '项目台账_20261029_090000.xlsx'
 globalThis.fetch = async (url, init) => {
  path = url; sent = JSON.parse(init.body)
  return new Response('ledger-workbook', { headers: { 'Content-Disposition': `attachment; filename*=UTF-8''${encodeURIComponent(filename)}` } })
 }
 const result = await api.exportLedger(['selected-b', 'selected-a'])
 assert.equal(path, '/api/projects/export')
 assert.deepEqual(sent, { projectIds: ['selected-b', 'selected-a'], ledger: true })
 assert.equal(result.filename, filename)
 assert.equal(await result.blob.text(), 'ledger-workbook')
})
