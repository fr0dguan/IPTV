'use strict'
function scopeName(j){
 const ids=(j.ID||j.Target||'').split(',').filter(Boolean)
 if(!ids.length)return ''
 return ids.map(k=>getLib(k)?.Name||byId(data.Inputs,k)?.Name||known(k).Name).join('、')
}
function taskBadge(){
 const j=latest.Job||data.Job,next=latest.Next?.[0]
 const rate=j.Total?Math.min(100,Math.round(100*j.Done/j.Total)):0
 const status=j.Running?j.Paused?'播放中 · 已暂停':j.Title:j.Ended?j.Title.split(' · ')[0]:'空闲'
 const caption=j.Running?(j.Total?j.Done+' / '+j.Total+' 条线路':jobLabel[j.Mode]):
  next?'下次 '+(stamp(next.At,true).slice(0,5)===stamp(latest.Stamp,true).slice(0,5)?stamp(next.At):stamp(next.At,true))+' · '+jobLabel[next.Mode]:'暂无计划'
 const summary=`<span class="taskTop"><strong>任务中心</strong><small>${esc(status)} ${j.Running&&j.Total?rate+'%':''}</small></span>
  ${j.Total?`<span class="meter"><i style="width:${rate}%"></i></span>`:''}
  <small class="taskNext">${esc(caption)}</small>`
 $('task').innerHTML=act('tasks',summary)
 if($('playingCount'))$('playingCount').textContent=arr(latest.Sessions).length||''
}
function taskState(){
 const j=latest.Job||data.Job,queue=arr(latest.Queue)
 const now=latest.Stamp
 const times=arr(latest.Next).filter(x=>x.At>=now&&x.At<=now+86400).slice(0,5)
 const item=x=>`<div class="occurrence"><time>${stamp(x.At,true)}</time><span>${esc(jobLabel[x.Mode])}　${esc(scopeName(x))}</span></div>`
 const running=j.Running?`<div class="note"><div class="title"><b>${jobLabel[j.Mode]} · ${esc(j.Title)}</b>${act('stop','停止','danger')}</div>
 <p>${stamp(j.Started,true)} 开始　${esc(scopeName(j))}　完成 ${j.Done} / ${j.Total||'—'}　通过 ${j.Pass}　采样 ${bytes(j.Bytes)}</p>
 ${j.Total?'<progress value="'+j.Done+'" max="'+j.Total+'"></progress>':''}
 ${j.Paused?'正在观看，已暂停。播放结束后继续。'+act('resume','本次仍执行','link'):''}</div>`:'<p class="note">当前空闲</p>'
 return `<h3>当前任务</h3>${running}${queue.map(x=>`<div class="line">${jobLabel[x.Mode]} ${esc(scopeName(x))}<small>等待当前任务完成</small></div>`).join('')}
 <h3>即将执行 <small>未来 24 小时 · 北京时间 · 最多 5 条</small></h3>
 ${times.map(item).join('')||'<p>未来 24 小时暂无任务计划</p>'}`
}
const commands={full:'先刷新直播源和节目单，再检测所有频道。耗时和带宽占用较高。',sources:'刷新启用的来源，上传文件沿用本地内容。',guide:'更新节目与映射，不检测线路。',check:'只检测已有候选，不下载清单。大范围检测可能影响播放。',mine:'所选库按频道去重，不选则检测全部库。',focus:'检测重点名单中的全部频道。'}
function updateJobChoices(){
 const full=on('job-full')
 for(const input of document.querySelectorAll('[data-jobmode]:not(#job-full)')){
  if(full)input.checked=false
  input.disabled=full
 }
 const modes=chosen('jobmode')
 $('taskLib').hidden=!modes.includes('mine')
 $('command').textContent=modes.map(k=>commands[k]).join(' ')||'请至少选择一项任务。'
 $('taskChoices').querySelector('[data-act=execute]').disabled=!modes.length
}
async function executeJobs(){
 const modes=chosen('jobmode'),ids=chosen('joblib'),force=!!+val('forceRun')
 const form=$('taskChoices')
 if(!modes.length)return
 form.disabled=true
 let submitted=0
 try{
  for(const mode of modes){
   await api('run',{Mode:mode,ID:'',IDs:mode==='mine'?ids:[],Enabled:force})
   submitted++
  }
 }catch(e){
  if(submitted&&form.isConnected){
   for(const mode of modes.slice(0,submitted))$('job-'+mode).checked=false
   updateJobChoices()
  }
  throw Error(`已提交 ${submitted} 项，${labels[modes[submitted]]}提交失败，${e.message}`)
 }finally{
  form.disabled=false
  if(submitted){await sync(!dirty);await activity()}
 }
 toast(`已提交 ${submitted} 项任务`)
}
function taskMenu(){
 modal('任务中心',`<div id="taskView">${taskState()}</div>
 <div class="block"><h3>手动执行</h3><fieldset id="taskChoices"><legend>选择任务</legend>
 <div class="jobOptions">${Object.entries(labels).map(([key,name])=>box('job-'+key,name,key==='full',`data-jobmode value="${key}"`)).join('')}</div><p id="command">${commands.full}</p><div id="taskLib" class="choices" hidden>${libBoxes('joblib',[])}</div>
 <div class="end">${data.Policy.Protection.Hold?select('forceRun',{'0':'等待播放结束','1':'本次仍执行'}):''}${act('execute','确认执行','primary')}</div></fieldset></div><h3>最近完成</h3><div id="recent">${recent()}</div>`)
 updateJobChoices()
}
function recent(){
 return arr(latest.Recent||latest.Logs||data.Logs).filter(l=>l.Kind==='任务').slice(0,6).map(l=>`<div class="line"><div>${esc(l.Name)}　${stamp(l.At,true)}<small>${esc(l.Message)}${l.Done?' · 通过 '+l.Pass+'/'+l.Done:''}</small></div>${l.Task?act('jobLog','执行详情','link',l.Task)+(!['quick','import'].includes(l.Mode)?act('retry','重试','link',l.Task):''):''}</div>`).join('')||'<p>暂无任务记录</p>'
}
let activitySeq=0,logSeq=0
async function activity(loadLogs=false){
 const seq=++activitySeq
 const logs=view==='logs'&&loadLogs
 if(logs)logSeq=seq
 const rich=view==='monitor'||logs
 const d=await api(logs?'activity?logs=1':rich?'activity':'activity?tasks=1')
 if(!data)return
 if(activitySeq!==seq){
  // A concurrent task poll has no log rows and must not supersede this request.
  if(logs&&logSeq===seq&&view==='logs')Object.assign(latest,{Logs:d.Logs||[],Events:d.Events})
  return
 }
 if(logs)d.Logs??=[]
 if(!rich){delete d.Events;delete d.Logs}
 latest={...latest,...d}
 taskBadge()
 if($('taskView')){
  $('taskView').innerHTML=taskState()
  $('recent').innerHTML=recent()
 }
 if(view==='monitor'&&rich&&!$('modal').open&&!pointAt&&!$('range')?.matches(':focus'))monitor()
}
