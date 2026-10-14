<script setup lang="ts">
import { computed,ref,watch } from 'vue'
import { api } from './api'
import type {ProjectFilters,User} from './types'
import * as XLSX from 'xlsx'
const props=defineProps<{filters:ProjectFilters;asOfDate:string;managers:User[]}>()
defineEmits<{close:[]}>()
const mode=ref('counts'),date=ref(props.asOfDate),from=ref(props.asOfDate.slice(0,7)+'-01'),to=ref(props.asOfDate),groupBy=ref('department'),event=ref(''),report=ref<any>(),error=ref(''),busy=ref(false),group=ref(''),selected=ref<string[]>([])
let serial=0
const details=computed(()=>{const names=report.value?.groups.find((g:any)=>g.name===group.value)?.projectNames;return (report.value?.details||[]).filter((d:any)=>!names||names.includes(d.project.projectName))})
async function load(){const id=++serial;busy.value=true;error.value='';try{const r=await api.fullReport(props.filters,{mode:mode.value,asOfDate:date.value,from:from.value,to:to.value,groupBy:groupBy.value,event:event.value});if(id===serial){report.value=r;group.value='';selected.value=r.details.map((d:any)=>d.project.projectName)}}catch(e){if(id===serial)error.value=String(e)}finally{if(id===serial)busy.value=false}}
watch([mode,date,from,to,groupBy,event,()=>props.filters],load,{immediate:true,deep:true})
function exportReport(){if(!report.value)return;const r=report.value;const wb=XLSX.utils.book_new();const add=(name:string,rows:any[][])=>XLSX.utils.book_append_sheet(wb,XLSX.utils.aoa_to_sheet(rows),name)
 add('报告口径',[['类型',r.mode],['截至日期',r.asOfDate],['开始日期',r.from],['结束日期',r.to],['统计口径',r.basis],['筛选',JSON.stringify(r.filters)],['生成时间',r.generatedAt],['总项目数（去重）',r.total]])
 add('汇总',[['分组','数量','项目名称'],...r.groups.map((g:any)=>[g.name,g.count,g.projectNames.join('\n')])])
 const data=r.details.filter((d:any)=>selected.value.includes(d.project.projectName));add('项目明细',[['名称','部门','负责人','角色','截至状态','判定依据','标签'],...data.map((d:any)=>[d.project.projectName,d.project.responsibleDepartment,d.project.owner,d.project.role,d.project.projectStatus,d.project.stateEvidence,(d.project.tags||[]).map((t:any)=>t.category+'/'+t.name).join('；')])])
 add('期间进展',[['项目','发生时间','进展','问题风险','行动','结果','下一步'],...data.flatMap((d:any)=>d.progress.map((v:any)=>[d.project.projectName,v.recordedAt,v.currentSituation,v.riskDescription,v.actionTaken,v.actionResult,v.nextPlan]))])
 add('资金明细',[['项目','日期','类型','范围','来源','金额（万元）','说明','引用'],...data.flatMap((d:any)=>d.funding.map((v:any)=>[d.project.projectName,v.date,v.kind,v.scope,v.source,v.amount,v.description,v.reference]))])
 add('成果',[['项目','日期','类别','名称','数量','单位','证明引用'],...data.flatMap((d:any)=>d.outcomes.map((v:any)=>[d.project.projectName,v.occurredDate,v.outcomeCategory,v.outcomeName,v.value,v.unit,v.reference]))])
 add('节点',[['项目','节点','计划','实际'],...data.flatMap((d:any)=>d.nodes.map((v:any)=>[d.project.projectName,v.name,v.plannedDate,v.actualCompletionDate]))])
 add('期间事件',[['项目','事件','日期'],...data.flatMap((d:any)=>d.events.map((v:any)=>[d.project.projectName,v.name,v.date]))]);XLSX.writeFile(wb,`项目报告-${r.asOfDate}.xlsx`)
}
</script>
<template>
 <section class="report-workspace"><header><h2>统计报告</h2><button @click="$emit('close')">返回台账</button></header>
 <div class="controls"><label>报告类型<select aria-label="报告类型" v-model="mode"><option value="counts">截至数量</option><option value="events">期间事件</option><option value="progress">期间进展</option><option value="plans">期间节点计划</option></select></label><label v-if="mode==='counts'">截至日期<input v-model="date" type="date"></label><template v-else><label>起始日期<input v-model="from" type="date"></label><label>结束日期<input v-model="to" type="date"></label></template><label>统计维度<select aria-label="统计维度" v-model="groupBy"><option value="department">部门</option><option value="status">状态</option><option value="role">角色原值</option><option value="leadership">牵头 / 非牵头</option><option value="classification">分类</option><option value="type">项目类型</option><option value="supervisingUnit">主管部门</option><option value="source">专项</option><option value="owner">负责人</option><option value="manager">管理人员</option><option value="tags">标签</option><option value="department_status">部门 × 状态</option><option value="department_role">部门 × 角色</option></select></label><label v-if="mode==='events'">事件<select v-model="event"><option value="">全部</option><option>申报成功</option><option>中期</option><option>结题</option><option>验收</option><option>中止</option></select></label><button class="primary" :disabled="busy||!report" @click="exportReport">导出已选项目</button></div>
 <p v-if="error" role="alert" class="form-error">{{error}}</p><p v-if="busy">正在统计…</p>
 <template v-if="report"><p>{{report.basis}}</p><p>项目总计（去重）：{{report.total}} · 多标签分组不可直接累加。沿用台账已应用筛选。</p>
 <div class="table-scroll"><table><thead><tr><th>分组</th><th>{{mode==='events'?'事件数':'项目数'}}</th><th>操作</th></tr></thead><tbody><tr v-for="g in report.groups" :key="g.name"><td>{{g.name}}</td><td>{{g.count}}</td><td><button class="secondary" @click="group=g.name">查看项目</button></td></tr></tbody></table></div><button v-if="group" @click="group=''">清除分组下钻：{{group}}</button>
 <h3>项目明细与审阅</h3><p v-if="!details.length">此口径没有项目。</p>
 <article v-for="d in details" :key="d.project.projectName"><header><label class="selection"><input v-model="selected" type="checkbox" :value="d.project.projectName">{{d.project.projectName}}</label><span>{{d.project.projectStatus}} · {{d.project.responsibleDepartment||'部门未设置'}}</span></header><p>{{d.project.stateEvidence}}</p><p v-if="mode==='progress'&&!d.progress.length">期间未记录跟进，不代表没有进展。</p><div v-for="v in d.progress" :key="v.id"><strong>{{v.recordedAt.slice(0,10)}}</strong><p>{{v.currentSituation}}</p><p v-if="v.riskDescription">问题或风险：{{v.riskDescription}}</p><p v-if="v.actionTaken">行动：{{v.actionTaken}}</p><p v-if="v.actionResult">结果：{{v.actionResult}}</p><p v-if="v.nextPlan">下一步：{{v.nextPlan}}</p></div><p v-for="v in d.events" :key="v.name+v.date">{{v.name}}：{{v.date}}</p><p v-for="v in d.nodes" :key="v.id">{{v.name}} · 计划 {{v.plannedDate||'未填写'}} · 实际 {{v.actualCompletionDate||'未完成'}}</p><details v-if="d.funding.length||d.outcomes.length"><summary>期间资金与成果变化</summary><p v-for="v in d.funding" :key="v.id">{{v.date}} {{v.kind}} {{v.source}} {{v.amount}} 万元 · {{v.description}}</p><p v-for="v in d.outcomes" :key="v.id">{{v.occurredDate}} {{v.outcomeCategory}} / {{v.outcomeName}} {{v.value}} {{v.unit}}</p></details></article>
 </template></section>
</template>
<style scoped>
.report-workspace{padding:16px 0}header{display:flex;justify-content:space-between;align-items:center;gap:12px;flex-wrap:wrap}.controls{display:flex;gap:12px;flex-wrap:wrap;align-items:end;margin:20px 0}.controls button{padding:10px 16px}table{width:100%;min-width:500px}td,th{padding:12px;text-align:left}article{border:1px solid #dce5e6;background:white;padding:16px;margin:14px 0}article p{white-space:pre-wrap;overflow-wrap:anywhere}.selection{display:flex;flex-direction:row;align-items:center;font-size:15px}.selection input{width:auto}h2{margin:0}
</style>
