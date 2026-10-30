import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import ts from 'typescript'

// Exercise the actual click handler with browser and API boundaries mocked.
const component = readFileSync(new URL('./ProjectLedger.vue', import.meta.url), 'utf8')
const script = component.match(/<script setup lang="ts">([\s\S]*?)<\/script>/)[1]
const ast = ts.createSourceFile('ProjectLedger.ts', script, ts.ScriptTarget.Latest, true)
const handler = ast.statements.find(node => ts.isFunctionDeclaration(node) && node.name?.text === 'exportLedger')
const code = ts.transpileModule(handler.getText(ast), { compilerOptions: { target: ts.ScriptTarget.ES2020 } }).outputText

function fixture(projects, download = async () => ({ blob: new Blob(['workbook']), filename: '项目台账.xlsx' })) {
  const state = { busy: { value: false }, error: { value: '' }, calls: [], downloads: [], revoked: [] }
  const link = { click() { state.downloads.push(this.download) }, remove() {} }
  const api = { async exportLedger(ids) { state.calls.push(ids); return download() } }
  const url = { createObjectURL: () => 'blob:ledger', revokeObjectURL: value => state.revoked.push(value) }
  const document = { createElement: () => link, body: { appendChild() {} } }
  const window = { setTimeout: fn => fn() }
  state.run = new Function('exportBusy', 'exportError', 'selectedRows', 'api', 'URL', 'document', 'window', `${code}; return exportLedger`)(state.busy, state.error, { value: projects }, api, url, document, window)
  return state
}

test('export requires explicitly selected projects and preserves their displayed order', async () => {
  const empty = fixture([])
  await empty.run()
  assert.equal(empty.calls.length, 0)
  assert.equal(empty.error.value, '请先勾选需要导出的项目')
  const selected = fixture([{ id: 'b' }, { id: 'a' }])
  await selected.run()
  assert.deepEqual(selected.calls, [['b', 'a']])
  assert.deepEqual(selected.downloads, ['项目台账.xlsx'])
  assert.deepEqual(selected.revoked, ['blob:ledger'])
  assert.equal(selected.busy.value, false)
})

test('export prevents duplicate clicks while downloading and resets busy after server failure', async () => {
  let reject
  const state = fixture([{ id: 'p' }], () => new Promise((_resolve, fail) => { reject = fail }))
  const pending = state.run()
  assert.equal(state.busy.value, true)
  await state.run()
  assert.equal(state.calls.length, 1)
  reject(new Error('项目已删除，请刷新后重试'))
  await pending
  assert.equal(state.error.value, '项目已删除，请刷新后重试')
  assert.equal(state.busy.value, false)
  assert.deepEqual(state.downloads, [])
})

// Compare the exporter with the actual UI definitions so legacy fields cannot
// silently return when the generic detail-export/import schema changes.
function initializer(source, name) {
  const tree = ts.createSourceFile('schema.ts', source, ts.ScriptTarget.Latest, true)
  const declaration = tree.statements.filter(ts.isVariableStatement)
    .flatMap(node => [...node.declarationList.declarations])
    .find(node => node.name.getText(tree) === name)
  assert.ok(declaration?.initializer, `missing UI definition ${name}`)
  return new Function(`return (${declaration.initializer.getText(tree)})`)()
}

function goFields(source, name) {
  const body = source.match(new RegExp(`var ${name} = \\[\\]exportField\\{([\\s\\S]*?)\\}\\r?\\n`))?.[1]
  assert.ok(body, `missing export definition ${name}`)
  return [...body.matchAll(/\{"([^"]+)", "([^"]+)"\}/g)]
    .map(([, key, label]) => ({ key, label }))
}

test('ledger basic and date columns match the current UI definitions', () => {
  const detail = readFileSync(new URL('./ProjectDetail.vue', import.meta.url), 'utf8')
  const api = readFileSync(new URL('./api.ts', import.meta.url), 'utf8')
  const dates = readFileSync(new URL('./detail.ts', import.meta.url), 'utf8')
  const ledger = readFileSync(new URL('../../backend/internal/app/ledger_export.go', import.meta.url), 'utf8')
  const exports = readFileSync(new URL('../../backend/internal/app/export.go', import.meta.url), 'utf8')
  const aliases = initializer(api, 'aliases')
  const toAPI = ({ key, label }) => ({ key: Object.keys(aliases).find(name => aliases[name] === key) || key, label })
  const groups = initializer(detail.match(/<script setup lang="ts">([\s\S]*?)<\/script>/)[1], 'groups')
  const basic = groups.flatMap(group => group.fields).map(toAPI)
  assert.match(detail, /<h3>项目标签<\/h3>/)
  basic.push({ key: 'tags', label: '项目标签' })
  assert.deepEqual(goFields(ledger, 'ledgerBasicFields'), basic)

  assert.deepEqual(goFields(exports, 'dateExportFields'), initializer(dates, 'detailDates').filter(field => !field.unsupported).map(toAPI))
})
