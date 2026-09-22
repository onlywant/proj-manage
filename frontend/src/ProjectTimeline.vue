<script setup lang="ts">
import { computed } from 'vue'
import type { Milestone, Project } from './types'
import { daysBetween, milestoneState, milestoneSummary, projectPeriod } from './progress'

const props = defineProps<{ project: Project; milestones: Milestone[]; asOf: string; today: string }>()
defineEmits<{ edit: [milestone: Milestone]; manage: [] }>()
const period = computed(() => projectPeriod(props.project))
const summary = computed(() => milestoneSummary(props.milestones, props.asOf, props.today))
const position = (date: string) => period.value ? Math.max(0, Math.min(100, (Date.parse(date) - period.value.start) / (period.value.end - period.value.start) * 100)) : 0
const outside = (date: string) => !period.value ? '' : Date.parse(date) < period.value.start ? '计划开始前' : Date.parse(date) > period.value.end ? '计划结束后' : ''
const state = (item: Milestone) => milestoneState(item, props.asOf, props.today)
const tone = (item: Milestone) => ({ 已完成: 'done', 进行中: 'active', 已延期: 'late', 已取消: 'cancelled' }[state(item)] || 'pending')
const nodes = computed(() => {
  const lanes: number[] = []
  return [...props.milestones].sort((a, b) => a.plannedDate.localeCompare(b.plannedDate) || a.sortOrder - b.sortOrder).map(item => {
    const x = position(item.plannedDate)
    let lane = lanes.findIndex(previous => x - previous >= 25)
    if (lane < 0) lane = lanes.length
    lanes[lane] = x
    return { item, x, lane }
  })
})
const height = computed(() => 100 + Math.max(1, ...nodes.value.map(node => node.lane + 1)) * 122)
const cycleText = computed(() => {
  if (!period.value) return '项目周期未完善，请设置有效的计划开始和结束日期。'
  if (props.asOf < props.project.plannedStartDate!) return `距计划开始 ${daysBetween(props.asOf, props.project.plannedStartDate!)} 天`
  if (props.asOf > props.project.plannedEndDate!) return `已超出计划结束日期 ${daysBetween(props.project.plannedEndDate!, props.asOf)} 天`
  return `距计划结束 ${daysBetween(props.asOf, props.project.plannedEndDate!)} 天`
})
</script>

<template>
  <section class="cycle-panel" aria-label="项目整体进度">
    <div class="cycle-heading">
      <div><p class="eyebrow">项目全周期</p><h2>整体进度</h2><p>{{ cycleText }}</p></div>
      <button class="text-action" @click="$emit('manage')">管理计划与节点 →</button>
    </div>
    <div class="cycle-summary">
      <strong>{{ asOf < today ? '可确认完成' : '已完成' }} {{ summary.completed }} / {{ summary.total }} 个有效里程碑</strong>
      <span v-if="summary.rate != null">{{ summary.weighted ? '按权重完成' : '按节点数完成' }} {{ (summary.rate * 100).toFixed(0) }}%</span>
      <span>截至统计日期计划到期 {{ summary.due }} 个</span>
    </div>
    <template v-if="period">
      <div class="cycle-dates"><span>开始 {{ project.plannedStartDate }}</span><span>结束 {{ project.plannedEndDate }}</span></div>
      <div class="cycle-scroll" tabindex="0" aria-label="项目时间轴，可横向滚动，选择节点可更新状态">
        <div class="cycle-canvas" :style="{ height: `${height}px` }">
          <div class="cycle-axis"><span :style="{ width: `${position(asOf)}%` }"></span></div>
          <div class="cycle-now" :style="{ left: `${position(asOf)}%` }"><span>{{ asOf === today ? '今天' : '统计日期' }} {{ asOf }} {{ outside(asOf) }}</span><i></i></div>
          <div v-for="node in nodes" :key="node.item.id" class="cycle-node" :class="tone(node.item)" :style="{ left: `${node.x}%` }">
            <i class="cycle-dot"></i><i class="cycle-stem" :style="{ height: `${24 + node.lane * 122}px` }"></i>
            <button :style="{ top: `${76 + node.lane * 122}px` }" :aria-label="`${node.item.name}，${state(node.item)}，计划 ${node.item.plannedDate}，点击更新`" @click="$emit('edit', node.item)">
              <strong :title="node.item.name">{{ node.item.name }}</strong><span>{{ node.item.plannedDate }} <b>{{ state(node.item) }}</b></span><small v-if="outside(node.item.plannedDate)">{{ outside(node.item.plannedDate) }}</small><small v-else-if="node.item.actualCompletionDate && state(node.item) === '已完成'">实际完成 {{ node.item.actualCompletionDate }}</small>
            </button>
          </div>
        </div>
      </div>
      <p class="cycle-help">横轴表示时间经过；节点状态表示工作完成情况。点击节点可更新，取消节点不计入完成比例。</p>
    </template>
    <p v-if="!milestones.length" class="inline-empty">尚未设置里程碑，添加关键节点后即可查看工作进展。</p>
    <p v-if="asOf < today" class="cycle-help">历史视图仅能确认有实际完成日期的节点；节点变更历史不完整，暂不计算历史完成率或延期结论。</p>
    <p v-if="asOf > today" class="cycle-help">未来视图展示计划到期情况和已登记的完成记录，不代表未来实际进展。</p>
  </section>
