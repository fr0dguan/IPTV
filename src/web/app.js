'use strict';
const $=id=>document.getElementById(id), esc=s=>String(s??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]))
const paths={grid:'M3 3h7v7H3zM14 3h7v7h-7zM3 14h7v7H3zM14 14h7v7h-7z',check:'M3 12l6 6L21 5',list:'M10 6h11M10 12h11M10 18h11M3 6l1 1 2-2M3 12l1 1 2-2M3 18l1 1 2-2',settings:'M3 6h6m4 0h8M3 18h11m4 0h3M3 12h2m4 0h12M9 4h4v4H9zM5 10h4v4H5zM14 16h4v4h-4z',logout:'M10 3H4v18h6M10 12h11m-5-5 5 5-5 5',export:'M12 3v12m-5-5 5 5 5-5M4 16v5h16v-5',search:'M18 10.5a7.5 7.5 0 1 1-15 0 7.5 7.5 0 0 1 15 0ZM16 16l5 5',refresh:'M20 11a8 8 0 0 0-14-5L3 9m0-6v6h6M4 13a8 8 0 0 0 14 5l3-3m0 6v-6h-6',next:'M9 5l7 7-7 7',close:'M6 6l12 12M18 6 6 18',copy:'M9 9h12v12H9zM15 6V3H3v12h3',stop:'M5 5h14v14H5z'}
const icon=k=>'<svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="'+paths[k]+'"/></svg>'
document.querySelectorAll('[data-i]').forEach(e=>e.outerHTML=icon(e.dataset.i))
let data, view='all', group='全部', page=1, sel=new Set(), filtered=[], selectedID, timer,dirty=false,loading=false
const stamp=(v,day=false)=>v?new Date(v*1000+28800000).toISOString().slice(day?5:11,16).replace('T',' '):'—'
const act=(op,label,cl='',val='',off=false)=>`<button type="button" class="${cl}" data-act="${op}" data-val="${esc(val)}" ${off?'disabled':''}>${label}</button>`
const tag=s=>`<span class="tag ${({'可用':'good','成功':'good','偏慢':'slow','不可用':'bad','缺源':'bad'})[s]||''}">${esc(s)}</span>`
const chname=c=>`<div class="channel"><span class="logo"><img src="/logo/${c.ID}.png" alt=""></span>${esc(c.Name)}</div>`
function toast(message){let e=$('toast');($('modal').open?$('modal'):drawer.open?drawer:document.body).appendChild(e);e.textContent=message;e.hidden=false;clearTimeout(timer);timer=setTimeout(()=>e.hidden=true,3000)}
let proof=""
async function api(name,body,retry=true){
 if(body&&!proof&&retry)proof=(await api('guard')).proof
 const res=await fetch('/api/'+name,{mode:'same-origin',credentials:'same-origin',cache:'no-store',method:body?'POST':'GET',headers:{'X-LanIPTV':'1','Content-Type':'application/json'},body:body?JSON.stringify(proof?{...body,_proof:proof}:body):undefined})
 const d=await res.json().catch(()=>{throw Error('未收到接口响应，请检查代理是否转发 /api/ 路径')})
 if(body&&retry&&res.status===403&&d.code==='proof_required'){
  proof=(await api('guard')).proof
  return api(name,body,false)
 }
 if(!res.ok){
 if(res.status===401){
 if(name==='state')showSetup(!!d.setup)
 $('shell').hidden=true;$('login').hidden=false;document.querySelectorAll('dialog[open]').forEach(x=>x.close());data=null}
 throw Error(d.error||'请求失败')
 }return d
}

const han=s=>s.replace(/[臺電視無綫線聞鳳資訊國華東衛綜藝劇樂門體財經灣亞語愛龍歡黃戲時風黨頻緯紀錄雲賽＋]/g,x=>'台电视无线线闻凤资讯国华东卫综艺剧乐门体财经湾亚语爱龙欢黄戏时风党频纬纪录云赛+'['臺電視無綫線聞鳳資訊國華東衛綜藝劇樂門體財經灣亞語愛龍歡黃戲時風黨頻緯紀錄雲賽＋'.indexOf(x)])
const pages={all:'频道库',mine:'我的频道',sources:'直播源',monitor:'播放监控',logs:'运行日志',prefs:'设置中心'}
const sizes=[10,25,50,100]
let size=25
try{const saved=Number(localStorage.getItem('channelPageSize'));if(sizes.includes(saved))size=saved}catch{}
let basePrefs
const snapshot=()=>({...(data.Pending||data.Policy),Times:data.Settings.Times,LAN:data.Settings.LAN})
const copy=v=>JSON.parse(JSON.stringify(v))
paths.signal='M2 9a15 15 0 0 1 20 0M5 13a10 10 0 0 1 14 0M9 17a5 5 0 0 1 6 0M12 21v-1'
const val=id=>$(id)?.value||'', on=id=>!!$(id)?.checked, arr=a=>a||[], txt=(v,f='—')=>esc(v||f)
const opt=(a,v)=>Object.entries(Array.isArray(a)?Object.fromEntries(a.map(i=>[i,i])):a).map(([k,t])=>`<option value="${esc(k)}" ${k==v?'selected':''}>${esc(t)}</option>`).join('')
const select=(id,a,v)=>`<select id="${id}" aria-label="${esc(Object.values(a)[0])}">${opt(a,v)}</select>`
const input=(id,v='',place='',type='text',ext='')=>`<input type="${type}" id="${id}" value="${esc(v)}" placeholder="${esc(place)}" ${ext}>`
const field=(label,html)=>`<label class="field"><span>${label}</span>${html}</label>`
const box=(id,label,b,attrs='')=>`<label class="box"><input type="checkbox" id="${id}" ${b?'checked':''} ${attrs}>${esc(label)}</label>`
const area=(id,v,place)=>`<textarea id="${id}" rows="4" placeholder="${esc(place)}">${esc(v)}</textarea>`
const title=t=>`<div class="title"><h2>${esc(t)}</h2>${act('close',icon('close')+'<span class="sr">关闭</span>','close')}</div>`
const foot=(a,t)=>`<div class="end">${act('close','取消')}${act(a,t,'primary')}</div>`
const bytes=n=>n?((n/1048576).toFixed(1)+' MB'):'—'
const speed=r=>r?.Speed?esc(r.Speed)+' <small>Mbps</small>':'—'
const tabs=(a,k,op)=>`<div class="tabs">${a.map(t=>act(op,t,t===k?'active':'',t)).join('')}</div>`
let lib='',sourcesTab='直播源',prefTab='自动更新',draft,srcSel=new Set(),members=new Set(),filters={},channels={},libraries=[],map={},more=false,addIDs=[],player,detailInfo,activeDay,days=7,editID,editEntry,sourceForm,prepared=[],inspectRows=[],dragID,seq=0
const known=id=>channels[id]||{ID:id,Name:'已移除',Group:'—',Status:'缺源',Routes:[]}
const focus=id=>arr((data.Pending||data.Policy).Focus).some(x=>x.ID===id)
$('modal').onclose=()=>{$('export').innerHTML=''}
const close=()=>{if($('modal').open)$('modal').close();else $('drawer').close()}
const modal=(t,h)=>{$('export').innerHTML=title(t)+h;if(!$('modal').open)$('modal').showModal()}
const empty=t=>`<div class="empty">${esc(t)}</div>`
const getLib=id=>libraries.find(l=>l.ID===id)
const count=l=>Object.values(data.States[l.ID]||{}).filter(s=>['可用','偏慢'].includes(s)).length
const active=()=>getLib(lib)

