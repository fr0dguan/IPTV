'use strict'
paths.pulse='M2 12h5l3-9 4 18 3-9h5'
Object.assign(paths,{monitor:'M2 4h20v14H2z M8 21h8 M12 18v3 M5 11h3l2-4 3 8 2-4h4',clock:'M21 12a9 9 0 1 1-18 0 9 9 0 1 1 18 0M12 6v6l4 2',star:'M12 2l3 6 7 1-5 5 1 7-6-3-6 3 1-7-5-5 7-1z'})
paths.playlist=paths.list
paths.logFile='M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z M14 2v6h6M8 12h8M8 16h6'
const navGroups=[
 ['频道管理',{all:'grid',mine:'playlist',sources:'signal'}],
 ['运行与维护',{monitor:'pulse',logs:'logFile',prefs:'settings'}]
]
const byId=(a,k)=>a.find(x=>x.ID===k)
const labels={full:'全量更新',sources:'更新直播源',guide:'更新节目单',check:'检测全部频道',mine:'检测我的频道',focus:'检测重点频道'}
const jobLabel={...labels,selected:'已选频道',batch:'更新所选来源',quick:'重点复检',library:'整库检测',one:'单台检测',import:'导入检测'}
let latest={},detailTab='概览',session='',windowSize=1,pointAt=0
function updateHead(){
 $('heading').textContent=pages[view]
 $('subtitle').textContent=({all:'共 '+data.Channels.filter(x=>!x.Reason).length+' 个频道 · '+data.Channels.filter(x=>x.Status==='可用').length+' 个可用 · 上次全量更新 '+stamp(data.LastFull,true),mine:libraries.length+' 个频道库 · 可分别设置视频传输方式',sources:'管理直播清单与节目数据',monitor:'最近 45 秒有请求的 NAS 代理会话 · 每 3 秒刷新',logs:'北京时间 · 日志最多保留 '+data.Policy.Days+' 天，播放事件仅保留本次启动后的近期记录',prefs:'管理更新计划、检测和订阅规则'})[view]
 $('nav').innerHTML=navGroups.map(([title,icons])=>
  '<h3>'+title+'</h3>'+Object.entries(icons).map(([k,name])=>
   act('nav',icon(name)+pages[k]+(k==='mine'?'<em>'+libraries.length+'</em>':k==='monitor'?'<em id="playingCount"></em>':''),view===k?'active':'',k)
  ).join('')
 ).join('')
 $('health').innerHTML='云台 IPTV　'+esc($('version').textContent)+'<small>● 服务在线</small>'
 $('actions').innerHTML=view==='mine'&&!lib?act('new','＋ 新建频道库','primary'):view==='sources'?act('source','＋ 添加'+sourcesTab,'primary'):''
 taskBadge()
}
const srcTabs=()=>tabs(['直播源','节目单'],sourcesTab,'srcTab')
const coverIcons={playlist:'清单',grid:'频道',monitor:'电视',star:'收藏',signal:'直播'}
const logo=id=>`<span class="logo"><img loading="lazy" src="/logo/${esc(id)}.png" alt="台标"></span>`
const coverKey=l=>Object.hasOwn(coverIcons,l.Cover)?l.Cover:autoCover(l)
const cover=l=>icon(coverKey(l))
function autoCover(l){
 if(/电视|客厅|卧室|投影/.test(l.Name))return 'monitor'
 if(/收藏|喜欢|爱看/.test(l.Name))return 'star'
 return ['playlist','monitor','star','signal','grid'][Math.max(0,libraries.indexOf(l))%5]
}
const uniqueMarks=(l,limit=5)=>{const seen=new Set();return l.Items.filter(x=>{const c=known(x.ID);if(!c.Logo||seen.has(c.LogoKey))return false;seen.add(c.LogoKey);return true}).slice(0,limit)}
const partNames=['概览','线路管理','节目单','检测趋势']
function setPart(){
 $('detailTabs').innerHTML=tabs(partNames,detailTab,'part')
 document.querySelectorAll('[data-part]').forEach(x=>x.hidden=x.dataset.part!==detailTab)
}
function focusText(id){
 const pending=focus(id)!==arr(data.Policy.Focus).some(x=>x.ID===id)
 return (focus(id)?'★ 已关注':'☆ 关注')+(pending?'<span class="pendingStar" title="本次任务结束后生效" aria-label="待生效"></span>':'')
}
async function star(id){
 const add=!focus(id)
 await api('manage',{Op:'focus',ID:id,Enabled:add})
 await sync(false)
 if(selectedID===id)drawer.querySelector('[data-act=focus]').outerHTML=act('focus',focusText(id),'',id)
 if(view==='all')renderTable()
 toast((add?'已加入':'已移出')+'重点频道'+(data.Pending?'，本轮检测结束后生效':''))
}
const libNames=id=>arr(map[id]).map(l=>l.Name).join('、')
function libraryMatches(id){
 const f=filters.joined
 if(!f)return true
 if(f==='any'||f==='none')return !!map[id]===(f==='any')
 return arr(map[id]).some(l=>'lib:'+l.ID===f)
}
function guidePanel(info){
 const g=info.GuideInfo||{},m=g.Match||{},a=arr(info.Shows),sources=data.Inputs.filter(o=>o.Guide)
 return `<details ${!a.length||m.Conflict?'open':''}><summary>节目单匹配与诊断</summary><div class="note">${txt(g.Source,'未匹配')} · ${txt(m.XML)} · ${txt(m.Basis)} ${m.Conflict?'同名冲突，请核对映射':''}
 <p>${a.length?stamp(a[0].Start,true)+' — '+stamp(a.at(-1).Stop,true):g.Expired?'节目已过期，请更新节目单':'暂无有效节目'}</p>
 <p>相关库最近请求 XMLTV　${stamp(g.Last,true)}。无法确认电视是否显示。</p></div>
 ${sources.length?field('节目单来源',select('guideSource',Object.fromEntries(sources.map(o=>[o.ID,o.Name])),g.ID))+field('XMLTV 频道 ID',input('xmlID',m.XML,'如 tvb.jade'))+'<p>将该条目映射到 '+esc(info.Channel.Name)+'，影响全局及相关库 '+txt(libNames(info.Channel.ID),'无')+'</p>'+act('mapGuide','预览映射'):'请先在直播源中添加节目单'}</details>`
}
async function mapGuide(){
 const o=byId(data.Inputs,val('guideSource')),key=val('xmlID').trim()
 if(!key||key.includes('='))throw Error('请填写 XMLTV 频道 ID')
 const Mapping=[...o.Mapping.split('\n').filter(x=>x.trim()&&x.split('=')[0].trim()!==key),key+'='+detailInfo.Channel.Name].join('\n')
 sourceForm={...o,Mapping}
 prepared=[await api('preview',{Source:sourceForm})];inspecting='';inspect(prepared,true)
 $('inspectSearch').value=detailInfo.Channel.Name;showInspect()
}
async function marks(id){
 const d=await api('marks',{ID:id}),opts=arr(d.Options).filter(o=>o.Data)
 const current=opts.find(o=>o.Key===d.Choice)
 const others=opts.filter(o=>o!==current)
 modal(known(id).Name+' · 台标',`<div class="markCurrent">
 <img class="sample" src="/logo/${esc(id)}.png" alt="当前台标">
 <div><strong>当前使用</strong><small>${esc(current?.Label||(d.Choice?known(id).LogoFrom:'自动选择 · '+known(id).LogoFrom))}</small></div>
 ${d.Choice?act('chooseMark','恢复自动','link'):''}</div>
 ${others.map(o=>`<div class="markOption"><img class="sample" src="data:image/png;base64,${o.Data}" alt=""><span>${esc(o.Label)}</span>${act('chooseMark','使用','link',o.Key)}</div>`).join('')}
 ${field('自定义台标',input('markFile','','','file','accept="image/png,image/jpeg"'))}
 <div id="markID" hidden>${esc(id)}</div>${foot('uploadMark','上传并使用')}`)
}
async function detectLAN(){
 if(!$('trust')||sourceForm.Guide||val('srcMode')==='remote')return
 const el=$('trust'),files=val('srcMode')==='file'?[...$('upload').files]:[]
 let s=val('srcMode')==='paste'?val('srcText'):''
 for(const f of files)if(f.size<=15*1048576)s+='\n'+await f.text()
 if(el!==$('trust'))return
 const m=s.match(/https?:\/\/((?:192\.168\.|10\.|172\.(?:1[6-9]|2\d|3[01])\.)[\d.]+(?::\d+)?)/i)
 el.hidden=!sourceForm.Trust&&!m
 if(m)$('trustIP').placeholder=m[1].includes(':')?m[1]:m[1]+(m[0].toLowerCase().startsWith('https')?':443':':80')
 if(el.hidden)$('trustIP').value=''
}
async function batchSummary(){
 const el=document.createElement('div');$('inspectSearch').before(el)
 try{const s=await api('batchStats',{IDs:prepared.map(x=>x.Token),Policy:{Overrides:previewRules}})
 el.className='note';el.textContent='过滤后按频道与地址去重 · 批次内重复 '+s.Inside+' 条 · 已有 '+s.Existing+' 条 · 净新增 '+s.New+' 条'
 }catch(e){el.textContent=e.message}
}
const prefGroups={'自动更新':['Schedule','Startup','Times','Auto','GuideAuto','GuideTime','Protection'],'检测参数':['Profile','Workers','Connect','Timeout','Retries'],'频道过滤':['Groups','Types','Local','Overrides'],'线路过滤':['Origins','Networks','Protocols','IP','Operator','Keep','PerHost','Limit','Diverse'],'质量过滤':['Strict','Unknown','NoInterlace','Codecs','Preferred','Min','Max','Target','FPS','Speed','Rate','Latency','Success','Window','Repeat','Black','Freeze','Silent'],'黑白名单':['White','Block','Deny','Aliases'],'订阅与网络':['LAN'],'数据保留':['Retention','Days'],'重点频道':['Focus']}
function settingsNav(){return '<div class="prefs">'+tabs([...Object.keys(prefGroups).filter(k=>k!=='重点频道'),'备份与恢复'],prefTab,'prefTab')+'</div>'}
function canSwitch(){if(dirty&&!confirm('有未保存的修改，确定放弃？'))return false;dirty=false;draft=null;return true}
function calendar(p){
 const daily=(On,...Times)=>({On,Kind:'daily',Times,Minutes:60,Days:null,Libraries:null})
 return {Sources:daily(false,'06:00'),Guide:daily(p.GuideAuto,p.GuideTime),Check:daily(p.Auto,...p.Times),Mine:daily(false,'18:30'),Bundle:true,FocusOn:p.Auto,Every:30,Retry:10,Inherit:arr(p.Focus).filter(w=>w.Every===30&&w.Retry===10).map(w=>w.ID)}
}
function initialPrefs(){
 const p={...copy(data.Defaults),Times:['06:30','19:30'],LAN:''};p.Schedule=calendar(p);return p
}
const schedules={Sources:'更新直播源',Guide:'更新节目单',Check:'检测全部频道',Mine:'检测我的频道'}
const week=['日','一','二','三','四','五','六']
const chosen=key=>[...document.querySelectorAll('[data-'+key+']:checked')].map(x=>x.value)
function forecast(q){
 if(!q.On)return []
 let t=data.Stamp,at=[]
 if(q.Kind==='interval'){
 if(!Number.isInteger(q.Minutes)||q.Minutes<1||q.Minutes>10080)return []
 const k=Object.keys(schedules).find(k=>draft.Schedule[k]===q)
 const saved=k&&basePrefs.Schedule?.[k]
 const mode=k==='Check'&&draft.Schedule.Bundle?'full':k?.toLowerCase()
 const next=saved?.Kind==='interval'&&saved.Minutes===q.Minutes&&saved.On?latest.Next?.find(n=>n.Mode===mode)?.At:0
 return [0,1,2].map(i=>(next||t+60*q.Minutes)+i*60*q.Minutes)
 }
 const d=new Date((t+28800)*1000).getUTCDay(),start=Math.floor((t+28800)/86400)*86400-28800
 for(let i=0;i<=21&&at.length<3;i++){
  if(q.Kind==='weekly'&&!arr(q.Days).includes((i+d)%7))continue
  for(const time of [...q.Times].sort()){
   let [h,m]=time.split(':').map(Number),v=start+i*86400+h*3600+m*60
   if(v>t)at.push(v)
  }
 }
 return at.slice(0,3)
}
let planOpen=''
const planTime=(k,q)=>q.Kind==='interval'?'每隔 '+q.Minutes+' 分钟':(q.Kind==='daily'?'每天 ':'周'+arr(q.Days).map(i=>week[i]).join('、')+' ')+q.Times.join(' / ')
function planEditor(p){
 const a=p.Schedule
 return `<div class="note intro">按北京时间执行。编辑计划可选择每天、每周或固定间隔，预览接下来三次执行时间。同批任务先刷新来源，重复频道只检测一次。</div>
 <div id="planning"><div class="planRow planHeading"><span>更新任务</span><span>执行范围</span><span>执行时间</span><span>下次执行</span><span>状态</span><span></span></div>${Object.entries(schedules).map(([k,t])=>{
 const q=a[k],times=forecast(q),scope=k==='Mine'?(q.Libraries?.length?q.Libraries.length+' 个频道库':'全部库'):k==='Check'?(a.Bundle?'含来源和节目单':'已有候选'):'已启用来源'
 return `<div data-plan="${k}"><div class="planRow"><b>${t}</b><small>${scope}</small><span>${esc(planTime(k,q))}</span><small>${q.On?stamp(times[0],true):'已关闭'}</small>${box('on'+k,'启用',q.On)}${act('plan',planOpen===k?'收起':'编辑','link',k)}</div>
 ${planOpen===k?`<div class="planEdit">
 ${k==='Check'?box('bundle','沿用全量组合 · 依次更新直播源、节目单和全部频道',a.Bundle):''}
 ${k==='Mine'?'<p>不选则包含全部库，重复频道只检测一次。</p><div class="choices">'+libBoxes('planlib',arr(q.Libraries))+'</div>':''}
 ${field('执行规则',select('kind',{daily:'每天',weekly:'每周',interval:'每隔一段时间'},q.Kind))}
 ${q.Kind==='interval'?field('间隔（分钟）',input('minutes',q.Minutes,'','number','min="1" max="10080"')):(q.Kind==='weekly'?'<div class="choices">'+week.map((d,i)=>box('weekday'+i,'周'+d,arr(q.Days).includes(i),'data-weekday value="'+i+'"')).join('')+'</div>':'')+'<div class="choices">'+q.Times.map((x,i)=>'<div class="row">'+input('time'+i,x,'','time','data-time')+act('delTime','移除','link',i,q.Times.length===1)+'</div>').join('')+act('addTime','＋ 添加时刻','','',q.Times.length>=12)+'</div>'}
 <p id="future">${futureText(q)}</p></div>`:''}</div>`
 }).join('')}
 <div class="planRow"><b>复检重点频道</b><small>${p.Focus.length} 个频道</small><span id="focusPeriod">正常 ${a.Every} / 失效 ${a.Retry} 分钟</span><small>${a.FocusOn?'按各台上次检测':'已关闭'}</small>${box('focusOn','启用',a.FocusOn)}${act('plan',planOpen==='Focus'?'收起':'编辑','link','Focus')}</div>
 ${planOpen==='Focus'?'<div class="formgrid">'+field('正常间隔（分钟）',input('every',a.Every,'','number'))+field('失效重试（分钟）',input('retry',a.Retry,'','number'))+'</div>':''}</div>`
}
function futureText(q){
 if(!q.On)return '计划已关闭'
 const times=forecast(q)
 return times.length?'按当前时间预览　'+times.map(t=>stamp(t,true)).join('、'):'请补全执行规则'
}
function protection(p){
 return `<div class="block" id="protect"><h3>播放期间暂停常规更新</h3>${box('hold','有电视观看时让出带宽',p.Protection.Hold)}
 <p>通过 NAS 代理观看时暂停常规更新，最后一次有效媒体传输结束约 45 秒后继续。后台试播和播放器直连不触发暂停，节目单仍可更新。</p></div>`
}
function wirePrefs(){
 const a=draft.Schedule
 if($('planning'))$('planning').oninput=e=>{
  const el=e.target,k=el.closest('[data-plan]')?.dataset.plan,q=a[k]
  if(el.id==='focusOn')a.FocusOn=el.checked
  else if(el.id==='every'||el.id==='retry')a[el.id==='every'?'Every':'Retry']=+el.value
  else if(el.id==='on'+k)q.On=el.checked
  else if(el.id==='kind'){q.Kind=el.value;if(q.Kind==='weekly'&&!q.Days?.length)q.Days=[1,2,3,4,5]}
  else if(el.id==='minutes')q.Minutes=+el.value
  else if(el.id==='bundle')a.Bundle=el.checked
  else if(el.hasAttribute('data-weekday'))q.Days=chosen('weekday').map(Number)
  else if(el.hasAttribute('data-planlib'))q.Libraries=chosen('planlib')
  else if(el.hasAttribute('data-time'))q.Times=[...$('planning').querySelectorAll('[data-time]')].map(x=>x.value)
  changed()
  if(el.id==='kind'||el.type==='checkbox')preferences()
  else if(q){
   const row=el.closest('[data-plan]').querySelector('.planRow')
   row.children[2].textContent=planTime(k,q)
   row.children[3].textContent=q.On?stamp(forecast(q)[0],true):'已关闭'
   $('future').textContent=futureText(q)
  }else if($('focusPeriod'))$('focusPeriod').textContent='正常 '+a.Every+' / 失效 '+a.Retry+' 分钟'
 }
 if($('hold'))$('hold').oninput=()=>{draft.Protection.Hold=on('hold');changed()}
}
async function saveGroup(){
 const {LAN,Times,...p}=copy(draft),a=p.Schedule
 if(prefTab==='订阅与网络'&&LAN!==basePrefs.LAN&&!confirm('电视可能需要重新填写 NAS 地址，确认修改？'))return
 if(!p.Focus.length)p.Focus=null; if(prefTab==='自动更新'){for(const q of Object.keys(schedules).map(k=>a[k])){if(q.Kind!=='interval'&&new Set(q.Times).size!==q.Times.length)throw Error('同一任务的执行时刻不能重复')}}
 if(!basePrefs.Schedule&&JSON.stringify(a)===JSON.stringify(calendar(basePrefs))&&prefTab!=='自动更新')p.Schedule=null
 if(p.Schedule){
  a.Inherit=arr(a.Inherit).filter(id=>byId(arr(p.Focus),id))
  for(const w of arr(p.Focus))if(a.Inherit.includes(w.ID)){w.Every=a.Every;w.Retry=a.Retry}
  p.Auto=a.Check.On;p.GuideAuto=a.Guide.On;p.GuideTime=a.Guide.Times[0]
 }
 await save({Op:'policy',Base:basePrefs,Policy:p,Times:a.Check.Times,LAN},()=>{dirty=false;draft=null})
 await activity()
 if(!dirty&&view==='prefs'&&prefTab==='自动更新')preferences()
}
let province='广东'
const provinces='北京 天津 上海 重庆 河北 河南 云南 辽宁 黑龙江 湖南 安徽 山东 新疆 江苏 浙江 江西 湖北 广西 甘肃 山西 内蒙古 陕西 吉林 福建 贵州 广东 青海 西藏 四川 宁夏 海南'.split(' ')
const cities={广东:'广州 韶关 深圳 珠海 汕头 佛山 江门 湛江 茂名 肇庆 惠州 梅州 汕尾 阳江 河源 清远 东莞 中山 潮州 揭阳 云浮',浙江:'杭州 宁波 温州 嘉兴 湖州 绍兴 金华 衢州 舟山 台州 丽水',江苏:'南京 苏州 无锡 常州 南通 连云港 淮安 徐州 扬州 盐城 镇江 泰州 宿迁',福建:'福州 厦门 泉州 漳州 莆田 宁德 三明 龙岩 南平'}
function areaOptions(){
 const list=draft.Local.split('\n'),a=[province,...(cities[province]?.split(' ')||[])],q=val('areaSearch')
 $('areaOptions').innerHTML=select('province',provinces,province)+(q?[...provinces,...Object.values(cities).join(' ').split(' ')].filter(x=>x.includes(q)):a).map((x,i)=>box('city'+i,x===province?'全省 · '+x:x,list.includes(x),'data-city="'+x+'"')).join('')
}
function changeArea(){
 const set=new Set(draft.Local.split('\n').filter(Boolean))
 for(const e of document.querySelectorAll('[data-city]'))pick(set,e.dataset.city,e.checked)
 draft.Local=$('pLocal').value=[...set].join('\n');changed()
}
function libBoxes(key,ids){return libraries.map(l=>box(key+l.ID,l.Name,ids.includes(l.ID),'data-'+key+' value="'+l.ID+'"')).join('')||'<small>暂无频道库</small>'}