</template>

<style scoped>
.cycle-panel{padding:24px;background:#fff;border:1px solid #dce5e6;margin-bottom:20px}.cycle-heading{display:flex;justify-content:space-between;gap:16px;align-items:start}.cycle-heading h2{margin:0;font-size:22px}.cycle-heading p:not(.eyebrow){color:#65777b;margin:8px 0 0}.cycle-summary{display:flex;flex-wrap:wrap;gap:12px 24px;margin:20px 0;color:#64777a}.cycle-summary strong{color:#176e65}.cycle-dates{display:flex;justify-content:space-between;gap:16px;color:#64777a;font-size:12px}.cycle-scroll{overflow-x:auto;padding:0 100px;scrollbar-width:thin}.cycle-canvas{position:relative;min-width:680px}.cycle-axis{position:absolute;top:48px;width:100%;height:6px;background:#e5ecec}.cycle-axis>span{display:block;height:100%;background:#81bdb5}.cycle-now{position:absolute;top:8px;z-index:2}.cycle-now span{position:absolute;transform:translateX(-50%);white-space:nowrap;font-size:11px;color:#176e65;background:#edf7f5;padding:4px 7px}.cycle-now i{position:absolute;top:28px;height:20px;border-left:2px solid #176e65}.cycle-node{position:absolute;top:0;color:#75868a}.cycle-dot{position:absolute;top:43px;left:-8px;width:16px;height:16px;border:3px solid #fff;border-radius:50%;background:currentColor;box-shadow:0 0 0 1px currentColor;z-index:1}.cycle-stem{position:absolute;top:54px;border-left:1px solid currentColor;opacity:.4}.cycle-node button{position:absolute;left:-82px;width:164px;text-align:left;padding:10px;background:#f8fafa;border:1px solid #e2eaea;border-top:3px solid currentColor;border-radius:4px;color:inherit}.cycle-node button:hover{background:#eef6f4}.cycle-node strong{display:-webkit-box;-webkit-line-clamp:2;-webkit-box-orient:vertical;overflow:hidden;line-height:19px;overflow-wrap:anywhere;color:#233d41}.cycle-node span,.cycle-node small{display:block;margin-top:5px;font-size:11px;line-height:16px}.cycle-node b{font-weight:600}.cycle-node.done{color:#287747}.cycle-node.active{color:#276b91}.cycle-node.late{color:#a93b35}.cycle-node.cancelled{color:#7c898d}.cycle-node.cancelled strong{text-decoration:line-through}.cycle-help{color:#718185;font-size:12px;line-height:1.7;margin:8px 0 0}button:focus-visible,.cycle-scroll:focus-visible{outline:2px solid #167c72;outline-offset:4px}@media(max-width:600px){.cycle-panel{padding:16px}.cycle-heading{flex-direction:column}.cycle-summary{gap:8px;font-size:12px;flex-direction:column}.cycle-dates{font-size:11px}}
</style>
