import type { Project } from './types'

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