document.addEventListener('input',e=>{
 const el=e.target
 if(el.id==='srcText')detectLAN()
 if(el.closest('#logFilters'))showLogs()
 if(el.dataset.inherit){
  const a=draft.Schedule,w=draft.Focus[+el.dataset.inherit],set=new Set(a.Inherit)
  pick(set,w.ID,el.checked);a.Inherit=[...set]
  if(el.checked){w.Every=a.Every;w.Retry=a.Retry}
  changed();preferences()
 }
})
document.addEventListener('change',e=>{
 const k=e.target.id
 if(k==='upload')detectLAN()
 if(k==='province'){province=val(k);$('areaSearch').value='';areaOptions()}
 if(k==='range'){windowSize=+val(k);pointAt=0;monitor()}
 if(k==='localDays')localRows()
 if(e.target.matches('[data-jobmode]'))updateJobChoices()
})
async function extraAction(op,v){
 switch(op){
 case 'columns':modal('自定义字段 · '+(mobile()?'手机':'桌面'),'<p>勾选、频道名称和行操作始终显示，选择只保存在本浏览器。点击台标可换图，点击频道 ID 可复制。</p><div class="formgrid">'+columnNames.map((x,i)=>box('col'+i,x,columns().includes(i),'data-column value="'+i+'"')).join('')+'</div><div class="end">'+act('resetColumns','恢复默认')+act('applyColumns','应用','primary')+'</div>');break
 case 'resetColumns':case 'applyColumns':localStorage.setItem(colKey(),JSON.stringify(op==='resetColumns'?defaultCols():chosen('column').map(Number)));close();renderTable();break
 case 'part':detailTab=v;setPart();break
 case 'program':case 'liveDetail':if($('modal').open)close();await detail(v);detailTab=op==='program'?'节目单':op==='liveDetail'?'线路管理':'概览';setPart();break
 case 'mark':return marks(v)
 case 'chooseMark':case 'uploadMark':{
 const file=$('markFile').files[0],upload=op==='uploadMark'
 if(upload&&(!file||file.size>3145728))throw Error('请选择 3 MB 以内的 PNG 或 JPEG')
 await api('marks',{Op:'save',ID:$('markID').textContent,Key:upload?'upload':v,Data:upload?await readFile(file):null});close();await sync();toast('已更新台标');break
 }
 case 'mapGuide':return mapGuide()
 case 'pickCover':refreshCover(v);break
 case 'subDownload':return fetchSub(v)
 case 'plan':planOpen=planOpen===v?'':v;preferences();break
 case 'delTime':case 'addTime':{const times=draft.Schedule[planOpen].Times;if(op==='delTime')times.splice(+v,1);else times.push('12:00');changed();preferences();break}
 case 'resetGroup':if(confirm('重置本组设置？保存后生效。')){
 const init=initialPrefs()
 if(prefTab==='自动更新')init.Schedule.Inherit=draft.Schedule.Inherit
 for(const k of prefGroups[prefTab])draft[k]=init[k]
 if(prefTab==='重点频道')draft.Schedule.Inherit=init.Schedule.Inherit
 changed();preferences()
 }break
 case 'tasks':taskMenu();await activity();break
 case 'execute':await executeJobs();break
 case 'resume':await api('resume',{});return activity()
 case 'retry':{
 const l=arr(latest.Recent||latest.Logs||data.Logs).find(x=>x.Task===v&&x.Kind==='任务')
 if(l&&confirm('重新执行 '+l.Name+' '+scopeName(l)+'？'))await run(l.Mode,l.Target,['mine','batch'].includes(l.Mode)?l.Target.split(',').filter(Boolean):[])
 break
 }
 case 'session':session=v;pointAt=0;monitor();break
 case 'seek':pointAt=+v;windowSize=10;monitor();$('chart')?.scrollIntoView({block:'center'});break
 case 'live':pointAt=0;return activity()
 case 'channelLog':case 'sessionLog':case 'jobLog':return localLog(({channelLog:'channel',sessionLog:'session',jobLog:'task'})[op],v)
 case 'copyLocal':return action('copy',$('localLogs').innerText)
 case 'refreshLog':await activity(true);if(view==='logs')showLogs(logNumber);break
 case 'logGroup':logGroup=v;showLogs();break
 case 'logMore':$('logExtra').hidden=!$('logExtra').hidden;break
 case 'clearLog':logGroup='全部';logPage();break
 case 'eventInfo':{
  const e=results[+v],summary=recordText(e)
  modal('事件详情 · '+e.Kind,'<div class="note">'+esc(summary)+'</div><div class="end">'+act('copy','复制脱敏摘要','',summary)+act('close','关闭','primary')+'</div>')
  break
 }
 case 'saveLog':{const a=document.createElement('a');a.download='云台-运行摘要.txt';a.href=URL.createObjectURL(new Blob([results.map(recordText).join('\n')],{type:'text/plain'}));a.click();setTimeout(()=>URL.revokeObjectURL(a.href),10000);break}
 }
}