async function sync(force=true){
 const n=++seq, d=await api('state')
 if(n!==seq)return
 let was=data?.Job.Running,phase=data?.Job.Title
 data=d;libraries=arr(d.Libraries);libraries.forEach(l=>l.Items??=[])
 channels=Object.fromEntries(d.Channels.map(c=>[c.ID,c]));map={}
 for(let l of libraries)for(let e of l.Items)(map[e.ID]??=[]).push(l)
 $('login').hidden=true;$('shell').hidden=false
 if(lib&&!active())lib=''
 if(filters.joined?.startsWith('lib:')&&!getLib(filters.joined.slice(4)))delete filters.joined
 if(drawer.open&&selectedID&&drawer.querySelector('[data-act=focus]'))drawer.querySelector('[data-act=focus]').innerHTML=focusText(selectedID)
 if(force||was&&!d.Job.Running){
  if(!force&&(dirty||view==='monitor'||view==='logs')){updateHead();refreshNotice()}
  else if(!force&&view==='all'){updateHead();renderTable()}
  else render()
  if($('drawer').open&&selectedID&&!player&&force)await detail(selectedID)
 }
 else if(d.Job.Running){updateHead();if($('pending'))refreshNotice();if(view==='all'&&!drawer.open&&!$('modal').open)renderTable();if(view==='sources'&&phase!==d.Job.Title)sources()}
}
function render(){
 updateHead()
 if(view==='all')browse()
 if(view==='mine')mine()
 if(view==='sources')sources()
 if(view==='prefs'){if(!dirty)draft=null;preferences()}
 if(view==='monitor'||view==='logs')overview()
}
async function save(body,after=()=>{},redraw=true){
 let msg=await api('manage',body)
 after();if(redraw)await sync();toast(msg)
}
async function run(Mode,ID='',IDs=[],Enabled=false){await api('run',{Mode,ID,IDs,Enabled});await sync(!dirty);await activity();toast('已提交任务，可在任务中心查看')}
function navigate(k){
 if(dirty&&!confirm('设置尚未保存，放弃修改？'))return
 draft=null;dirty=false;prefTab='自动更新';window.scrollTo(0,0)
 view=k;lib='';pointAt=0;members.clear();srcSel.clear();render()
}
function browse(){
 const fs=(id,opts,label)=>'<select id="'+id+'" aria-label="'+label+'"><option value="">'+label+'</option>'+opt(opts,filters[id])+'</select>' 
 $('page').innerHTML=`<div id="group"></div><section class="panel" id="library"><div class="tools" id="filters">
 <div class="search">${icon('search')}${input('search',filters.search,'搜索频道、ID、别名或在播节目','search')}</div>
 ${fs('status',['可用','偏慢','不可用','待检测','缺源','检测中','已过滤'],'全部状态')}
 ${fs('sort',['可用优先','速度最快','线路最多','最近检测','稳定优先','清晰度优先'],'默认排序')}
 ${act('more',icon('settings')+(more?'收起筛选':'更多筛选'),more?'active':'')}
 <div class="spacer"></div>${act('duplicates','重复频道')}${act('columns',icon('grid')+'自定义字段')}
 <div class="extra" ${more?'':'hidden'}>${fs('genre',data.Types,'全部类型')}${fs('origin',Object.fromEntries(data.Inputs.filter(x=>!x.Guide).map(x=>[x.ID,x.Name])),'全部来源')}
 ${fs('quality',['2160','1080','720'],'最低分辨率')}${fs('ip',['IPv4','IPv6'],'全部网络')}
 ${fs('guide',['有节目单','无节目单'],'节目单')}${fs('logo',['有台标','无台标'],'台标')}
 ${fs('joined',{any:'已入任意库',none:'未入任何库',...Object.fromEntries(libraries.map(l=>['lib:'+l.ID,l.Name]))},'所属频道库')}${fs('focus',['已关注','未关注'],'关注状态')}${act('resetSearch','重置','link')}</div></div>
 <div class="tablewrap"><table><thead><tr><th><input type="checkbox" id="all" title="勾选全部筛选结果"></th><th id="colAnchor" hidden></th>
</tr></thead><tbody id="rows"></tbody></table></div><footer id="pager"></footer></section><div id="selection"></div>`
 renderTable()
}
function pageTo(n){
 const total=view==='logs'?Math.ceil(results.length/logSize):Math.ceil(filtered.length/size)
 if(total===0&&view==='logs')return renderLogRows(1)
 if(!Number.isInteger(n)||n<1||n>total){toast('请输入 1 至 '+total+' 的页码');return}
 if(view==='logs')renderLogRows(n)
 else{page=n;renderTable()}
 window.scrollTo(0,0)
}
function pager(total,count,page,size,sizes,unit,kind=''){
 const at=(n,t=n,off=false)=>act('page',t,n===page?'active':'',n,off)
 const ns=Array.from({length:total},(_,i)=>i+1).filter(n=>total<=9||n===1||n===total||Math.abs(n-page)<=2)
 const buttons=ns.map((n,i)=>(i&&n-ns[i-1]>1?'<span>…</span>':'')+at(n)).join('')
 const html=`<span>共 ${count} ${unit}${kind}${count?' · 第 '+((page-1)*size+1)+'–'+Math.min(page*size,count)+' '+unit:''}</span>
 <div class="row wrap"><label>每页 ${select('pageSize',sizes,size)} ${unit}</label>
 ${count?`${at(page-1,'上一页',page<=1)}<div class="pages">${buttons}</div>${at(page+1,'下一页',page===total)}
 <label>跳至 <input id="pageJump" inputmode="numeric" aria-label="跳转页码" placeholder="${page}"> / ${total} 页</label>${act('jump','前往')}`:''}</div>`
 const key=[count,page,size].join('/')
 if($('pager').dataset.key!==key){
  $('pager').dataset.key=key;$('pager').innerHTML=html
  $('pager').querySelector('.active')?.setAttribute('aria-current','page')
 }
}
function renderTable(){
 const focused=document.activeElement,selected=focused?.dataset.pick
 const activeRow=focused?.closest('#rows [data-id]')?.dataset.id
 const last=focused?.closest('td')?.cellIndex

 const f=filters,has=(k,v)=>!f[k]||f[k]===v
 let q=han(String(f.search||'')).toLowerCase().replace(/[\s-]/g,'')
 let a=data.Channels.filter(c=>(f.status?c.Status===f.status:!c.Reason)&&has('genre',c.Type)&&(!f.origin||arr(c.Sources).includes(f.origin))&&(!f.quality||c.Routes.some(r=>r.Height>=+f.quality))&&(!f.ip||c.Routes.some(r=>r.IP===f.ip))&&has('focus',focus(c.ID)?'已关注':'未关注')&&has('guide',c.Guide?'有节目单':'无节目单')&&has('logo',c.Logo?'有台标':'无台标')&&libraryMatches(c.ID)&&(!q||han([c.Name,...arr(c.Aliases),c.ID,c.ShortID,...arr(c.Previous),c.Now].join(' ')).toLowerCase().replace(/[\s-]/g,'').includes(q)))
 const exact=f.search?.trim().toLowerCase()
 if(exact&&a.some(c=>c.ShortID===exact||c.ID===exact||arr(c.Previous).includes(exact)))a=a.filter(c=>c.ShortID===exact||c.ID===exact||arr(c.Previous).includes(exact))
 let groups=['全部',...data.Groups.filter(x=>arr(data.Policy.Groups).includes(x)||a.some(c=>c.Group===x))]
 if(!groups.includes(group))group='全部'
 $('group').innerHTML=groups.map(k=>act('group',esc(k)+' <small>'+ (k==='全部'?a.length:a.filter(c=>c.Group===k).length)+'</small>',group===k?'active':'',k)).join('')
 filtered=a.filter(c=>group==='全部'||c.Group===group)
 const rank=c=>({'可用优先':({'可用':3,'偏慢':2,'检测中':1})[c.Status],'速度最快':c.Routes[0]?.Speed,'线路最多':c.Routes.length,'最近检测':c.At,'稳定优先':c.Routes[0]?.OK/c.Routes[0]?.Total,'清晰度优先':c.Routes[0]?.Height})[f.sort]||0
 if(f.sort)filtered.sort((a,b)=>rank(b)-rank(a))
 let max=Math.max(1,Math.ceil(filtered.length/size));page=Math.max(1,Math.min(page,max))
 tableRows()
 $('all').checked=!!filtered.length&&filtered.every(c=>sel.has(c.ID));$('all').indeterminate=!$('all').checked&&filtered.some(c=>sel.has(c.ID))
 $('all').title='全选筛选结果（'+filtered.length+'）'
 $('all').setAttribute('aria-label',$('all').title)
 pager(max,filtered.length,page,size,sizes,'个','频道')
 if(activeRow){
  const row=Array.from($('rows').rows).find(x=>x.dataset.id===activeRow)
  row?.cells[last]?.querySelector(selected?'input':'button')?.focus({preventScroll:true})
 }
 $('selection').innerHTML=sel.size?`<b>已勾选 ${sel.size} 个频道</b>${act('clear','取消选择','link')}<div class="spacer"></div>${act('export',icon('export')+'导出频道')}${act('add','保存到频道库','primary')}`:''
}
function add(ids){
 addIDs=ids
 modal('保存到频道库',`<p>将 ${ids.length} 个频道追加到所选频道库，自动跳过重复项。</p><div class="block scroll">${libraries.map(l=>box('b'+l.ID,l.Name+' · '+l.Items.length,false,'data-target="'+l.ID+'"')).join('')}</div>${field('或同时新建频道库',input('addName','','输入新频道库名称'))}${foot('addSave','保存')}`)
}
function mine(){
 const l=active()
 if(l){
 $('page').innerHTML=`<div class="crumb">${act('back','‹ 所有频道库','link')}<span>/</span><strong>${esc(l.Name)}</strong></div>
 <div class="panel"><div class="tools"><div><h2>${esc(l.Name)}</h2><p>${l.Items.length} 个频道 · ${count(l)} 个可播放 · ${txt(l.Note,'拖动可调整频道顺序')}</p></div><div class="spacer"></div>${act('edit','设置','',l.ID)}${act('testLib','检测','',l.ID)}${act('export',icon('export')+'订阅与下载','primary',l.ID)}</div>
 <div class="strip">${box('membersAll','全选',l.Items.length>0&&l.Items.every(e=>members.has(e.ID)))}${act('remove','移除所选 '+members.size,'danger','',!members.size)}<div class="spacer"></div><small>${l.Override?'独立质量条件':'继承全局质量条件'}</small></div>
 ${l.Items.map((e,i)=>`<div class="member" draggable="true" data-move="${e.ID}"><span class="grip">⠿</span>${box('m'+e.ID,'',members.has(e.ID),'data-member="'+e.ID+'"')}<small>${txt(e.Number,i+1)}</small><button class="link" data-act="detail" data-val="${e.ID}">${chname({...known(e.ID),Name:e.Name||known(e.ID).Name})}</button>${tag(data.States[l.ID][e.ID])}<span class="dim">${txt(e.Group||known(e.ID).Group)}</span><div class="spacer"></div><div class="row compact">${['置顶','上移','下移','置底'].map((k,j)=>act('move',k,'link',e.ID+':'+j,j<2?!i:i===l.Items.length-1)).join('')}${act('entry','编辑','link',e.ID)}${act('remove','移除','link danger',e.ID)}</div></div>`).join('')||empty('请在频道库勾选频道，再选择「保存到频道库」')}</div>`;return
 }
 $('page').innerHTML=`<div class="cards">${libraries.map((l,i)=>`<article class="panel card" data-lib="${l.ID}"><div class="title"><div class="mini">${cover(l)}</div><div class="spacer"></div>${act('up','↑','link',l.ID,i===0)}${act('down','↓','link',l.ID,i===libraries.length-1)}</div>
 <h2>${esc(l.Name)} ${icon('next')}</h2><p>${txt(l.Note,l.ID===data.Default?'兼容旧版订阅地址':'更新于 '+stamp(l.Updated,true))}</p>
 ${outputBadges(l)}
 <div class="row stack">${uniqueMarks(l).map(e=>logo(e.ID)).join('')||(l.Items.length?'<small>暂无可用台标</small>':'<small>空频道库</small>')}</div>
 <div class="row"><strong>${l.Items.length} 个频道</strong><div class="spacer"></div>${tag(count(l)+' 个可播放')}</div>
 <div class="row ops">${act('edit','设置','link',l.ID)}${act('clone','复制','link',l.ID)}${act('delete','删除','link danger',l.ID)}<div class="spacer"></div>${act('export',icon('export')+'订阅与下载','',l.ID)}</div></article>`).join('')}</div>`+(!libraries.length?empty('点击「新建频道库」，或在频道库勾选频道后保存'):'')
}
function editLib(id){
 editID=id;let l=getLib(id)||{Include:true}
 libEditor(l,id)
}
async function editItems(items,after){
 let l=active();await save({Op:'edit',ID:l.ID,Library:{...l,Items:items}},after)
}
function moveItem(id,index){
 let a=active().Items.slice(),i=a.findIndex(e=>e.ID===id)
 if(i<0||index<0||i===index)return
 a.splice(index,0,...a.splice(i,1));return editItems(a)
}


