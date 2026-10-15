<script setup lang="ts">
import { nextTick, onMounted, onUnmounted, reactive, ref } from 'vue'
import { api, ApiError, setAccessToken, setSessionExpiredHandler } from './api'
import ProjectLedger from './ProjectLedger.vue'
import ProjectDetailWorkspace from './ProjectDetail.vue'
import LedgerImport from './LedgerImport.vue'
import type { DictionaryData, Project, ProjectDetail, ProjectSummary, User } from './types'
function restoredUser(): User | null { try { return JSON.parse(localStorage.getItem('ledger-user') || 'null') } catch { return null } }
const user=ref<User|null>(restoredUser()), loginForm=reactive({username:'',password:''})
const projects=ref<ProjectSummary[]>([]),detail=ref<ProjectDetail|null>(null),detailWorkspace=ref<InstanceType<typeof ProjectDetailWorkspace>>()
const dictionaries=ref<DictionaryData>({}),loading=ref(false),saving=ref(false),pageError=ref(''),authError=ref(''),notice=ref('')
const today=new Intl.DateTimeFormat('en-CA',{timeZone:'Asia/Shanghai',year:'numeric',month:'2-digit',day:'2-digit'}).format(new Date())
const systemConfigOpen=ref(false),managedUsers=ref<User[]>([]),configDraft=reactive({projectStatuses:'',outcomeCategories:''}),importRoles=ref<string[]>(['admin'])
const createOpen=ref(false),projectDraft=reactive<Partial<Project>>({projectName:''}),passwordOpen=ref(false),passwordForm=reactive({currentPassword:'',newPassword:'',confirmPassword:''})
const userEditorOpen=ref(false),userEditorTarget=ref<User|null>(null),userDraft=reactive({username:'',name:'',role:'user' as User['role'],status:'启用' as User['status'],password:''})
const accountMenuOpen=ref(false),profileOpen=ref(false),configSection=ref<'users'|'dictionaries'|'data'>('users')
const clearProjectsOpen=ref(false),clearProjectsBusy=ref(false),clearConfirmation=ref(''),clearProjectCount=ref(0),clearError=ref('')
const clearPhrase='清空全部项目数据'
const clearConfirmationInput=ref<HTMLInputElement>()
function openPassword(){accountMenuOpen.value=false;Object.assign(passwordForm,{currentPassword:'',newPassword:'',confirmPassword:''});passwordOpen.value=true}
let requestSerial=0,routeSerial=0
function errorText(e:unknown){return e instanceof Error?e.message:'操作失败'}
function flash(s:string){notice.value=s;window.setTimeout(()=>{if(notice.value===s)notice.value=''},3000)}
function leave(){return !detailWorkspace.value || detailWorkspace.value.allowLeave()}
function logout(){accountMenuOpen.value=false;profileOpen.value=false;requestSerial++;routeSerial++;setAccessToken('');localStorage.removeItem('ledger-user');user.value=null;detail.value=null;projects.value=[];systemConfigOpen.value=false;createOpen.value=false;passwordOpen.value=false;userEditorOpen.value=false;clearProjectsOpen.value=false;clearConfirmation.value='';clearError.value='';loginForm.password='';sessionStorage.removeItem('ledger-view-v4')}
setSessionExpiredHandler(()=>{logout();authError.value='登录已失效，请重新登录'})
async function login(){if(loading.value)return;loading.value=true;authError.value='';try{const x=await api.login(loginForm.username.trim(),loginForm.password);setAccessToken(x.token);user.value=x.user;localStorage.setItem('ledger-user',JSON.stringify(x.user));loginForm.password='';await boot()}catch(e){authError.value=errorText(e)}finally{loading.value=false}}
async function boot(){try{dictionaries.value=await api.dictionaries();await loadProjects();await applyRoute()}catch(e){pageError.value=errorText(e)}}
async function loadProjects(){const serial=++requestSerial;loading.value=true;pageError.value='';try{const first=await api.projects({page:1,pageSize:200,sortOrder:'asc'});const all=[...first.items];let page=1;while(all.length<first.total){const x=await api.projects({page:++page,pageSize:200,sortOrder:'asc'});if(serial!==requestSerial)return;if(!x.items.length)throw Error('台账加载不完整，请重试');all.push(...x.items)}if(serial===requestSerial)projects.value=Array.from(new Map(all.map(p=>[p.id!,p])).values())}catch(e){if(serial===requestSerial){pageError.value=errorText(e);projects.value=[]}}finally{if(serial===requestSerial)loading.value=false}}
async function applyRoute(){if(!user.value)return;const serial=++routeSerial;const [route,query='']=location.hash.slice(1).split('?');if(route==='/projects'){const id=new URLSearchParams(query).get('id');if(!id){location.hash='/ledger';return};loading.value=true;pageError.value='';try{const x=await api.projectDetail(id,today);if(serial===routeSerial){detail.value=x;systemConfigOpen.value=false}}catch(e){if(serial===routeSerial){pageError.value=errorText(e);detail.value=null}}finally{if(serial===routeSerial)loading.value=false}}else if(route==='/system'&&user.value.role==='admin'){detail.value=null;await openSystem(false)}else{detail.value=null;systemConfigOpen.value=false}}
function openProject(p:ProjectSummary){if(!leave())return;location.hash='/projects?'+new URLSearchParams({id:p.id!})}
function goLedger(){if(!leave())return;detailWorkspace.value?.discard();detail.value=null;systemConfigOpen.value=false;location.hash='/ledger'}
async function detailChanged(){if(!detail.value)return;const id=detail.value.project.id!;try{detail.value=await api.projectDetail(id,today);await loadProjects()}catch(e){pageError.value=errorText(e)}}
function createProject(){if(!leave())return;Object.keys(projectDraft).forEach(k=>delete (projectDraft as Record<string,unknown>)[k]);Object.assign(projectDraft,{projectName:'',projectStatus:dictionaries.value.projectStatuses?.[0] || '申报中'});createOpen.value=true;pageError.value=''}
async function saveProject(){saving.value=true;pageError.value='';try{const p=await api.createProject(projectDraft);createOpen.value=false;await loadProjects();openProject(p)}catch(e){pageError.value=errorText(e)}finally{saving.value=false}}
async function openSystem(navigate=true){accountMenuOpen.value=false;if(!leave()||user.value?.role!=='admin')return;detailWorkspace.value?.discard();detail.value=null;systemConfigOpen.value=true;if(navigate){location.hash='/system';return};loading.value=true;pageError.value='';try{const [users,config]=await Promise.all([api.users(),api.config()]);managedUsers.value=users;configDraft.projectStatuses=(config.projectStatuses || []).join('\n');configDraft.outcomeCategories=(config.outcomeCategories || []).join('\n');importRoles.value=config.importRoles || []}catch(e){pageError.value=errorText(e)}finally{loading.value=false}}
async function openClearProjects(){
  if(user.value?.role!=='admin'||loading.value||clearProjectsBusy.value)return
  await loadProjects()
  if(pageError.value||user.value?.role!=='admin')return
  clearProjectCount.value=projects.value.length;clearConfirmation.value='';clearError.value='';clearProjectsOpen.value=true
  await nextTick();clearConfirmationInput.value?.focus()
}
function closeClearProjects(){if(!clearProjectsBusy.value)clearProjectsOpen.value=false}
async function clearAllProjects(){
  if(user.value?.role!=='admin'||clearProjectsBusy.value||clearConfirmation.value!==clearPhrase)return
  clearProjectsBusy.value=true;clearError.value=''
  try{
    const result=await api.clearProjects(clearConfirmation.value,clearProjectCount.value)
    requestSerial++;routeSerial++;projects.value=[];detail.value=null;clearProjectsOpen.value=false;clearConfirmation.value=''
    goLedger();flash('已清空 '+result.deleted+' 个项目及关联数据')
    await loadProjects()
  }catch(e){clearError.value=errorText(e);if(e instanceof ApiError&&e.status===409)clearConfirmation.value=''}finally{clearProjectsBusy.value=false}
}
async function saveConfig(){saving.value=true;try{const split=(v:string)=>[...new Set(v.split(/[\n,，]/).map(v=>v.trim()).filter(Boolean))];dictionaries.value=await api.updateConfig({projectStatuses:split(configDraft.projectStatuses),outcomeCategories:split(configDraft.outcomeCategories),importRoles:importRoles.value,deletePolicy:'cascade'});flash('配置已保存')}catch(e){pageError.value=errorText(e)}finally{saving.value=false}}
function editUser(target?:User){userEditorTarget.value=target || null;Object.assign(userDraft,{username:'',name:'',role:'user',status:'启用',password:''});userEditorOpen.value=true}
async function saveUser(){saving.value=true;try{if(userEditorTarget.value)await api.updateUser(userEditorTarget.value.id!,{password:userDraft.password});else await api.createUser(userDraft);managedUsers.value=await api.users();userEditorOpen.value=false;flash('用户已保存')}catch(e){pageError.value=errorText(e)}finally{saving.value=false}}
async function toggleUser(target:User){try{await api.updateUser(target.id!,{status:target.status==='停用'?'启用':'停用'});managedUsers.value=await api.users()}catch(e){pageError.value=errorText(e)}}
async function savePassword(){if(passwordForm.newPassword!==passwordForm.confirmPassword){pageError.value='两次新密码不一致';return};saving.value=true;try{await api.changePassword(passwordForm.currentPassword,passwordForm.newPassword);passwordOpen.value=false;Object.assign(passwordForm,{currentPassword:'',newPassword:'',confirmPassword:''});flash('密码已更新')}catch(e){pageError.value=errorText(e)}finally{saving.value=false}}
onMounted(()=>{window.addEventListener('hashchange',applyRoute);if(user.value)boot()})
onUnmounted(()=>{window.removeEventListener('hashchange',applyRoute);setSessionExpiredHandler()})
</script>
<template>
<main v-if="!user" class="login-page">
    <form class="login-panel" @submit.prevent="login">
      <div class="login-heading"><span class="brand-mark" aria-hidden="true">项</span><h1>全过程项目管理</h1><p>登录你的账户</p></div>
      <label for="username">用户名<input id="username" v-model="loginForm.username" autocomplete="username" placeholder="请输入用户名" required autofocus :disabled="loading"></label>
      <label for="password">密码<input id="password" v-model="loginForm.password" type="password" autocomplete="current-password" placeholder="请输入密码" required :disabled="loading"></label>
      <p v-if="authError" class="form-error" role="alert">{{ authError }}</p>
      <button type="submit" class="primary full" :disabled="loading">{{ loading ? '登录中…' : '登录' }}</button>
    </form>
  </main>