function backupPanel(){
 const row=(title,info,button)=>`<div class="backupRow"><div><h3>${title}</h3><p>${info}</p></div>${button}</div>`
 return `<section class="panel pad prefs"><h2>备份与恢复</h2><div id="pending"></div>
 ${row('导出设置','将已保存的设置和重点频道导出为 JSON 文件，包含待应用的更改。',act('exportPrefs',icon('export')+'导出设置','primary'))}
 ${row('恢复设置','选择此前导出的 JSON 文件，确认后覆盖当前设置和重点频道。',act('importPrefs','选择备份文件'))}
 <input hidden type="file" id="prefsFile" accept=".json,application/json">
 ${row('恢复默认设置','重置所有设置和重点频道，保留直播源、频道库和登录密码。',act('defaults','恢复默认设置','danger'))}
 </section>`
}
function exportPrefs(){
 const file={Format:'LanIPTV.Settings',Version:1,Settings:snapshot()}
 const a=document.createElement('a')
 a.href=URL.createObjectURL(new Blob([JSON.stringify(file,null,2)],{type:'application/json'}))
 a.download='云台IPTV-设置-'+new Date().toISOString().slice(0,10)+'.json'
 a.click()
 setTimeout(()=>URL.revokeObjectURL(a.href),10000)
}
// Require a complete settings snapshot before submitting it to the usual server validation.
function matchesPrefs(value,example){
 if(example===null)return value===null
 if(Array.isArray(example))return value===null||Array.isArray(value)&&value.every(item=>matchesPrefs(item,example[0]))
 if(example&&typeof example==='object')return value&&typeof value==='object'&&!Array.isArray(value)&&
  Object.keys(value).length===Object.keys(example).length&&Object.keys(example).every(k=>matchesPrefs(value[k],example[k]))
 return typeof value===typeof example
}
async function restorePrefs(settings,title){
 const {LAN,Times,...Policy}=settings
 const warning=LAN===basePrefs.LAN?'':'\nNAS 播放地址将改变，电视可能需要更新订阅。'
 if(!confirm(title+'？\n将覆盖全部设置和重点频道，缩短保留期限可能清理过期记录。'+warning))return
 await save({Op:'policy',Base:basePrefs,Policy,Times,LAN},()=>{draft=null;dirty=false})
}
document.addEventListener('change',async e=>{
 if(e.target.id!=='prefsFile')return
 const input=e.target,file=input.files[0]
 input.value=''
 if(!file)return
 try{
  let backup
  try{backup=JSON.parse(await file.text())}catch{throw Error('无法读取备份，请选择导出的 JSON 文件')}
  if(!input.isConnected)return
  const settings=backup?.Settings,example=initialPrefs()
  // Older v1 backups include retired fields. Keep strict validation for the rest.
  const protection=settings?.Protection
  if(protection&&typeof protection==='object'){
   for(const key of ['Manual','Enhanced','Stall','Seconds','Window','Count'])delete protection[key]
  }
  if(settings?.Schedule===null)example.Schedule=null
  else for(const k of Object.keys(schedules))Object.assign(example.Schedule[k],{Days:[0],Libraries:['']})
  if(backup?.Format!=='LanIPTV.Settings'||backup.Version!==1||!matchesPrefs(settings,example)||
     !Array.isArray(settings.Times))throw Error('备份版本不兼容或设置不完整')
  await restorePrefs(settings,'从「'+file.name+'」恢复设置')
 }catch(err){toast(err.message)}
})