function exportDialog(id){if(id)return subscribe(id)
 modal('导出频道',`<p>临时导出 ${sel.size} 个频道，勾选状态保持不变</p>
 <div class="formgrid" id="exopts">
 ${field('格式',select('format',{m3u:'M3U · 推荐',txt:'TXT'}))}
 ${field('导出范围',select('scope',{all:'全部频道',good:'仅可用',usable:'可用 + 偏慢'},'all'))}
 ${data.FixedBase?field('局域网地址',esc(data.Base)):field('局域网地址',select('ipAddr',data.IPs,data.Settings.LAN||data.Base.split('/')[2]?.split(':')[0]))}
 ${field('频道顺序',select('order',{original:'原有顺序',group:'按分组',name:'按名称'}))}
 ${field('视频传输方式',select('transport',transports))}
 ${field('每频道最多输出线路',select('lineLimit',{0:'全部',...Object.fromEntries(Array.from({length:10},(_,i)=>[i+1,i+1+' 条']))},0))}
 ${field('线路命名',select('split',namesMode))}</div>
 <p id="exportHint"></p>
 <div class="row wrap">${box('exgroup','分组',true)}${box('exlogo','台标',true)}${box('exepg','节目单',true)}</div>
 <div class="note">仅导出有可用线路的频道。下载文件保留当前清单，后续变化需重新下载。</div>
 ${foot('download','下载文件')}`)
 exportLinks()
}
function query(){
 return new URLSearchParams({lines:val('lineLimit'),transport:val('transport'),separate:+val('split'),scope:val('scope'),ip:val('ipAddr'),order:val('order'),group:+on('exgroup'),logo:+on('exlogo'),epg:+on('exepg')}).toString()
}
function exportLinks(){
 $('exlogo').disabled=$('exepg').disabled=val('format')==='txt'
 $('exportHint').textContent=transportHints[val('transport')]
}
const copyLine=(label,url)=>`<div class="line"><div><small>${esc(label)}</small><div class="text" title="${esc(url)}">${esc(url)}</div></div>${act('copy',icon('copy')+'复制','',url)}</div>`
async function download(){
 const fmt=val('format'),url='/api/download'
 let resp=await fetch(url+'?'+query(),{method:'POST',headers:{'Content-Type':'application/json','X-LanIPTV':'1'},body:JSON.stringify({IDs:[...sel],Mode:fmt,_proof:proof|| (await api('guard')).proof})})
 if(!resp.ok)throw Error(resp.status===409?'当前范围没有可导出的线路，请调整范围或视频传输方式':'导出失败，请确认 NAS 内网地址和会话')
 let a=document.createElement('a');a.href=URL.createObjectURL(await resp.blob());a.download='临时频道.'+fmt;a.click();setTimeout(()=>URL.revokeObjectURL(a.href),10000)
}
function stopPlayer(){player?.destroy?.();player=null;let v=$('video');if(v){v.pause();v.removeAttribute('src');v.load()}}
const drawer=$('drawer')
$('modal').onclose=()=>{if(!$('modal').open)$('export').replaceChildren()}
let outside=false
const leftOfDrawer=e=>e.target===drawer&&e.clientX<drawer.getBoundingClientRect().left
drawer.addEventListener('pointerdown',e=>{outside=e.button===0&&leftOfDrawer(e)})
drawer.addEventListener('pointercancel',()=>{outside=false})
drawer.addEventListener('click',e=>{
 if(outside&&leftOfDrawer(e)){e.preventDefault();e.stopPropagation();drawer.close()}
 outside=false
})
$('drawer').onclose=()=>{stopPlayer();selectedID=null;$('detail').innerHTML=''}
function play(k){
 stopPlayer()
 $('preview').hidden=false
 k ||= detailInfo?.Channel.Routes[0]?.Key
 const v=$('video'),u='/live/'+(lib?lib+'/':'')+selectedID+'.m3u8?preview=1'+(k?'&route='+k:'')
 const fail=()=>{if($('video')===v)$('videoMsg').textContent='播放失败，请确认线路状态或使用支持此编码的播放器。'}
 $('videoMsg').textContent='正在连接…';v.onplaying=()=>{if($('video')===v)$('videoMsg').textContent=''};v.onerror=fail
 if(v.canPlayType('application/vnd.apple.mpegurl')){v.src=u;player={}}
 else if(window.Hls?.isSupported()){player=new Hls({enableWorker:false});player.on(Hls.Events.ERROR,(_,e)=>{if(e.fatal)fail()});player.loadSource(u);player.attachMedia(v)}
 else{return fail()}
 v.play().catch(()=>{})
}
function dayKey(n){
 const date=new Date(n*1000+28800000)
 return (date.getUTCMonth()+1)+'月'+date.getUTCDate()+'日'
}
function showPrograms(){
 let shows=arr(detailInfo.Shows).filter(x=>x.Stop>data.Stamp),dates=[...new Set(shows.map(x=>dayKey(x.Start)))]
 if(!dates.includes(activeDay))activeDay=dates[0]
 $('programs').innerHTML=dates.length?tabs(dates,activeDay,'date')+shows.filter(x=>dayKey(x.Start)===activeDay).map(x=>`<div class="line"><small>${stamp(x.Start)} – ${stamp(x.Stop)}</small><div>${esc(x.Title)}${x.Start<=data.Stamp?'<progress max="'+(x.Stop-x.Start)+'" value="'+(data.Stamp-x.Start)+'"></progress>':''}</div></div>`).join(''):'<p>暂无匹配的节目单</p>'
}
function trends(){
 let a=arr(detailInfo.Points).filter(x=>data.Stamp-x.At<=days*86400)
 let sum=k=>a.reduce((s,x)=>s+x[k],0)
 drawTrend(a,sum)
}
async function detail(id){
 if(!id)return
 if(id!==selectedID){activeDay='';detailTab='概览'};let y=drawer.open?drawer.scrollTop:0
 selectedID=id
 let info=await api('detail',{ID:id,Key:lib})
 if(selectedID!==id)return
 detailInfo=info;stopPlayer()
 const c=info.Channel,current=arr(info.Shows).find(x=>x.Start<=data.Stamp&&x.Stop>data.Stamp)
 $('detail').innerHTML=`<div class="title stationHead">${logo(id)}<div><div class="row stationName"><h2>${esc(c.Name)}</h2>${tag(c.Status)}</div><small>${esc(c.Group)} · ${esc(c.Type)}</small>${act('copy',esc(c.ShortID||id)+icon('copy'),'link code',c.ShortID||id)}</div><div class="spacer"></div>${act('close',icon('close')+'<span class="sr">关闭</span>','close')}</div>
 <div class="row wrap block">${act('one','立即检测','',id,false)}${act('focus',focusText(id),'',id)}${act('addOne','加入频道库','',id)}${act('play','▷ 试播','primary','',!c.Routes.length)}${act('channelLog','相关日志','link',id)}</div>
 <div id="preview" hidden><video controls muted playsinline id="video"></video><p id="videoMsg"></p></div>
 <div id="detailTabs"></div><section data-part="概览"><div class="stats"><div><small>候选线路</small><b>${c.Count}</b></div><div><small>${lib?'本库可选':'保留线路'}</small><b>${c.Routes.length}</b></div><div><small>首选速度</small><b>${speed(c.Routes[0])}</b></div></div><p>别名　${arr(c.Aliases).map(esc).join(' / ')||'—'}</p><p>所属频道库　${txt(arr(map[id]).map(l=>l.Name).join('、'),'未加入')}</p>
 ${c.Reason?'<div class="note">'+esc(c.Reason)+'</div>':''}<div class="note">当前首选　${txt(c.Routes[0]?.Source,'暂无已验证线路')}<p>最近检测　${stamp(c.At,true)}　·　本次检测 ${c.Tried} 条</p></div>
 ${!c.Routes.length?'':lib&&getLib(lib)?.Output?.Transport==='direct'?'<p>播放器直连地址见本库的「订阅与下载」。</p>':copyLine('局域网播放地址 · 线路 1',data.Base+'/live/'+(lib?lib+'/':'')+(c.ShortID||id)+'.m3u8?rank=1')}
 ${current?`<div class="note">正在播出　<b>${esc(current.Title)}</b><progress max="${current.Stop-current.Start}" value="${data.Stamp-current.Start}"></progress>${stamp(current.Start)} – ${stamp(current.Stop)}</div>`:''}
 </section><section data-part="线路管理" class="block"><h3>候选 ${c.Count} · 全局保留 ${info.Retained}${lib?' · 本库可选 '+c.Routes.length:''}</h3>
 ${c.Routes.map((r,i)=>`<div class="route"><div class="row"><b>${r.Pinned?'手动首选':i===0?'首选':'备选 '+i}</b>${speed(r)}<div class="spacer"></div>${r.Score} 分</div>
 <p>${esc(r.Source)} · ${esc(r.Host)} · ${txt(r.IP)} · ${txt(r.Protocol,'HLS')}</p>
 <p>${txt(r.Check)} · ${r.Height?r.Width+' × '+r.Height:'分辨率未知'} · ${txt(r.Codec)} · ${txt(r.FPS)} fps · ${txt(r.Audio,'音频未知')}</p>
 <p>延迟 ${r.Latency} ms · ${r.Rate||'—'}× · 成功 ${r.OK}/${r.Total} · ${stamp(r.At,true)}</p>
 ${r.Slow?tag('降级 · '+r.Slow):''}
 <div class="row">${act('play','试播','link',r.Key)}${act(r.Pinned?'unpin':'pin',r.Pinned?'取消首选':'设为首选','link',r.Key)}${act('disableLine','禁用','link danger',r.Key)}</div></div>`).join('')||'<p>暂无已验证线路</p>'}
 <small>检测 ${c.Tried} 条 · 最近成功 ${stamp(c.LastGood,true)}</small><p>${Object.entries(c.Failures||{}).map(([k,n])=>esc(k)+' × '+n).join('　')}</p>
 <details><summary>全部候选及失败原因</summary>${arr(info.Lines).map(x=>`<div class="line"><div>${esc(x.Host)}<small>${esc(x.Source)} · ${txt(x.Error,x.At?'检测通过':'待检测')}</small></div>${act(x.Disabled?'enableLine':'disableLine',x.Disabled?'恢复并检测':'禁用','link',x.Key)}</div>`).join('')}</details></section>
 <section data-part="检测趋势"><div id="trends" class="block"></div></section><section data-part="节目单"><div id="programs" class="block"></div>${guidePanel(info)}</section>`
 trends();showPrograms();setPart();if(!drawer.open)drawer.showModal();drawer.scrollTop=y
}

