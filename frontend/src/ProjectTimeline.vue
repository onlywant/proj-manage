<script setup lang="ts">
import type {Milestone,Project} from './types'
defineProps<{project:Project;milestones:Milestone[];asOf:string;today:string}>()
defineEmits<{edit:[milestone:Milestone];manage:[]}>()
const phases=[{key:'reportingDate',name:'申报报备'},{key:'decisionDate',name:'申报决策'},{key:'startDate',name:'启动'},{key:'confidentialityDate',name:'签署保密协议书'},{key:'establishmentDate',name:'建项'}] as const
</script>
<template><section class="node-panel"><header><h2>节点日期</h2><button class="secondary" @click="$emit('manage')">维护节点</button></header><ol><li v-for="phase in phases" :key="phase.key"><strong>{{phase.name}}</strong><span>实际 {{project[phase.key]||'未填写'}}</span></li><li v-for="m in milestones" :key="m.id"><strong>{{m.name}}</strong><span v-if="m.name!=='验收'">计划 {{m.plannedDate||'未填写'}}</span><span>实际 {{m.actualCompletionDate||'未完成'}}</span><span v-if="m.actualCompletionDate && m.actualCompletionDate<=asOf && m.actualCompletionDate<=today" class="done">已完成</span><button @click="$emit('edit',m)">维护</button></li></ol><p>实际日期为阶段证据；计划到期不代表完成。前序日期缺失不自动补齐。</p></section></template>
<style scoped>.node-panel{padding:20px;border:1px solid #dce5e6;background:#fff;margin:20px 0}header{display:flex;justify-content:space-between;align-items:center}h2{font-size:18px;margin:0}ol{padding:0;list-style:none}li{padding:12px 0;border-bottom:1px solid #e8ecec;display:flex;gap:16px;align-items:center;flex-wrap:wrap}li strong{min-width:130px}.done{color:#167c72}p{color:#6d7c7b;font-size:12px}</style>
