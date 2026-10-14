import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import ts from 'typescript'

const source = ts.transpileModule(readFileSync(new URL('./detail.ts', import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext } }).outputText
const { normalizeDetailDate } = await import(`data:text/javascript;base64,${Buffer.from(source).toString('base64')}`)
test('date entry normalizes supported formats and preserves unknown dates', () => {
  for (const value of ['2026-10-12', '2026/10/12', ' 20261012 ']) assert.equal(normalizeDetailDate(value), '2026-10-12')
  assert.equal(normalizeDetailDate('  '), '')
  assert.equal(normalizeDetailDate('20240229'), '2024-02-29')
})
test('date entry rejects invalid dates instead of rolling them into another month', () => {
  for (const value of ['20260229', '2026-02-30', '2026/13/01', '2026-04-31', '2026-00-01', '0000-01-01', '2026-1-2', '2026/10-12']) assert.equal(normalizeDetailDate(value), null)
})