function sources(){
 let guide=sourcesTab==='节目单',ls=data.Inputs.filter(o=>o.Guide===guide)
 $('page').innerHTML=srcTabs()+(guide?'<div class="note intro"><b>节目单有什么用？</b>　XMLTV 提供节目名称和播出时间，供频道库和电视显示当前、后续节目。只看直播可以停用，不影响播放。匹配错误可在频道详情的「节目单」里修正。</div>':'')+(`<section class="panel"><div class="tools">
 ${box('srcAll','全选',ls.every(o=>srcSel.has(o.ID)))}<small>已选 ${srcSel.size} / ${ls.length}</small><div class="spacer"></div>${act('batch','更新所选','','',!ls.some(o=>srcSel.has(o.ID)&&!o.Off))}${ls.some(o=>srcSel.has(o.ID)&&o.Off)?act('enable','启用所选','',undefined,data.Job.Running):''}${ls.some(o=>srcSel.has(o.ID)&&!o.Off)?act('disable','停用所选','',undefined,data.Job.Running):''}</div>
 ${ls.map(o=>{let st=data.Stats[o.ID]||{};return `<div class="sourceRow"><div class="row">${box('s'+o.ID,'',srcSel.has(o.ID),'data-source="'+o.ID+'"')}<div class="cut"><strong>${esc(o.Name)}</strong><p>${o.Builtin?'内置':o.File?'本地文件':'订阅'} · ${esc(o.Priority)} ${o.Note?' · '+esc(o.Note):''}</p></div></div>
 <div>${tag(o.Off?'停用':st.State||'未更新')}<small>${stamp(st.At,true)}</small>${guide?'<small>最近成功 '+stamp(st.Good,true)+'</small>':''}</div>
 <div>${guide?`匹配 ${st.Count||0} 个频道<small>${st.Programs||0} 个节目</small>`:`${st.Unique||0} 个频道 · ${st.Accepted||0} 条线路<small>保留 ${st.Healthy||0} 条 · 近 24h 通过率 ${st.Tested?Math.round(100*st.Passed/st.Tested)+'%':'—'}</small>`}</div>
 <div class="row compact">${act('inspect','明细','link',o.ID)}${act('batch','更新','link',o.ID,o.Off)}${act('source','编辑','link',o.ID)}${act(o.Off?'enable':'disable',o.Off?'启用':'停用','link',o.ID,data.Job.Running)}${act('sourceMore','更多','link',o.ID)}</div></div>`}).join('')}</section>`)
}
function sourceDialog(id){
 let o=sourceForm=data.Inputs.find(o=>o.ID===id)||{Name:'',Guide:sourcesTab==='节目单',Priority:'普通'}
 let modes=o.Guide?{remote:'HTTPS 订阅',file:'上传文件'}:{remote:'HTTPS 订阅',file:'上传文件',paste:'粘贴 / 单条地址'}
 modal((id?'编辑':'添加')+sourcesTab,(id==='seed'?'<div class="note">离线种子是随安装包提供的只读备用清单，停用后不再参与选线，只可修改名称、备注、优先级及启停状态。自定义内容请另外添加来源。</div>':'')+field('名称',input('srcName',o.Name,'填写名称，多文件可留空使用文件名'))+field('优先级',select('priority',['优先','普通','备用'],o.Priority))+field('备注',input('srcNote',o.Note,'可选，如 广东移动'))+
 (o.ID==='seed'?'':(o.Builtin?'':field('导入方式',select('srcMode',modes,o.File?'file':'remote')))+
 `<div id="remote">${field('订阅地址',input('srcURL',o.URL,'https://…'))}</div>
 <div id="file">${field(o.Guide?'XMLTV · .xml / .xml.gz':'播放列表 · .m3u / .m3u8 / .txt',input('upload','','','file',(id?'':'multiple ')+(o.Guide?'accept=".xml,.gz"':'accept=".m3u,.m3u8,.txt"')))}<p>每个文件不超过 15 MB。${id?'不选择新文件则复用原文件。':''}</p></div>
 <div id="paste">${field('播放列表或单条线路',area('srcText','','翡翠台,https://example.org/live.m3u8'))}</div>
 <div id="trust">${field('允许读取这台内网设备的直播（IP:端口）',input('trustIP',o.Trust,'精确 IP:端口，如 192.168.1.10:8080'))}<p>仅授权该设备的指定端口，还需在线路过滤中允许局域网。这里填源设备，不填 NAS 播放地址。</p></div>
 ${o.Guide?field('手动映射，每行 XMLTV ID=频道名',area('mapping',o.Mapping,'tvb.jade=翡翠台')):''}`)+
 `<div class="end">${id?act('meta','仅保存名称、备注和优先级'):''}${o.ID!=='seed'?act('preview','预览导入','primary'):''}</div>`)
 modeChanged()
}
function modeChanged(){
 let k=val('srcMode')||'remote';for(let i of ['remote','file','paste'])if($(i))$(i).hidden=i!==k
 if($('trust'))$('trust').hidden=k==='remote'||sourceForm.Guide||!sourceForm.Trust;detectLAN()
}
function readFile(file){return new Promise((resolve,reject)=>{let r=new FileReader();r.onload=()=>resolve(r.result.split(',')[1]);r.onerror=()=>reject(Error('文件读取失败'));r.readAsDataURL(file)})}
const sourceValues=()=>({...sourceForm,Name:val('srcName'),Priority:val('priority'),Note:val('srcNote')})
async function preview(){
 let mode=val('srcMode')||'remote',o={...sourceValues(),URL:val('srcURL'),Trust:mode==='remote'?'':val('trustIP'),Mapping:val('mapping'),File:mode!=='remote'}
 let files=mode==='file'?[...$('upload').files]:mode==='paste'?[new Blob([val('srcText')])]:[]
 if(files.length>8)throw Error('单次最多导入 8 个文件')
 if(mode==='paste'&&/^https?:\/\/\S+$/.test(val('srcText').trim())){if(!o.Name)throw Error('单条 URL 请将来源名称填为频道名');files=[new Blob([o.Name+','+val('srcText').trim()])]}
 if(!files.length)files=[null]
 prepared=[]
 for(let f of files){
 if(f?.size>15*1048576)throw Error('单个文件不能超过 15 MB')
 let Name=files.length>1?(o.Name+' '+f.name).trim():o.Name||f?.name
 prepared.push(await api('preview',{Source:{...o,Name},Data:f?await readFile(f):null}))
 }
 inspecting='';inspect(prepared,true)
}
let inspecting='',previewBase,previewRules,editingClass
function inspect(results,save,again=false){
 if(!again){previewBase=copy(snapshot());previewRules=previewBase.Overrides}

 inspectRows=results.flatMap(x=>arr(x.Rows))
 let html=results.map(x=>{let s=x.Stats;return `<div class="note"><strong>${esc(x.Name)}</strong><p>${s.Programs?`匹配 ${s.Unique} 个频道，${s.Programs} 个节目`:`原始 ${s.Count} 条 · ${s.Unique} 个频道 · 通过 ${s.Accepted} 条 · 重复 ${s.Duplicate} 条 · 新增 ${s.New} 个频道 / ${s.Added} 条线路`}</p><small>${Object.entries(s.Reasons||{}).map(([k,v])=>esc(k)+' '+v).join('　')}</small></div>`}).join('')
 modal(save?'导入预览':'来源明细',html+(save&&previewRules!==previewBase.Overrides?'<div class="note">确认导入将同时保存全局分类修正。关闭预览可取消。</div>':'')+input('inspectSearch','','搜索频道、分组、过滤原因','search')+'<div id="classEdit"></div><div id="inspectRows" class="scroll"></div>'+(save?foot('commit','确认导入'):''))
 showInspect();if(save&&!sourceForm.Guide)batchSummary()
}
function showInspect(){
 const q=val('inspectSearch')
 const a=inspectRows.map((x,i)=>({x,i})).filter(({x})=>[x.Name,x.Reason,x.Group,x.Host,x.Original,x.OriginalGroup,x.Type,x.Basis].join(' ').includes(q))
 $('inspectRows').innerHTML='<small>共 '+a.length+' 条</small>'+a.slice(0,500).map(({x,i})=>`<div class="line"><div>${esc(x.Name)}<small>${esc(x.Group)} ${esc(x.Type)} · ${esc(x.Basis||x.Reason)}</small>
 ${x.Original?`<small>原名 ${esc(x.Original)} · 原分组 ${txt(x.OriginalGroup)} · ${esc(x.Host)}</small>${tag(x.Reason||'通过')}`:''}</div>
 ${x.Original?act('classEdit','修正','link',i):''}</div>`).join('')+(a.length>500?'<p>显示前 500 条，请搜索缩小范围</p>':'')
}
function classifyRow(index){
 const x=editingClass=inspectRows[index]
 if(x.Name.includes('=')||x.Name.includes('\n'))throw Error('频道名称含规则分隔符，无法直接修正')
 $('classEdit').innerHTML=`<div class="note"><b>${esc(x.Name)} · 修改全局分类</b>
 <p>影响所有来源中使用此标准名称的频道。${inspecting?'保存后按全局过滤规则生效。':'确认导入时一并保存。'}</p>
 <div class="formgrid">${field('分组',select('classGroup',data.Groups,x.Group))}${field('类型',select('classType',data.Types,x.Type))}</div>
 <div class="row wrap">${act('autoClass','恢复自动判断','link')}<div class="spacer"></div>${act('cancelClass','取消')}${act('applyClass',inspecting?'保存全局修正':'更新预览','primary')}</div></div>`
}
async function applyClass(auto){
 const name=editingClass.Name
 const rows=previewRules.split(/\r?\n/).filter(t=>t.trim()&&t.split('=')[0].trim()!==name)
 if(!auto)rows.push(name+'='+val('classGroup')+'/'+val('classType'))
 const Overrides=rows.join('\n'),q=val('inspectSearch')
 if(inspecting){
  const {Times,LAN,...policy}=previewBase
  await save({Op:'policy',Policy:{...policy,Overrides},Base:previewBase,Times,LAN})
  await action('inspect',inspecting)
 }else{
  if(data.Pending)throw Error('已有待应用设置，请在任务结束后重新预览')
  prepared=await Promise.all(prepared.map(p=>api('inspect',{Token:p.Token,Policy:{Overrides}})))
  previewRules=Overrides
  inspect(prepared,true,true)
 }
 $('inspectSearch').value=q;showInspect()
}

