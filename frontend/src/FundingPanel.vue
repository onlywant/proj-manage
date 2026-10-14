<script setup lang="ts">
import type { Project, FundingSummary } from './types'
defineProps<{project: Project; funding: FundingSummary[]; asOf: string}>()
const amount = (v?: string) => v == null || v === '' ? '未填写' : v
</script>

<template>
  <section class="funding-panel">
    <h2>全周期经费 <small>单位：万元</small></h2>
    <p>截至 {{ asOf }} · 项目总经费：{{ amount(project.totalFunding) }} · 我司总经费：{{ amount(project.companyTotalFunding) }}</p>
    <div class="table-scroll"><table><thead><tr><th>口径</th><th>国拨</th><th>自筹</th><th>国网配套</th></tr></thead><tbody>
      <tr><th>项目总体预算</th><td>{{ amount(project.nationalFunding) }}</td><td>{{ amount(project.selfFunding) }}</td><td>—</td></tr>
      <tr><th>我司全周期预算</th><td>{{ amount(project.companyNationalFunding) }}</td><td>{{ amount(project.companySelfFunding) }}</td><td>{{ amount(project.companyMatchingFunding) }}</td></tr>
      <tr><th>我司累计执行</th><td v-for="f in funding" :key="f.source">{{ amount(f.actual) }}</td></tr>
      <tr><th>执行更新日期</th><td v-for="f in funding" :key="f.source">{{ f.updatedOn || '未更新' }}</td></tr>
      <tr><th>我司剩余预算</th><td v-for="f in funding" :key="f.source" :class="Number(f.remaining) < 0 ? 'over-budget' : ''">{{ amount(f.remaining) }}</td></tr>
      <tr><th>预算执行率</th><td v-for="f in funding" :key="f.source">{{ f.rate == null ? '不适用' : (f.rate * 100).toFixed(2) + '%' }}</td></tr>
    </tbody></table></div>
    <small>未填写表示金额未知；0 表示无该项经费。执行率以全周期预算为分母，与阶段目标达标率分开。</small>
  </section>
</template>

<style scoped>
.funding-panel { margin: 32px 0 0; padding: 18px; background: #fff; border: 1px solid #dce7e3; border-radius: 10px; }
h2 { font-size: 20px; margin: 0 0 10px; } small, p { color: #677c75; font-size: 13px; } table { width: 100%; min-width: 540px; } th, td { padding: 10px; text-align: left; } .over-budget { color: #b33131; font-weight: 700; }
</style>
