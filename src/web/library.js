'use strict'
const transports={nas:'NAS 代理 · 推荐',direct:'播放器直连'}
const namesMode={'0':'同名多线路','1':'独立备用频道'}
function qualitySelect(id,v,fps,target){
 const values=fps?[24,25,30,50,60]:[480,576,720,1080,1440,2160]
 if(!target)values.unshift(0)
 if(v&&!values.includes(v))values.push(v)
 return select(id,Object.fromEntries(values.map(x=>[x,x?x+(fps?' fps':'p'):'不限'])),v)
}
// A real select stores the value. All mouse, keyboard and touch input uses the same change path.
function optionsBar(id,values,current,hints,attr=''){
 const key=String(current)
 return `<div class="optionGroup">
  <select hidden id="${id}" ${attr}>${opt(values,key)}</select>
  <div class="seg">${Object.entries(values).map(([v,t])=>`<button type="button" data-option="${id}" data-key="${esc(v)}" aria-pressed="${v===key}">${esc(t)}</button>`).join('')}</div>
  <p class="hint">${Object.keys(values).map(v=>`<span data-hint="${esc(v)}" aria-hidden="${v!==key}">${esc(hints[v])}</span>`).join('')}</p></div>`
}
function showOption(el,preview){
 const group=el.closest('.optionGroup')
 const selected=group.querySelector('[aria-pressed="true"]')
 const key=(preview?el:selected).dataset.key
 for(const hint of group.querySelectorAll('.hint span'))hint.setAttribute('aria-hidden',hint.dataset.hint!==key)
}
for(const type of ['pointerover','pointerout','focusin','focusout']){
 document.addEventListener(type,e=>{
  const btn=e.target.closest('[data-option]')
  if(btn&&!btn.closest('.libOutput'))showOption(btn,type==='pointerover'||type==='focusin')
 })
}
document.addEventListener('click',e=>{
 const btn=e.target.closest('[data-option]')
 if(!btn||btn.disabled)return
 const control=$(btn.dataset.option)
 control.value=btn.dataset.key
 control.dispatchEvent(new Event('input',{bubbles:true}))
 control.dispatchEvent(new Event('change',{bubbles:true}))
})
function syncOptions(el){
 for(const b of el.parentNode.querySelectorAll('[data-option]'))b.setAttribute('aria-pressed',b.dataset.key===el.value)
 showOption(el,false)
}
document.addEventListener('change',e=>{
 if(e.target.matches('.optionGroup select'))syncOptions(e.target)
})
function refreshCover(key){
 for(const b of document.querySelectorAll('[data-act="pickCover"]'))b.setAttribute('aria-pressed',b.dataset.val===key)
}
const transportHints={
 nas:'NAS 中转视频流，可实时监测播放质量。线路按检测质量排序，可在播放器中手动切换。',
 direct:'播放器直接访问直播源，不占用 NAS 视频转发带宽。无法监测播放质量，订阅包含原始地址，请勿公开分享。'
}
function outputBadges(l){
 const direct=l.Output?.Transport==='direct'
 return `<div class="outputBadges"><span class="${direct?'direct':'nas'}">${direct?'播放器直连':'NAS 代理'}</span></div>`
}
function libEditor(l,id){
 modal(id?'库设置 · '+l.Name:'新建频道库',`<div id="libEditor">
 ${field('名称',input('libName',l.Name,'如 客厅电视'))+field('说明',input('libNote',l.Note,'可选'))}
 <h3>库封面</h3><div class="covers">${Object.keys(coverIcons).map(k=>act('pickCover',icon(k)+coverIcons[k],'',k)).join('')}</div>
 <div class="libOutput">
 <h3>视频传输方式</h3>
 ${optionsBar('transportLib',transports,l.Output?.Transport||'nas',transportHints)}
 </div></div>
 ${foot('libSave','保存')}`)
 refreshCover(coverKey(l))
}
function outputChoice(){
 return {Transport:val('transportLib')}
}
function validLib(){
 if(!val('libName').trim()){toast('请先填写库名');return false}
 return true
}
function subscribe(id){
 const l=getLib(id)
 const formats={m3u:'M3U',txt:'TXT',xml:'EPG'}
 modal('订阅与下载 · '+l.Name,`${outputBadges(l)}
 ${Object.entries(formats).map(([k,label])=>copyLine(label+(k==='xml'?' 节目单地址':' 订阅地址')+(k==='m3u'?' · 推荐':''),data.Base+'/library/'+id+'.'+k+(k==='xml'?'?ids=short':''))).join('')}
 <div class="note">订阅地址固定，客户端刷新后同步最新内容。下载文件仅包含当前清单。每台按排名输出可用线路，跳过暂无可用线路的频道。${l.Output?.Transport==='direct'?'直连清单含原始直播源地址，请勿公开分享。':''}</div>
 <div class="end wrap">${Object.entries(formats).map(([k,label])=>act('subDownload','下载 '+label,'',id+':'+k)).join('')}</div>`)
}
async function fetchSub(value){
 const [id,fmt]=value.split(':')
 const r=await fetch('/library/'+id+'.'+fmt+(fmt==='xml'?'?ids=short':''),{cache:'no-store',headers:{'X-LanIPTV':'1'}})
 if(!r.ok)throw Error('下载失败，请检查 NAS 连接和频道库设置')
 const a=document.createElement('a');a.href=URL.createObjectURL(await r.blob());a.download=getLib(id).Name+'.'+fmt;a.click();setTimeout(()=>URL.revokeObjectURL(a.href),10000)
}