let focusGroup='',focusSet=new Set()
function openFocus(){
 focusSet.clear()
 focusGroup=data.Groups.find(g=>data.Channels.some(c=>!c.Reason&&c.Group===g))||''
 modal('添加重点关注',`<input id="focusName" type="search" placeholder="搜索所有分组的频道名或别名"><div id="cascade"><div id="focusGroups"></div><div id="focusRows"></div></div><div class="end"><small id="focusCount"></small><div class="spacer"></div>${act('close','取消')}${act('addFocus','添加所选','primary')}</div>`)
 drawFocus()
}
function drawFocus(){
 const norm=t=>han(t).toLowerCase().replace(/[\s-]/g,'')
 const q=norm(val('focusName')),a=data.Channels.filter(c=>!c.Reason)
 const existing=new Set(draft.Focus.map(x=>x.ID))
 $('focusGroups').innerHTML=data.Groups.map(g=>{
  const n=a.filter(c=>c.Group===g).length
  return n?act('focusGroup',esc(g)+' <small>'+n+'</small>',!q&&focusGroup===g?'active':'',g):''
 }).join('')
 const list=a.filter(c=>q?[c.Name,...arr(c.Aliases),c.ID,c.ShortID||c.ID,...arr(c.Previous)].some(n=>norm(n).includes(q)):c.Group===focusGroup)
 $('cascade').classList.toggle('choosing',!!q)
 $('focusRows').innerHTML=`<div class="focusBack">${act('focusBack','‹ 分组','link')} ${q?'搜索结果':esc(focusGroup)}</div>`+ (list.map(c=>`<label class="box"><input type="checkbox" data-watchid="${c.ID}" ${existing.has(c.ID)?'checked disabled':focusSet.has(c.ID)?'checked':''}><span>${esc(c.Name)}</span><small>${existing.has(c.ID)?'已关注':q?esc(c.Group):''}</small></label>`).join('')||empty('没有匹配的频道'))
 $('focusRows').scrollTop=0
 focusCount()
}
function focusCount(){
 $('focusCount').textContent='已选择 '+focusSet.size+' 个频道'
 document.querySelector('[data-act=addFocus]').disabled=!focusSet.size
}
function nextPlan(enabled,times){
 if(!enabled)return '已关闭'
 const now=new Date(data.Stamp*1000+28800000).toISOString().slice(11,16)
 const sorted=[...times].sort(),today=sorted.find(t=>t>now)
 return today?'今天 '+today:'明天 '+sorted[0]
}
const prefNames={
 Profile:'检测模式',Workers:'并发频道数',Connect:'连接超时',Timeout:'单线路超时',Retries:'失败重试',Retention:'失效线路记录天数',Days:'检测记录天数',
 Groups:'收录分组',Types:'内容类型',Local:'地区范围',Overrides:'分类修正',Aliases:'合并与拆分',Focus:'重点关注',Schedule:'更新计划',Protection:'播放期间暂停常规更新',Block:'频道黑名单',White:'频道白名单',Deny:'屏蔽线路',
 Networks:'网络范围',Protocols:'协议',Operator:'运营商',IP:'IP 版本',Origins:'来源范围',Diverse:'优先不同域名',Limit:'最多检测数',Keep:'保留数',PerHost:'同域名上限',
 Strict:'严格模式',Unknown:'允许未知画质',NoInterlace:'排除隔行',Repeat:'排除重复分片',Freeze:'排除静帧',Black:'排除黑屏',Silent:'排除无音轨',Codecs:'允许编码',Preferred:'偏好编码',Min:'最低分辨率',Max:'最高分辨率',Target:'目标分辨率',FPS:'帧率',Speed:'速度',Rate:'实时倍率',Latency:'延迟',Success:'成功率',Window:'统计窗口'
}
const pendingKeys=()=>Object.keys(data.Pending||{}).filter(k=>JSON.stringify(data.Pending[k])!==JSON.stringify(data.Policy[k]))
function refreshNotice(){
 if(!$('pending'))return
 const keys=pendingKeys()
 $('pending').innerHTML=keys.length?`<div class="note row wrap"><strong>${data.PendingError?esc(data.PendingError):'已保存 '+keys.length+' 项更改，任务结束后应用'}</strong><div class="spacer"></div>${act('reviewPrefs','查看更改','link')}${act('discard','撤回待应用项','link danger','',dirty)}</div>`:data.Job.Running?'<div class="note">任务进行中，可继续保存。计划、播放暂停设置和地址立即更新，其余设置在本次任务结束后应用。</div>':''
}
function prefValue(k,v){
 if(k==='Protection')return v?.Hold?'播放时暂停常规更新':'播放时继续常规更新'
 if(k==='Schedule')return v?'计划及默认复检周期已设置':'沿用原计划';if(k==='Focus')return arr(v).map(x=>known(x.ID).Name+'（正常 '+x.Every+' / 失效 '+x.Retry+' 分钟，保留 '+x.Keep+' 条，最低 '+x.Min+' 行，'+(x.Loose?'可降级':'严格')+'，'+(x.Diverse?'优先分散':'不限域名')+'）').join('、')||'无'
 if(typeof v==='boolean')return v?'开':'关'
 return Array.isArray(v)?v.join('、')||'无':String(v??'')||'无'
}
function preferences(){
 if(!draft){basePrefs=copy(snapshot());draft=copy(basePrefs);draft.Schedule??=calendar(draft)}
 if(prefTab==='备份与恢复'){
  $('page').innerHTML=settingsNav()+backupPanel()
  refreshNotice()
  return
 }
 const p=draft
 p.Focus??=[]
 const pref=(k,t,control)=>field(t,control.replace(/^(<\w+)/,'$1 data-pref="'+k+'"'))
 const num=(k,t,min=0,max=100000,step=1)=>pref(k,t,['Min','Max','Target','FPS'].includes(k)?qualitySelect('p'+k,p[k],k==='FPS',k==='Target'):input('p'+k,p[k],'','number',`min="${min}" max="${max}" step="${step}"`))
 const choose=(k,t,a)=>pref(k,t,select('p'+k,a,p[k]))
 const toggle=(k,t)=>box('p'+k,t,p[k],'data-pref="'+k+'"')
 const multi=(k,t,a)=>`<div class="block"><h3>${t}</h3><div class="choices">${a.map((v,i)=>box('p'+k+i,v,arr(p[k]).includes(v),'data-list="'+k+'" value="'+esc(v)+'"')).join('')}</div></div>`
 const text=(k,t,h)=>pref(k,t,area('p'+k,p[k],h))
 const grid=(...a)=>'<div class="formgrid">'+a.join('')+'</div>'
 const sub=(...a)=>'<div class="choices">'+a.join('')+'</div>'
 let body=''
 switch(prefTab){
 case '自动更新':
 body=planEditor(p)+sub(toggle('Startup','启动服务时全量更新'))+protection(p);break
 case '订阅与网络':
 if(data.FixedBase){body='<p>当前播放地址为 <b>'+esc(data.Base)+'</b>。如需更改，请修改容器的 BASE_URL 并重新创建容器，然后在电视上更新订阅。</p>';break}
 body=grid(choose('LAN','默认 NAS 播放地址',{'':'自动选择',...Object.fromEntries(data.IPs.map(x=>[x,x]))}))+'<p>多网卡时选择电视能访问的 NAS 地址。改变主机后需在电视更新订阅。所有频道库共用此地址。</p>';break
 case '检测参数':
 body='<h3>检测模式</h3>'+optionsBar('pProfile',{省资源:'省资源',均衡:'均衡',深度:'深度'},p.Profile,{
  省资源:'每条最多采样 256 KiB，跳过解码。适合首次大批量筛查。',
  均衡:data.Decoder?'已发现 FFmpeg，每条最多采样 1.5 MiB 并尝试解码，适合日常检查。':'每条最多采样 768 KiB，适合日常检查。未发现 FFmpeg，跳过解码。',
  深度:'每条最多采样 1.5 MiB。'+(data.Decoder?'已发现 FFmpeg，与均衡模式一样会尝试解码。':'未发现 FFmpeg，可增加采样量，仍会跳过解码。')
 },'data-pref="Profile"')+'<h3>并发与超时</h3>'+grid(num('Workers','并发频道数',1,20),num('Connect','连接超时（秒）',1,60),num('Timeout','每条线路总超时（秒）',1,180),num('Retries','失败重试次数',0,3))+
 '<p>检测线程数越多，流量与设备负载越高。</p>';break
 case '数据保留':body=grid(num('Retention','失效线路记录（天）',1,90),num('Days','检测记录（天）',1,180))+
 '<p>运行日志与检测记录共用保留天数。缩短保留期限将清理过期记录。</p>';break
 case '频道过滤':
 body=multi('Groups','收录分组',data.Groups)+`<div class="block" id="locals" ${arr(p.Groups).includes('地方台')?'':'hidden'}><h3>地方台范围</h3><p>留空收录全部地方台。可按名称、来源分组中的省市关键词匹配，每行一个。</p>
 <div class="row wrap">${input('areaSearch','','搜索地区','search')}${act('allAreas','全选当前范围')}${act('invertAreas','反选当前范围')}${act('clearAreas','不限地区')}</div><div id="areaOptions" class="choices"></div>${text('Local','省市关键词','每行填写一个省名或城市名')}</div>`+multi('Types','内容类型',data.Types)+text('Overrides','手动修正分组和类型 · 每行 频道名=分组/类型','广州综合=地方台/综合\n广东珠江=地方台/电视剧');break
 case '线路过滤':
 body=multi('Origins','来源范围',['内置','自定义'])+'<p>公网指互联网上的直播源。局域网指家中其他设备提供的线路，需要在本地导入时授权对应 IP 和端口。</p>'+multi('Networks','网络范围',['公网','局域网'])+multi('Protocols','协议',['HLS','HTTP-TS'])+
 grid(choose('IP','IP 版本',['全部','IPv4','IPv6']),choose('Operator','优先运营商',{'':'不偏好',移动:'移动',电信:'电信',联通:'联通',其他:'其他'}),num('Keep','每频道保留线路',1,10),num('PerHost','同域名最多保留 · 0 不限',0,10),num('Limit','每频道最多检测 · 0 不限',0,1000))+
 toggle('Diverse','优先保留不同域名')+'<div class="note">相同频道与地址自动去重。运营商按来源名、备注和地址文字识别，未标注的线路仍参与检测。仅接受主动指定的局域网文件来源。此版本不接入 RTMP、RTSP、加密或点播流。</div>';break
 case '质量过滤':
 body=`<div class="note">${data.Decoder?'已发现 FFmpeg，均衡和深度模式会尝试解码。':'基础检测可读取部分 TS 编码与画质。连续帧、黑屏、静帧和无音轨检查需要 FFmpeg。'} 宽松模式保留低于阈值的备选，严格模式将其排除。数值 0 表示不限制。</div>`+
 sub(toggle('Strict','只用达标线路（关闭则优先达标，必要时降低要求）'),toggle('Unknown','允许未知画质'),toggle('NoInterlace','排除隔行'))+multi('Codecs','允许编码',['H264','H265','AV1','其他'])+
 grid(choose('Preferred','偏好编码',['H264','H265','AV1']),num('Min','最低分辨率（行）',0,8640),num('Max','最高分辨率（行）',0,8640),num('Target','目标分辨率（行）',1,8640),num('FPS','最低帧率',0,240),num('Speed','最低速度（Mbps）',0,10000,.1),num('Rate','最低实时倍率',0,100,.1),num('Latency','最高延迟（ms）',0,120000),num('Success','最低历史成功率（%）',0,100),num('Window','成功率统计窗口（天）',1,30))+
 sub(toggle('Repeat','排除重复分片'),toggle('Black','排除黑屏'),toggle('Freeze','排除静帧'),toggle('Silent','排除无音轨'))+'<p>无法解析的网页、失效分片、停止推进的清单会自动排除。</p>';break
 case '黑白名单':
 body='<p>每行一条，默认按包含匹配。以 = 开头表示精确匹配，以 ~ 开头表示正则表达式。频道黑名单优先，白名单可跳过分组与类型限制。</p>'+
 grid(text('White','频道白名单','=翡翠台'),text('Block','频道黑名单','购物\n~测试[0-9]+'))+
 text('Deny','屏蔽线路 · 地址、域名、IP、来源名','example.org')+text('Aliases','频道合并与拆分 · 原名=标准名，目标加 ! 单独建台','TVB Jade=翡翠台\n翡翠台特别版=!翡翠台特别版');break
 case '重点频道':
 body=`<p>名单跨库共享，移出不删除库成员。复检周期可继承全局计划或单独设置。</p><div class="row wrap block">${act('openFocus','＋ 选择频道','primary')}<small>已关注 ${p.Focus.length} 个频道</small></div>`+
 p.Focus.map((w,i)=>`<section class="watch" data-watch="${i}"><div class="title"><h3>★ ${esc(known(w.ID).Name)}</h3>${act('removeFocus','取消关注','link danger',i)}</div><p>上次 ${stamp(known(w.ID).At,true)} · 下次 ${!p.Schedule.FocusOn?'已关闭':known(w.ID).Reason?'已过滤':stamp(Math.max(data.Stamp,(known(w.ID).At||0)+60*(known(w.ID).Routes.length?w.Every:w.Retry)),true)}</p>${box('inherit'+i,'继承全局复检周期',arr(p.Schedule.Inherit).includes(w.ID),'data-inherit="'+i+'"')}${grid(...Object.entries({Every:'正常间隔（分钟）',Retry:'失效间隔（分钟）',Keep:'保留线路数',Min:'最低分辨率（行）'}).map(([k,t])=>field(t,k==='Min'?qualitySelect('w'+i+k,w[k],false).replace('<select','<select data-watchkey="Min"'):input('w'+i+k,w[k],'','number','data-watchkey="'+k+'"'+(arr(p.Schedule.Inherit).includes(w.ID)&&['Every','Retry'].includes(k)?' disabled':'')))))}${sub(box('loose'+i,'允许降级',w.Loose,'data-watchkey="Loose"'),box('diverse'+i,'优先不同域名',w.Diverse,'data-watchkey="Diverse"'))}</section>`).join('');break
 }
 $('page').innerHTML=settingsNav()+`<section class="panel pad prefs"><h2>${prefTab}</h2><div id="pending"></div>${body}<div class="end"><span id="unsaved">${dirty?'有未保存的更改':''}</span><div class="spacer"></div>${act('resetGroup','恢复本组默认')+act('savePrefs','保存','primary')}</div></section>`
 wirePrefs()
 refreshNotice();if($('locals'))areaOptions()
}

