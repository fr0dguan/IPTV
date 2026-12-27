'use strict'
const sec=t=>new Date((t+28800)*1000).toISOString().slice(11,19)
function overview(){
 if(view==='monitor')monitor()
 else logPage()
 const page=view
 activity(true).then(()=>{if(view===page&&page==='logs'&&$('logResults')){if(!val('logQuery')&&!$('logFilters').contains(document.activeElement)&&$('logExtra').hidden&&!val('result')&&val('since')==='1')logPage(logNumber);else showLogs(logNumber)}}).catch(e=>toast(e.message))
}
const rateText=r=>r>0?r.toFixed(2)+'×':'不可观测'
// Sample the latest completed segment on each tick. Keep raw metrics for totals.
function playbackSeries(p){
 const end=pointAt?Math.min(latest.Stamp,pointAt+30):latest.Stamp
 const start=end-windowSize*60
 const samples=arr(p.Metrics).filter(v=>v.At>=start&&v.At<=end)
 const points=[]
 let i=0
 for(let t=start;t<=end;t+=3){
  while(i<samples.length&&samples[i].At<=t)i++
  const v=samples[i-1]
  if(v?.OK&&v.Rate>0&&t-v.At<6)points.push({t,v,held:t-v.At>=3})
 }
 return {start,end,samples,points}
}
function quality(p,{start,end,samples,points}){
 const top=Math.max(2,...points.map(({v})=>Math.ceil(v.Rate)))
 const x=t=>20+860*(t-start)/(end-start),y=v=>180-154*v/top
 const runs=[]
 for(const point of points){
  if(runs.at(-1)?.at(-1).t!==point.t-3)runs.push([])
  runs.at(-1).push(point)
 }
 const curves=runs.map(run=>{
  if(run.length<2)return ''
  const line=run.map(({t,v})=>x(t)+','+y(v.Rate)).join(' ')
  return `<polygon points="${x(run[0].t)},180 ${line} ${x(run.at(-1).t)},180" fill="url(#fade)"/>
  <polyline points="${line}" fill="none" stroke-width="2.5" stroke-linejoin="round" stroke="#07957f"/>`
 }).join('')
 const indices=points.map(({t,v,held})=>`<circle cx="${x(t)}" cy="${y(v.Rate)}" r="${t===end?4:windowSize===1?2.5:1.25}" stroke="#058572" fill="${held?'white':'#058572'}"><title>${sec(v.At)} · ${rateText(v.Rate)} · ${esc(v.Line)}</title></circle>`).join('')
 const graph=`<div id="chart" data-start="${start}" data-end="${end}"><svg viewBox="0 0 900 200" preserveAspectRatio="none">
 <defs><linearGradient id="fade" x1="0" y1="0" x2="0" y2="1"><stop stop-color="#14a58c" stop-opacity=".24"/><stop offset="100%" stop-color="#14a58c" stop-opacity="0"/></linearGradient></defs>
 ${[0,.25,.5,.75,1].map(n=>`<path d="M20 ${y(n*top)}H880" stroke="#e7eff1"/>`).join('')}
 <path d="M20 ${y(1)}H880" stroke="#daa252" stroke-dasharray="7 6"/>
 ${curves}${indices}
 ${pointAt?`<path d="M${x(pointAt)} 8V180" stroke="#344661"/>`:''}</svg>
 <small class="scale">${top}×</small><small class="baseline" style="top:${y(1)/2}%">1.0×</small></div>
 <div class="title">${[0,.25,.5,.75,1].map(n=>'<small>'+sec(start+(end-start)*n)+'</small>').join('')}</div>`
 const last=samples.at(-1)
 const cards=[['实时倍率',!pointAt&&p.Signal?p.Signal:rateText(last?.OK&&end-last.At<6?last.Rate:0)],['分片成功率',samples.length?percent(samples.filter(v=>v.OK).length,samples.length):'不可观测'],['本次传输量',p.Bytes?bytes(p.Bytes):'—']]
 return `<section class="panel pad"><div class="title"><h2>播放质量</h2><div class="row">${pointAt?act('live','恢复实时','link'):''}${select('range',{1:'近 1 分钟',5:'近 5 分钟',10:'近 10 分钟'},windowSize)}</div></div>
 <div class="numbers">${cards.map(([k,v])=>`<div><small>${k}</small><strong>${esc(v)}</strong></div>`).join('')}</div>
 <div class="row wrap"><b>上游实时倍率</b><small>空心点沿用上次倍率 · 虚线 1.0×</small></div>
 ${points.length?graph:empty('暂无可测倍率，需要包含媒体时长的有效分片')}
 <p id="readout">6 秒视频用 3 秒下载为 2.0×。持续低于 1× 可能卡顿，电视缓冲情况不可见。</p></section>`
}
function monitor(){
 const sessions=arr(latest.Sessions),p=sessions.find(s=>s.Session===session)||sessions[0]
 session=p?.Session||''
 const events=arr(latest.Events).filter(e=>e.Session===session)
 const device=s=>act('session',`${logo(s.Channel)}<span class="deviceMeta"><b>${txt(s.Name)}</b>
  <small>${esc(s.Device)}　·　${sec(s.Start)} 开始</small></span>
  <span class="tag ${s.Media?'good':''}">${s.Media?'正在播放':'已连接'}</span>`,s===p?'watching':'',s.Session)
 const series=p&&playbackSeries(p)
 const timeline=events.filter(e=>!['分片','清单'].includes(e.Kind)||e.Code>=400).slice(0,5)
 const kv=(k,v)=>`<div class="kv"><small>${k}</small><b>${esc(v)}</b></div>`
 $('page').innerHTML=`<div id="deviceList">${sessions.map(device).join('')}</div>`+
 (p?`<div class="monitorGrid">${quality(p,series)}
 <section class="panel pad">
 <div class="title"><h2>实际播放线路</h2>${act('liveDetail','线路明细','link',p.Channel)}</div>
 <div class="row routeHead"><div class="mini">${icon('signal')}</div><div><b>${txt(p.Source,'连接中')}</b>
 <p>${txt(p.Line)}　${txt(p.Protocol)} · ${txt(p.Quality,'画质未知')}</p></div></div>
 ${kv('播放设备',p.Device)}${kv('所属频道库',getLib(p.Library)?.Name||'全局频道')}${kv('最近请求',sec(p.Last))}${kv('视频传输','NAS 代理')}
 <div class="title eventsHead"><h3>播放事件</h3>${act('sessionLog',icon('logFile')+'查看日志','link',session)}</div>
 ${timeline.map(e=>`<div class="event ${failedLog(e)?'warn':''}">${act('seek',sec(e.At),'link',e.At)}<span>${esc(redact(e.Message))}</span></div>`).join('')||'<p>暂无播放事件</p>'}</section></div>`:
 `<section class="panel idle">${icon('monitor')}<h2>暂无活跃设备</h2><p>使用播放器观看 NAS 代理频道后，即可查看线路和分片质量。播放器直连和后台试播不计入监控。</p></section>`)+
 '<p class="fine">切台后，旧频道在停止请求 45 秒后移除。设备 ID 根据来源 IP 和播放器标识生成，任一变化或服务重启都会改变 ID。</p>'
 const chart=$('chart')
 if(chart){
  const read=t=>{
   const point=series.points.find(a=>Math.abs(a.t-t)<=1.5)
   if(!point){$('readout').textContent=sec(Math.round(t))+' · 暂无倍率数据';return}
   const {v}=point
   $('readout').textContent=(point.held?'沿用 ':'')+sec(v.At)+' · '+rateText(v.Rate)+' · 线路 '+v.Line+' · 上游 '+v.Up+' ms　'+events.filter(e=>e.At===v.At&&e.Kind!=='分片').map(e=>e.Message).join(' ')
  }
  chart.onpointermove=e=>{const f=((e.clientX-chart.getBoundingClientRect().left)/chart.clientWidth*900-20)/860;read(+chart.dataset.start+f*(chart.dataset.end-chart.dataset.start))}
  chart.onclick=chart.onpointermove
  if(pointAt)read(pointAt)
 }
}
function redact(s){return String(s||'').replace(/(?:https?|rtsp):\/\/\S+/gi,'[地址]').replace(/\b(?:\d{1,3}\.){3}\d{1,3}\b/g,'[设备]').replace(/(token|key|password|auth)=\S+/gi,'$1=***')}
function recordText(e){
 return redact([stamp(e.At,true).slice(0,5),sec(e.At),e.Kind,e.Name||(e.Channel&&known(e.Channel).Name),e.Channel,e.Device,byId(data.Inputs,e.Origin)?.Name,e.Task?.slice(0,8),getLib(e.Library)?.Name,e.Line,e.Message,e.Code,e.MS?e.MS+' ms':'',e.Done?e.Kind==='来源'?e.Done+' 台':e.Pass+'/'+e.Done:''].filter(v=>v&&v!=='已移除').join(' · '))
}
const failedLog=e=>e.Code>=400||['低速','断流'].includes(e.Kind)||/失败|异常|无效|停止/.test(e.Message)||e.Done>0&&e.Kind==='频道'&&!e.Pass
const eventRows=rows=>rows.map(e=>`<div class="line"><div>${tag(e.Kind)} <span class="${failedLog(e)?'danger':''}">${esc(recordText(e))}</span></div></div>`).join('')
const allLogs=(d=latest)=>[...arr(d.Logs||data.Logs),...arr(d.Events)].sort((a,b)=>b.At-a.At)
const logGroups={
 全部:()=>true,
 来源更新:e=>e.Kind==='来源',
 检测与过滤:e=>['任务','步骤','计划','频道','过滤'].includes(e.Kind),
 播放访问:e=>!!e.Session||['订阅','台标','清单','分片'].includes(e.Kind),
 节目单:e=>e.Kind==='节目单'||e.Kind==='XMLTV'||byId(data.Inputs,e.Origin)?.Guide||e.Mode==='guide'
}
const logSizes=[10,20,50,100]
let logGroup='全部',results=[],logNumber=1,logSize=20
try{const saved=Number(localStorage.getItem('logPageSize'));if(logSizes.includes(saved))logSize=saved}catch{}
function logPage(number=1){
 const logs=allLogs()
 const selectEvent=(k,t)=>{
  const ids=[...new Set(logs.map(e=>e[k]).filter(Boolean))]
  const label=id=>k==='Library'?getLib(id)?.Name||id:k==='Channel'?known(id).Name:k==='Origin'?byId(data.Inputs,id)?.Name||id:k==='Task'?id.slice(0,8):id
  return select('log'+k,{'':'全部'+t,...Object.fromEntries(ids.map(id=>[id,label(id)]))})
 }
 $('page').innerHTML=`<div id="logGroups"></div>
 <section class="panel"><div id="logFilters"><div class="tools">
 <div class="search">${icon('search')}${input('logQuery','','搜索频道、任务或来源','search')}</div>
 ${select('since',{1:'近 24 小时',7:'近 7 天',30:'近 30 天',0:'全部保留记录'},1)}
 ${select('result',{'':'全部结果',ok:'正常',bad:'异常'})}
 ${act('logMore',icon('settings')+'更多筛选')}<div class="spacer"></div>
 ${act('clearLog','清空筛选','link')+act('refreshLog',icon('refresh')+'刷新')+act('saveLog',icon('export')+'导出脱敏摘要')}
 <div id="logExtra" class="extra" hidden>${[['Kind','类型'],['Device','设备'],['Library','库'],['Task','任务'],['Channel','频道'],['Origin','来源']].map(([k,t])=>selectEvent(k,t)).join('')}</div>
 </div></div><div id="logResults"></div><footer id="pager"></footer></section>`
 showLogs(number)
}
function logTable(start){
 if(!results.length)return empty('没有符合条件的记录')
 return `<div class="tablewrap"><table class="logTable"><thead><tr><th>时间</th><th>类别</th><th>对象</th><th>结果</th><th>说明</th><th>操作</th></tr></thead>
 <tbody>${results.slice(start,start+logSize).map((e,i)=>{
  const name=e.Name||(e.Channel&&known(e.Channel).Name)||getLib(e.Library)?.Name||e.Device||'—'
  const bad=failedLog(e),result=bad?'异常':e.Code?'HTTP '+e.Code:e.Kind==='任务'?'已完成':e.Kind==='频道'&&e.Done?e.Pass+' / '+e.Done:'记录'
  return `<tr><td>${stamp(e.At,true).slice(0,5)}　${sec(e.At)}</td><td>${esc(e.Kind)}</td>
  <td><strong>${esc(redact(name))}</strong></td><td><span class="tag ${bad?'bad':e.Code||e.Kind==='任务'?'good':''}">${esc(result)}</span></td>
  <td>${esc(redact(e.Message))}${e.MS?' · '+e.MS+' ms':''}</td><td>${act('eventInfo','详情','link',start+i)}</td></tr>`
 }).join('')}</tbody></table></div>`
}
function showLogs(number=1){
 $('logGroups').innerHTML=tabs(Object.keys(logGroups),logGroup,'logGroup')
 const q=val('logQuery').trim().toLowerCase()
 results=allLogs().filter(e=>logGroups[logGroup](e)&&(!+val('since')||e.At>=Math.max(data.Stamp,latest.Stamp||0)-86400*val('since'))&&(!val('result')||!!failedLog(e)===(val('result')==='bad'))&&['Kind','Device','Library','Task','Channel','Origin'].every(k=>!val('log'+k)||e[k]===val('log'+k))&&recordText(e).toLowerCase().includes(q))
 renderLogRows(number)
}
function renderLogRows(number){
 const total=Math.max(1,Math.ceil(results.length/logSize))
 logNumber=Math.min(number,total)
 $('logResults').innerHTML=logTable((logNumber-1)*logSize)
 pager(total,results.length,logNumber,logSize,logSizes,'条')
}
let localList=[]
async function localLog(k,id){
 const d=await api('activity?'+k+'='+encodeURIComponent(id));if(k==='channel'&&selectedID!==id)return
 localList=allLogs(d).filter(e=>e[{channel:'Channel',session:'Session',task:'Task'}[k]]===id)
 modal(({task:'执行详情',channel:'本频道日志',session:'本次播放日志'})[k],(k==='task'?act('tasks','‹ 任务中心','link'):'')+`<div class="row">${select('localDays',{1:'近 24 小时',7:'近 7 天',0:'全部保留记录'},k==='channel'?1:0)}${act('copyLocal','复制脱敏摘要','link')}</div><div id="localLogs"></div>`)
 localRows()
}
function localRows(){
 const rows=localList.filter(e=>!+val('localDays')||e.At>=data.Stamp-val('localDays')*86400)
 $('localLogs').innerHTML=eventRows(rows)||empty('所选时间范围暂无记录，可尝试扩大范围')
}

