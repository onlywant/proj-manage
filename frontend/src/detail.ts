import type { ModuleRecord, Project } from './types'

// Sum decimal amounts in millionths to preserve all six supported decimal places.
export function sumTopicUsage(records: (ModuleRecord | undefined)[], key: 'nationalActual' | 'selfActual' | 'matchingActual'): string {
  if (!records.length || records.some(record => !record || record[key] === '' || record[key] == null)) return ''
  const total = records.reduce((sum, record) => {
    const [whole, fraction = ''] = record![key].split('.')
    return sum + BigInt(whole) * 1000000n + BigInt(fraction.padEnd(6, '0'))
  }, 0n)
  const fraction = (total % 1000000n).toString().padStart(6, '0').replace(/0+$/, '')
  return (total / 1000000n).toString() + (fraction ? '.' + fraction : '')
}

export const detailDates: { key: keyof Project | 'extendedEndDate'; label: string; planned?: boolean; unsupported?: boolean }[] = [
  { key: 'applicationDate', label: '申报日期' },
  { key: 'successDate', label: '申报成功日期' },
  { key: 'reportingDate', label: '申报报备时间' },
  { key: 'decisionDate', label: '申报决策时间' },
  { key: 'startDate', label: '开始时间' },
  { key: 'confidentialityDate', label: '签署保密协议书时间' },
  { key: 'establishmentDate', label: '建项时间' },
  { key: 'plannedMidtermDate', label: '计划中期时间', planned: true },
  { key: 'actualMidtermDate', label: '实际中期时间' },
  { key: 'plannedEndDate', label: '计划结题时间', planned: true },
  { key: 'extendedEndDate', label: '延期结题时间', planned: true, unsupported: true },
  { key: 'actualEndDate', label: '实际结题时间' },
  { key: 'acceptanceDate', label: '验收时间' },
]

export function normalizeDetailDate(input: string): string | null {
  const value = input.trim()
  if (!value) return ''
  const match = /^(\d{4})(?:-(\d{2})-(\d{2})|\/(\d{2})\/(\d{2})|(\d{2})(\d{2}))$/.exec(value)
  if (!match) return null
  const year = Number(match[1]), month = Number(match[2] || match[4] || match[6]), day = Number(match[3] || match[5] || match[7])
  const date = new Date(0)
  date.setUTCFullYear(year, month - 1, day)
  if (year < 1 || date.getUTCFullYear() !== year || date.getUTCMonth() !== month - 1 || date.getUTCDate() !== day) return null
  return `${match[1]}-${String(month).padStart(2, '0')}-${String(day).padStart(2, '0')}`
}