<div v-else class="app-shell" @click="accountMenuOpen=false" @keydown.esc="accountMenuOpen=false">
<header class="topbar"><button class="brand top-brand" @click="goLedger"><span class="brand-mark">项</span><span><strong>全过程项目管理</strong></span></button><nav><button :class="{ active: !systemConfigOpen }" @click="goLedger">项目台账</button><button v-if="user.role === 'admin'" :class="{ active: systemConfigOpen }" @click="openSystem()">系统管理</button></nav><div class="account" @click.stop><button type="button" class="account-trigger" title="打开账户菜单" aria-label="账户菜单" :aria-expanded="accountMenuOpen" aria-controls="account-menu" @click="accountMenuOpen = !accountMenuOpen" @keydown.esc="accountMenuOpen = false"><span class="avatar">{{ user.name.slice(0, 1) }}</span><span><strong>{{ user.name }}</strong><small>{{ user.role === 'admin' ? '管理员' : '普通用户' }}</small></span><span class="account-chevron">⌄</span></button><div v-if="accountMenuOpen" id="account-menu" class="account-menu" @keydown.esc="accountMenuOpen = false"><button @click="accountMenuOpen = false; profileOpen = true">用户配置</button><button v-if="user.role === 'admin'" @click="openSystem()">系统管理</button><button @click="openPassword">修改密码</button><button class="logout-action" @click="logout">退出登录</button></div></div></header>
<div v-if="notice" class="toast success-toast">{{ notice }}</div>
<div v-if="pageError" class="toast error-toast">{{ pageError }}<button @click="pageError = ''">×</button></div>
<ProjectLedger v-if="!detail&&!systemConfigOpen" :projects="projects" :project-statuses="dictionaries.projectStatuses || []" :loading="loading" :error="pageError" @open="openProject" @create="createProject" @retry="loadProjects"><template #import><LedgerImport v-if="dictionaries.importRoles?.includes(user.role)" @imported="loadProjects"/></template></ProjectLedger>
<ProjectDetailWorkspace v-else-if="detail" ref="detailWorkspace" :key="detail.project.id" :detail="detail" :today="today" :dictionaries="dictionaries" :is-admin="user.role==='admin'" @changed="detailChanged" @back="goLedger" @deleted="goLedger();loadProjects()"/>
<div v-if="createOpen" class="modal-backdrop" @mousedown.self="createOpen=false"><form class="modal wide-modal" @submit.prevent="saveProject"><header><div><p class="eyebrow">项目档案</p><h2>新增项目</h2></div><button type="button" class="close-button" @click="createOpen=false">×</button></header><div class="form-grid"><label class="span-2">项目名称<input v-model="projectDraft.projectName" required maxlength="300" autofocus></label></div><footer class="modal-actions"><button type="button" @click="createOpen=false">取消</button><button class="primary" :disabled="saving">{{ saving ? '保存中…' : '保存' }}</button></footer></form></div>
<div v-if="profileOpen" class="modal-backdrop" @mousedown.self="profileOpen = false"><section class="modal small-modal"><header><div><p class="eyebrow">账户信息</p><h2>用户配置</h2></div><button type="button" class="close-button" @click="profileOpen = false">×</button></header><div class="profile-form"><label>用户名<input :value="user.username" readonly></label><label>姓名<input :value="user.name" readonly></label><label>角色<input :value="user.role === 'admin' ? '管理员' : '普通用户'" readonly></label><p class="muted">账户资料由系统管理员维护。如需修改，请联系管理员。</p></div><footer class="modal-actions"><button class="primary" type="button" @click="profileOpen = false">完成</button></footer></section></div>
<div v-if="passwordOpen" class="modal-backdrop" @mousedown.self="passwordOpen = false"><form class="modal small-modal" @submit.prevent="savePassword"><header><div><p class="eyebrow">账户安全</p><h2>修改密码</h2></div><button type="button" class="close-button" @click="passwordOpen = false">×</button></header><div class="form-grid password-form"><label class="span-2">当前密码<input v-model="passwordForm.currentPassword" type="password" autocomplete="current-password" required></label><label>新密码<input v-model="passwordForm.newPassword" type="password" autocomplete="new-password" minlength="8" required></label><label>确认新密码<input v-model="passwordForm.confirmPassword" type="password" autocomplete="new-password" minlength="8" required></label></div><footer class="modal-actions"><button type="button" @click="passwordOpen = false">取消</button><button class="primary" :disabled="saving">{{ saving ? '保存中…' : '保存' }}</button></footer></form></div>
<section v-if="systemConfigOpen" class="config-overlay"><div class="config-sheet"><div class="page-heading"><div><p class="eyebrow">ADMINISTRATION</p><h1>系统管理</h1><p>管理系统用户、项目基础字典和项目数据。</p></div><button class="secondary" @click="goLedger">返回项目台账</button></div><div class="config-tabs"><button :class="{ active: configSection === 'users' }" @click="configSection = 'users'">用户管理</button><button :class="{ active: configSection === 'dictionaries' }" @click="configSection = 'dictionaries'">基础字典</button><button :class="{ active: configSection === 'data' }" @click="configSection = 'data'">数据管理</button></div><section v-if="configSection === 'users'" class="config-panel"><div class="panel-title"><div><h3>系统用户</h3><p>新增账号、停用账号或为用户重置密码。</p></div><button class="primary" @click="editUser()">＋ 新增用户</button></div><div v-if="loading" class="state-panel compact">正在加载用户…</div><div v-else class="user-list"><div v-for="item in managedUsers" :key="item.id" class="user-row"><span class="user-avatar">{{ item.name.slice(0, 1) }}</span><span class="user-identity"><strong>{{ item.name }}</strong><small>{{ item.username }}</small></span><span class="role-label">{{ item.role === 'admin' ? '管理员' : '普通用户' }}</span><span class="badge" :class="item.status === '停用' ? 'danger' : 'success'">{{ item.status || '启用' }}</span><button class="reset-button" @click="editUser(item)">重置密码</button><button class="status-button" :class="{ stopped: item.status === '启用' }" :disabled="item.id === user.id" @click="toggleUser(item)">{{ item.status === '停用' ? '启用' : '停用' }}</button></div></div></section><section v-else-if="configSection === 'dictionaries'" class="config-panel"><div class="panel-title"><div><h3>基础字典</h3><p>每行一个选项，保存后会同步到项目表单。</p></div></div><div class="dictionary-grid"><fieldset><legend>导入角色（未选表示待确认）</legend><label class="checkbox"><input v-model="importRoles" type="checkbox" value="admin">管理员可导入</label><label class="checkbox"><input v-model="importRoles" type="checkbox" value="user">普通用户可导入</label></fieldset><label><span>项目状态</span><textarea :value="configDraft.projectStatuses" rows="5" readonly aria-readonly="true"></textarea><small>项目状态采用固定选项，申报成功待确认与执行中分别记录。</small></label><label><span>成果类别</span><textarea v-model="configDraft.outcomeCategories" rows="5"></textarea></label></div><div class="config-foot"><span class="muted">请用逗号或换行分隔选项。</span><button class="primary" :disabled="saving" @click="saveConfig">{{ saving ? '保存中…' : '保存字典配置' }}</button></div></section><section v-else class="config-panel"><div class="panel-title"><div><h3>项目数据</h3><p>清空范围为全部项目，不受台账筛选条件影响。</p></div></div><div class="danger-panel"><div><h3>清空全部项目数据</h3><p>永久删除所有项目及关联课题、资金、成果、流程、问题和跟进记录。账号、系统配置、标签字典和操作审计保留。</p></div><button type="button" class="danger-button" :disabled="loading || clearProjectsBusy" @click="openClearProjects">清空全部项目数据</button></div></section></div></section>
<div v-if="clearProjectsOpen && user.role === 'admin'" class="modal-backdrop clear-projects-backdrop" @mousedown.self="closeClearProjects" @keydown.esc.stop="closeClearProjects"><form class="modal small-modal" role="dialog" aria-modal="true" aria-labelledby="clear-projects-title" aria-describedby="clear-projects-description" @submit.prevent="clearAllProjects"><header><h2 id="clear-projects-title">清空全部项目数据</h2><button type="button" class="close-button" aria-label="关闭清空确认" :disabled="clearProjectsBusy" @click="closeClearProjects">×</button></header><div class="clear-projects-content"><p id="clear-projects-description">将永久删除全部 <strong>{{ clearProjectCount }}</strong> 个项目及其关联资料，此操作不能撤销。</p><p class="muted">账号、系统配置、标签字典和操作审计保留。</p><label for="clear-projects-confirmation">请输入“{{ clearPhrase }}”确认<input id="clear-projects-confirmation" ref="clearConfirmationInput" v-model="clearConfirmation" autocomplete="off" :disabled="clearProjectsBusy" required></label><p v-if="clearError" class="form-error" role="alert">{{ clearError }}</p></div><footer class="modal-actions"><button type="button" :disabled="clearProjectsBusy" @click="closeClearProjects">取消</button><button type="submit" class="danger-button" :disabled="clearProjectsBusy || clearConfirmation !== clearPhrase">{{ clearProjectsBusy ? '清空中…' : '确认清空全部项目' }}</button></footer></form></div>
<div v-if="userEditorOpen" class="modal-backdrop" @mousedown.self="userEditorOpen = false"><form class="modal small-modal" @submit.prevent="saveUser"><header><div><p class="eyebrow">系统用户</p><h2>{{ !userEditorTarget ? '新增用户' : '重置用户密码' }}</h2></div><button type="button" class="close-button" @click="userEditorOpen = false">×</button></header><div class="form-grid"><template v-if="!userEditorTarget"><label>登录账号<input v-model="userDraft.username" autocomplete="off" required></label><label>姓名<input v-model="userDraft.name" required></label><label>角色<select v-model="userDraft.role"><option value="user">普通用户</option><option value="admin">管理员</option></select></label><label>状态<select v-model="userDraft.status"><option>启用</option><option>停用</option></select></label></template><label class="span-2">{{ !userEditorTarget ? '初始密码' : '新密码' }}<input v-model="userDraft.password" type="password" minlength="8" autocomplete="new-password" required><small>密码至少 8 位。</small></label></div><footer class="modal-actions"><button type="button" @click="userEditorOpen = false">取消</button><button class="primary" :disabled="saving">{{ saving ? '保存中…' : '保存' }}</button></footer></form></div>
</div>
</template>
<style scoped>
.clear-projects-backdrop { z-index: 40; }
.clear-projects-backdrop .danger-button { background: #b84640; border-color: #b84640; color: #fff; }
.clear-projects-backdrop .danger-button:hover { background: #963731; }
.clear-projects-backdrop .danger-button:disabled { opacity: .5; cursor: not-allowed; }
.clear-projects-content { padding: 18px 28px; }
.clear-projects-content label { margin-top: 20px; }
.clear-projects-content p { line-height: 1.7; }
.clear-projects-content strong { color: #b84640; }
.form-section-title { font-size: 14px; padding-top: 14px; margin: 4px 0 0; border-top: 1px solid #e3e8e7; }
.editor-error { padding: 0 var(--modal-gutter, 24px); }
.ledger-actions { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; }
.project-name-link { border: 0; background: transparent; color: #17675e; padding: 0; text-align: left; font-weight: 600; white-space: normal; overflow-wrap: anywhere; }
.row-actions { display: flex; align-items: center; gap: 5px; flex-wrap: wrap; }
.row-actions button { padding: 6px 8px; font-size: 12px; }
.ledger-progress summary { cursor: pointer; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.ledger-progress p { white-space: pre-wrap; overflow-wrap: anywhere; }
.mobile-project-heading { display: flex; align-items: flex-start; gap: 12px; justify-content: space-between; }
.mobile-project-heading .badge { flex-shrink: 0; }
.mobile-progress { white-space: pre-wrap; overflow-wrap: anywhere; }
.ledger-surface .desktop-ledger th:nth-child(2), .ledger-surface .desktop-ledger td:nth-child(2) { position: sticky; left: 0; background: #fff; z-index: 2; }
.ledger-surface .desktop-ledger th:last-child, .ledger-surface .desktop-ledger td:last-child { position: sticky; right: 0; background: #fff; z-index: 2; box-shadow: -5px 0 8px #203b3a08; }
.ledger-surface .desktop-ledger th:nth-child(2), .ledger-surface .desktop-ledger th:last-child { z-index: 4; background: #f8fafa; }
.ledger-surface .desktop-ledger td .project-name-link { display: block; max-width: 100%; white-space: normal; line-height: 1.4; }
.ledger-surface .desktop-ledger td:has(.ledger-progress[open]) { height: auto; white-space: normal; }
@media (max-width: 800px) {
  .page-shell:has(.ledger-surface) { height: auto; min-height: calc(100dvh - 110px); overflow: visible; }
  .ledger-surface .desktop-ledger { display: none; }
  .ledger-surface > .mobile-projects { display: grid; overflow: visible; }
  .project-card dl { display: block; }
  .project-card .row-actions { justify-content: flex-start; margin-top: 12px; }
  .project-card .mobile-progress { display: block; overflow: visible; }
}
.funding-source-switch { max-width: 1280px; margin: 12px auto; padding: 0 18px; }
.funding-source-switch label { max-width: 320px; }
.login-page {
  min-height: 100vh;
  min-height: 100dvh;
  padding: 32px 20px;
  background: radial-gradient(ellipse at 50% 0%, #e2efeb, transparent 65%), #f5f7f8 !important;
}
.login-panel {
  width: min(400px, 100%);
  padding: 36px;
  border: 1px solid #e0e8e6;
  border-radius: 16px;
  background: #fff;
  box-shadow: 0 16px 48px #233e3510;
}
.login-heading { text-align: center; margin-bottom: 30px; }
.login-heading .brand-mark { margin: 0 auto 18px; width: 44px; height: 44px; border-radius: 12px; background: #167c72; color: #fff; font-size: 20px; }
.login-heading h1 { margin: 0; color: #203b3a; font-size: 23px; letter-spacing: .02em; }
.login-heading p { margin: 10px 0 0; color: #83918e; font-size: 14px; }
.login-panel label { margin: 0 0 20px; gap: 8px; font-size: 13px; }
.login-panel input { min-height: 46px; border-radius: 8px; padding: 11px 13px; background: #fbfcfc; }
.login-panel input::placeholder { color: #a0aba8; }
.login-panel input:focus { background: #fff; border-color: #167c72; box-shadow: 0 0 0 3px #167c7214; }
.login-panel .full { min-height: 46px; margin-top: 4px; border-radius: 8px; font-size: 15px; }
.account-trigger { text-align: left; }
.account-trigger strong, .account-trigger small { display: block; }
.config-overlay { position: static; padding: 28px clamp(18px, 4vw, 64px) !important; }
@media (max-width: 800px) {
  .app-shell > .topbar { display: flex !important; height: auto; min-height: 60px; flex-wrap: wrap; gap: 10px; padding: 12px 16px; }
  .topbar .top-brand { display: flex; min-width: 0; flex: 1; gap: 8px; }
  .topbar .top-brand .brand-mark { flex-shrink: 0; }
  .topbar .top-brand strong { display: block; font-size: 13px; white-space: normal; }
  .topbar .top-brand small { font-size: 9px; }
  .topbar .account-trigger > span:nth-child(2) { display: none; }
  .topbar .account { width: auto; margin-left: auto; }
  .topbar nav { display: flex; order: 3; width: 100%; }
  .topbar nav button { flex: 1; padding: 10px; }
  .login-panel { padding: 30px 24px; }
}
</style>