function changed(){dirty=true;const discard=document.querySelector('[data-act=discard]');if(discard)discard.disabled=true;if($('unsaved'))$('unsaved').textContent='有未保存的更改'}
document.addEventListener('input',e=>{
 let el=e.target,d=el.dataset,k=el.id,v=el.type==='checkbox'?el.checked:el.type==='number'?+el.value:el.value
 if(k==='search'){if(channels[v.trim()])group='全部';filters.search=v;page=1;renderTable()}
 if(k==='inspectSearch')showInspect()
 if(k==='focusName')drawFocus()
 if(k==='areaSearch')areaOptions()
 if(d.pref){draft[d.pref]=['Min','Max','Target','FPS'].includes(d.pref)?+v:v;changed();if(d.pref==='Local')areaOptions()}
 if(d.list){draft[d.list]=[...document.querySelectorAll('[data-list="'+d.list+'"]:checked')].map(x=>x.value);changed();if($('locals'))$('locals').hidden=!draft.Groups.includes('地方台')}
 if(d.city)changeArea(el)
 if(d.watchkey){draft.Focus[+el.closest('[data-watch]').dataset.watch][d.watchkey]=d.watchkey==='Min'?+v:v;changed()}
})
function pick(set,id,b){if(b)set.add(id);else set.delete(id)}
document.addEventListener('change',e=>{
 let el=e.target,d=el.dataset,k=el.id,b=el.checked
 if(k==='pageSize'&&view==='logs'){
  const start=(logNumber-1)*logSize
  logSize=Number(el.value)
  try{localStorage.setItem('logPageSize',logSize)}catch{}
  pageTo(Math.floor(start/logSize)+1)
 }else if(k==='pageSize'){
  const start=(page-1)*size
  size=Number(el.value)
  try{localStorage.setItem('channelPageSize',size)}catch{}
  page=Math.floor(start/size)+1;renderTable();window.scrollTo(0,0)
 }
 if(el.closest('#filters')&&el.tagName==='SELECT'){filters[k]=el.value;page=1;renderTable()}
 if(d.pick||k==='all'){if(k==='all')filtered.forEach(c=>pick(sel,c.ID,b));else pick(sel,d.pick,b);renderTable()}
 if(d.member||k==='membersAll'){if(k==='membersAll')active().Items.forEach(x=>pick(members,x.ID,b));else pick(members,d.member,b);mine()}
 if(d.source||k==='srcAll'){if(k==='srcAll')data.Inputs.filter(o=>o.Guide===(sourcesTab==='节目单')).forEach(x=>pick(srcSel,x.ID,b));else pick(srcSel,d.source,b);sources()}
 if(d.watchid){pick(focusSet,d.watchid,b);focusCount()}
 if(k==='srcMode')modeChanged()
 if($('exopts')&&$('modal').open)exportLinks()
})
async function action(op,v){
 const cmd=(Op,extra={},after)=>save({Op,ID:v,...extra},after)
 switch(op){
 case 'duplicates':return openDuplicates()
 case 'dupTab':case 'dupPage':case 'dupCompare':case 'dupApply':case 'dupBatch':case 'dupManual':return duplicateAction(op,v)
 case 'logout':await api('logout',{});location.reload();break
 case 'nav':navigate(v);break
 default:return extraAction(op,v)
 case 'close':close();break
 case 'stop':await api('stop',{});toast('正在停止任务');await activity();return sync(!dirty)
 case 'one':return run('one',v)
 case 'testLib':return run('library',v)
 case 'group':group=v;page=1;renderTable();break
 case 'more':more=!more;browse();break
 case 'resetSearch':group='全部';page=1;filters={};browse();break
 case 'page':return pageTo(+v)
 case 'jump':return pageTo(Number(val('pageJump')))
 
 case 'clear':sel.clear();renderTable();break
 case 'add':add([...sel]);break
 case 'addOne':add([v]);break
 case 'addSave':return cmd('add',{IDs:addIDs,Name:val('addName'),Targets:[...document.querySelectorAll('[data-target]:checked')].map(el=>el.dataset.target)},()=>{close();sel.clear()})
 case 'export':return exportDialog(v)
 case 'download':return download()
 case 'copy':try{await navigator.clipboard.writeText(v)}catch{let t=document.createElement('textarea');($('modal').open?$('modal'):drawer.open?drawer:document.body).appendChild(t);t.value=v;t.select();let ok=document.execCommand('copy');t.remove();if(!ok){prompt('请复制内容',v);return}}toast('已复制');break
 case 'new':case 'edit':editLib(v);break
 case 'libSave':if(!validLib())break;return cmd(editID?'edit':'create',{ID:editID,Library:{...getLib(editID),Name:val('libName'),Note:val('libNote'),Cover:document.querySelector('[data-act=pickCover][aria-pressed=true]').dataset.val,Include:true,Output:outputChoice()}},close)
 case 'clone':{let name=prompt('新频道库名称',getLib(v).Name+' 副本');if(name)return cmd('clone',{Name:name});break}
 case 'delete':if(confirm('确定删除「'+getLib(v).Name+'」？该库订阅将失效，其他库不受影响。'+(v===data.Default?'旧版 /list.m3u、/list.txt 和 /guide.xml 也将失效。':'')))return cmd('delete');break
 case 'up':case 'down':return cmd(op)
 case 'openLib':case 'back':members.clear();lib=v;render();break
 
 case 'entry':editEntry=active().Items.find(x=>x.ID===v);modal('编辑库内频道',field('频道号',input('number',editEntry.Number))+field('显示名称',input('entryName',editEntry.Name,known(v).Name))+field('分组',input('entryGroup',editEntry.Group,known(v).Group))+foot('saveEntry','保存'));break
 case 'saveEntry':return editItems(active().Items.map(e=>e.ID===editEntry.ID?{...e,Name:val('entryName'),Group:val('entryGroup'),Number:val('number')}:e),close)
 case 'remove':{let ids=v?[v]:[...members];if(confirm('从当前库移除 '+ids.length+' 个频道？'))return editItems(active().Items.filter(e=>!ids.includes(e.ID)),()=>members.clear());break}
 case 'move':{let [id,k]=v.split(':'),i=active().Items.findIndex(e=>e.ID===id);return moveItem(id,[0,i-1,i+1,active().Items.length-1][k])}
 case 'detail':return detail(v)
 case 'play':play(v);break
 case 'focus':return star(v)
 case 'date':activeDay=v;showPrograms();break
 case 'days':days=v==='24 小时'?1:parseInt(v);trends();break
 case 'pin':case 'unpin':case 'disableLine':case 'enableLine':return cmd('line',{ID:selectedID,Key:v,Mode:op.includes('pin')?'pin':'disable',Enabled:['pin','enableLine'].includes(op)})
 case 'srcTab':sourcesTab=v;srcSel.clear();render();break
 case 'source':sourceDialog(v);break
 case 'preview':return preview()
 case 'commit':return cmd('commit',{IDs:prepared.map(x=>x.Token),...(previewRules===previewBase.Overrides?{}:{Base:previewBase,Policy:{Overrides:previewRules}})},close)
 case 'meta':return cmd('sourceMeta',{IDs:[sourceForm.ID],Source:sourceValues()},close)
 case 'classEdit':return classifyRow(+v)
 case 'applyClass':case 'autoClass':return applyClass(op==='autoClass')
 case 'cancelClass':$('classEdit').innerHTML='';break
 case 'inspect':inspecting=v;inspect([{...await api('inspect',{ID:v}),Name:data.Inputs.find(x=>x.ID===v).Name}],false);break
 case 'enable':case 'disable':return cmd('inputs',{IDs:v?[v]:[...srcSel].filter(id=>data.Inputs.find(o=>o.ID===id)?.Off===(op==='enable')),Enabled:op==='enable'},()=>srcSel.clear())
 case 'batch':return run('batch','',v?[v]:[...srcSel].filter(id=>!data.Inputs.find(o=>o.ID===id)?.Off))
 case 'sourceMore':{
  const o=data.Inputs.find(x=>x.ID===v),def=data.Builtins.find(x=>x.ID===v)
  const diff=def?Object.entries({Name:'名称',URL:'地址',Priority:'优先级',Note:'备注',Mapping:'映射',Trust:'授权'}).filter(([k])=>def[k]!==o[k]).map(([k,t])=>`<p>${t} → ${esc(def[k]||'清空')}</p>`).join(''):''
  modal(o.Name,def?`<h3>恢复内置默认配置</h3><div class="note">${diff||'已使用内置默认配置'}</div><p>保留当前启停状态。地址变化后将清除原有缓存。</p>${act('restore','恢复内置默认配置','danger',v,!diff||data.Job.Running)}`:act('deleteSource','删除来源','danger',v,data.Job.Running))
  break
 }
 case 'restore':case 'deleteSource':if(confirm(op==='restore'?'确定恢复该来源的内置默认配置？':'删除该来源及其缓存？'))return cmd(op,{IDs:[v]},()=>{srcSel.delete(v);close()});break
 case 'prefTab':if(canSwitch()){prefTab=v;preferences()}break
 case 'clearAreas':draft.Local=$('pLocal').value='';changed();areaOptions();break
 case 'allAreas':case 'invertAreas':for(let el of document.querySelectorAll('[data-city]'))el.checked=op==='allAreas'||!el.checked;changeArea();break
 case 'openFocus':openFocus();break
 case 'focusGroup':focusGroup=v;$('focusName').value='';drawFocus();$('cascade').classList.add('choosing');break
 case 'focusBack':$('focusName').value='';drawFocus();break
 case 'addFocus':{
  draft.Schedule.Inherit=[...new Set([...arr(draft.Schedule.Inherit),...focusSet])];for(const id of focusSet)if(!draft.Focus.some(w=>w.ID===id)&&channels[id]&&!channels[id].Reason)draft.Focus.push({ID:id,Every:draft.Schedule.Every,Retry:draft.Schedule.Retry,Min:0,Keep:draft.Keep,Loose:true,Diverse:true})
  close();changed();preferences();break
 }
 case 'reviewPrefs':modal('待应用更改',pendingKeys().map(k=>`<div class="note"><b>${esc(prefNames[k]||k)}</b><p>当前　${esc(prefValue(k,data.Policy[k]))}</p><p>保存后　${esc(prefValue(k,data.Pending[k]))}</p></div>`).join(''));break
 case 'discard':if(!dirty&&confirm('撤回全部待应用项？已生效的计划和导出地址保持不变。'))return cmd('discard',{Base:basePrefs},()=>{draft=null});break
 case 'removeFocus':draft.Schedule.Inherit=arr(draft.Schedule.Inherit).filter(id=>id!==draft.Focus[+v].ID);draft.Focus.splice(+v,1);changed();preferences();break
 case 'exportPrefs':return exportPrefs()
 case 'importPrefs':$('prefsFile').click();break
 case 'defaults':return restorePrefs(initialPrefs(),'恢复默认设置')
 case 'savePrefs':return saveGroup()

 }
}
document.addEventListener('keydown',e=>{if(e.target.id==='pageJump'&&e.key==='Enter')pageTo(Number(e.target.value))})
document.addEventListener('click',async e=>{
 if(e.target.closest('input,textarea,select,label,#auth'))return
 const cell=e.target.closest('td[data-select],#library th:first-child')
 if(cell){cell.querySelector('input').click();return}
 let b=e.target.closest('[data-act]'),l=e.target.closest('[data-lib]')
 if(!(b||l))return
 let text=b?.innerHTML
 try{if(b){b.disabled=true;if(b.dataset.act==='preview')b.textContent='正在解析…'}
 await action(b?.dataset.act||'openLib',b?.dataset.val||l?.dataset.lib||'')
 }catch(err){toast(err.message)}finally{if(b&&b.isConnected){b.disabled=false;b.innerHTML=text}}
})
document.addEventListener('dragstart',e=>{dragID=e.target.closest('[data-move]')?.dataset.move;if(dragID)e.dataTransfer.setData('text/plain',dragID)})
document.addEventListener('dragover',e=>{if(e.target.closest('[data-move]'))e.preventDefault()})
document.addEventListener('drop',e=>{let id=e.target.closest('[data-move]')?.dataset.move;if(id&&dragID){e.preventDefault();Promise.resolve(moveItem(dragID,active().Items.findIndex(x=>x.ID===id))).catch(e=>toast(e.message));dragID=''}})
function showSetup(enabled){
 $('setupFields').hidden=$('confirmFields').hidden=!enabled
 $('setupCode').required=$('confirmPass').required=enabled
 $('pass').autocomplete=enabled?'new-password':'current-password'
 $('pass').placeholder=enabled?'设置管理密码（8–128 字节）':'输入安装时设置的密码'
 $('loginButton').textContent=enabled?'设置密码并登录':'登录'
}
$('auth').onsubmit=async e=>{
 e.preventDefault()
 const body={Password:val('pass')}
 if(!$('setupFields').hidden){
  if(body.Password!==val('confirmPass')){$('err').textContent='两次输入的密码不一致';return}
  body.SetupCode=val('setupCode').trim()
 }
 $('err').textContent=''
 $('loginButton').disabled=true
 try{
  await api('login',body)
  $('auth').reset()
  showSetup(false)
  await sync()
  await activity()
 }catch(err){$('err').textContent=err.message}
 finally{$('loginButton').disabled=false}
}
document.addEventListener('DOMContentLoaded',()=>sync().then(activity).catch(e=>{$('login').hidden=false;if(e.message!=='请登录')$('err').textContent=e.message}))

