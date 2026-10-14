<script setup lang="ts">
import type { PlanNode, ProgressRecord, ProjectIssue } from './types'
defineProps<{ records: ProgressRecord[]; nodes: PlanNode[]; issues: ProjectIssue[]; hideNode?: boolean }>()
defineEmits<{ edit: [record: ProgressRecord]; issue: [issue: ProjectIssue]; node: [id: number] }>()
</script>

<template>
  <p v-if="!records.length" class="history-empty">还没有推进记录，记录一次进展，让过程和结果留在这里。</p>
  <ol v-else class="progress-history">
    <li v-for="record in records" :key="record.id">
      <div class="record-date"><time>{{ record.recordedAt.slice(0, 10) }}</time><span class="record-point" /></div>
      <article>
        <header><div class="record-links"><button v-if="!hideNode && record.nodeId && nodes.some(n => n.id === record.nodeId)" @click="$emit('node', record.nodeId)">{{ nodes.find(n => n.id === record.nodeId)?.name }}</button><template v-for="issue in issues.filter(i => i.id === record.issueId)" :key="issue.id"><button class="issue-link" @click="$emit('issue', issue)">{{ issue.status === '已解决' ? '✓' : '!' }} {{ issue.description }}</button></template></div><button class="edit-record" @click="$emit('edit', record)">编辑</button></header>
        <p class="record-situation">{{ record.currentSituation }}</p>
        <dl><div v-if="record.actionsTaken"><dt>管理手段</dt><dd>{{ record.actionsTaken }}</dd></div><div v-if="record.actionResult"><dt>管理结果</dt><dd>{{ record.actionResult }}</dd></div><div v-if="record.nextPlan"><dt>下一步计划</dt><dd>{{ record.nextPlan }}</dd></div><div v-if="record.riskDescription"><dt>原记录风险说明</dt><dd>{{ record.riskDescription }}</dd></div></dl>
        <small v-if="record.updatedBy">维护人 {{ record.updatedBy }}<template v-if="record.updatedAt"> · {{ record.updatedAt.slice(0, 16).replace('T', ' ') }}</template></small>
      </article>
    </li>
  </ol>
</template>

<style scoped>
.progress-history{list-style:none;padding:0;margin:0}.progress-history>li{display:grid;grid-template-columns:110px minmax(0,1fr);gap:16px;position:relative;padding:0 0 24px}.record-date{display:flex;gap:14px;justify-content:space-between;align-items:flex-start;padding-top:17px;color:#77818c;font-size:13px;font-variant-numeric:tabular-nums}.record-point{width:9px;height:9px;flex:none;margin-top:3px;border-radius:50%;background:#8ba0b7;box-shadow:0 0 0 4px #edf1f5;z-index:1}.progress-history>li:not(:last-child):before{content:'';position:absolute;left:105px;top:27px;bottom:-20px;width:1px;background:#dfe4ea}.progress-history article{min-width:0;padding:16px 20px;background:#f8f9fa;border:1px solid #e4e8ec;border-radius:12px}.progress-history header{display:flex;justify-content:space-between;gap:12px;align-items:flex-start}.record-links{display:flex;gap:8px;flex-wrap:wrap;min-width:0}.record-links button{border:0;border-radius:5px;background:#e9edf1;color:#566679;padding:4px 7px;font:inherit;font-size:12px;text-align:left;overflow-wrap:anywhere;cursor:pointer}.record-links .issue-link{background:#fff0df;color:#a57533}.edit-record{background:none;border:0;color:#627489;font-size:13px;white-space:nowrap;cursor:pointer}.record-situation{margin:9px 0 0;white-space:pre-wrap;overflow-wrap:anywhere;line-height:1.8;color:#283749;font-size:15px}.progress-history dl{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:16px;margin:14px 0 0}.progress-history dt{font-size:12px;color:#8a9199}.progress-history dd{margin:5px 0 0;color:#525d69;font-size:14px;line-height:1.8;white-space:pre-wrap;overflow-wrap:anywhere}.progress-history small{display:block;color:#9198a0;font-size:12px;margin-top:12px}.history-empty{color:#8b9299;padding:18px 0;font-size:14px;line-height:1.8}@media(max-width:640px){.progress-history>li{grid-template-columns:1fr;gap:8px}.record-date{justify-content:flex-start;padding-top:0}.record-point{display:none}.progress-history>li:not(:last-child):before{display:none}.progress-history article{padding:14px}.progress-history dl{grid-template-columns:1fr}}
.progress-history>li{padding-bottom:18px;gap:14px}.record-date{font-size:13px;color:#778392;padding-top:15px}.progress-history article{padding:14px 17px;background:#f8fafc;border-color:#e1e6ed;border-radius:8px}.record-point{background:#8ea8c9;box-shadow:0 0 0 4px #edf2f8}.record-situation{font-size:15px;color:#263344;line-height:1.7;margin-top:7px}.record-links button{font-size:13px;background:#e8eff8;color:#446b99}.edit-record{font-size:14px;color:#446b99}.progress-history dl{gap:14px;margin-top:11px}.progress-history dt{font-size:13px;color:#778392}.progress-history dd{font-size:14px;color:#45556d;line-height:1.7}.progress-history small{font-size:12px;color:#778392;margin-top:10px}.history-empty{font-size:14px;color:#778392;padding:14px 0}
</style>