let lastPoll=0
setInterval(async()=>{
 if(!data||document.hidden)return
 if(view==='monitor'||$('taskView')||data.Job.Running||Date.now()-lastPoll>14000)activity().catch(()=>{})
 if(loading||(!data.Job.Running&&Date.now()-lastPoll<15000))return
 const n=seq,visible=[...document.querySelectorAll('[data-id]')].map(el=>el.dataset.id)
 if(selectedID)visible.push(selectedID)
 loading=true;lastPoll=Date.now()
 try{
 const r=await api('progress?ids='+visible.join(','))
 if(n!==seq||!data)return
 const j=data.Job
 if(r.Job.Key!==j.Key||r.Job.Running!==j.Running||r.Job.Title!==j.Title||j.Ended!==r.Job.Ended){
 await sync(false)
 if(!r.Job.Running&&!j.Running){if(view==='all'&&!drawer.open&&!$('modal').open){updateHead();renderTable()}else{updateHead();refreshNotice()}}
 return
 }
 data.Job=r.Job;data.Stamp=r.Stamp
 for(let c of arr(r.Channels))if(channels[c.ID])Object.assign(channels[c.ID],c)
 if(r.Job.Running)updateHead()
 if(view==='all'&&r.Job.Running&&!$('modal').open&&!drawer.open)renderTable()
 }catch(e){if(data)toast(e.message)}finally{loading=false}
},3000)
