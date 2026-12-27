'use strict'

const mobile=()=>matchMedia('(max-width:690px)').matches
const colKey=()=>mobile()?'phoneColumns':'desktopColumns'
// Keep the stored column indexes stable across versions.
const columnNames=['台标','分组','频道类型','可用状态','保留 / 候选','首选速度','正在播出','最近检测','频道 ID','所属库','来源','节目单','台标来源','分辨率','编码','IP 版本','最近通过率']
const defaultCols=()=>mobile()?[0,3,8]:[0,1,2,3,4,5,6,7,8]
function columns(){
 try{
  const a=JSON.parse(localStorage.getItem(colKey()))
  if(Array.isArray(a))return a
 }catch{}
 return defaultCols()
}
const percent=(n,d)=>d?Math.round(n*100/d)+'%':'—'
function tableRows(){
 const cols=columns(),items=filtered.slice((page-1)*size,page*size)
 const fields=columnNames.map((_,i)=>i).filter(i=>i!==0&&i!==8&&cols.includes(i))
 $('library').querySelector('thead tr').innerHTML=`<th><input type="checkbox" id="all"></th>
  <th>频道名称${cols.includes(8)?' / ID':''}</th>
  ${fields.map(i=>'<th>'+columnNames[i]+'</th>').join('')}<th></th>`
 $('rows').innerHTML=items.map(c=>{
  const id=esc(c.ID),r=c.Routes[0],button=(op,t,cl='link')=>act(op,t,cl,c.ID)
  const title=button('detail',esc(c.Name)+(focus(c.ID)?' <span class="star">★</span>':''),'link name')
  const mark=cols.includes(0)?button('mark',logo(c.ID),'link mark'):''
  const code=cols.includes(8)?act('copy',esc(c.ShortID||c.ID)+icon('copy'),'link code',c.ShortID||c.ID):''
  const program=c.Now|| (c.Guide?'查看节目单':'未匹配')
  const values=[null,txt(c.Group),txt(c.Type),tag(c.Status),
   c.Routes.length+' <small>/ '+c.Count+'</small>',speed(r),
   button('program',esc(program),'link ellipsis '+(c.Now?'now':'dim')),
   '<span class="dim">'+stamp(c.At,true)+'</span>',null,txt(libNames(c.ID)),
   txt(arr(c.Sources).map(k=>byId(data.Inputs,k)?.Name).filter(Boolean).join('、')),
   button('program',c.Guide?'已匹配':'未匹配'),txt(c.LogoFrom),r?.Height?r.Height+'p':'—',
   txt(r?.Codec),txt(r?.IP),percent(c.Passed,c.Tried)]
  return `<tr data-id="${id}">
   <td data-select><input type="checkbox" data-pick="${id}" aria-label="${esc(c.Name)}" ${sel.has(c.ID)?'checked':''}></td>
   <td><div class="identity">${mark}<div>${title}${code}</div></div></td>
   ${fields.map(i=>'<td>'+values[i]+'</td>').join('')}
   <td>${button('detail','详情'+icon('next'),'link inspect')}</td></tr>`
 }).join('')||'<tr><td colspan="30">'+empty('没有匹配的频道，试试调整筛选条件')+'</td></tr>'
}
matchMedia('(max-width:690px)').addEventListener('change',()=>{if(data&&view==='all')renderTable()})

function drawTrend(a,sum){
 const root=$('trends')
 const period=tabs(['24 小时','7 天','30 天'],days===1?'24 小时':days+' 天','days')
 if(!a.length){root.innerHTML=period+empty('该时段没有检测记录');return}
 const switched=v=>v.Change==='切换首选'
 const rate=n=>n>0?Number(n).toFixed(2):'—'
 const buckets=[]
 for(const v of a){
  const n=a.length>60?Math.floor((v.At-data.Stamp)*60/(days*86400)):buckets.length
  if(buckets.at(-1)?.n!==n)buckets.push({n,At:v.At,ok:0,total:0,rounds:0,failed:0,switches:0,speeds:[]})
  const b=buckets.at(-1)
  b.end=v.At;b.ok+=v.OK;b.total+=v.Total;b.rounds++;b.change=v.Change
  if(!v.OK)b.failed++
  if(switched(v))b.switches++
  if(v.Speed>0)b.speeds.push(Number(v.Speed))
 }
 const mean=values=>values.length?values.reduce((s,x)=>s+x,0)/values.length:0
 const speeds=buckets.flatMap(b=>b.speeds)
 const grouped=buckets.length<a.length
 const max=Math.max(2,Math.ceil(Math.max(0,...speeds)/2)*2)
 const values=buckets.map(b=>mean(b.speeds))
 const label=(b,i)=>{
  const time=stamp(b.At,true)+(b.end!==b.At?' 至 '+stamp(b.end,true):'')
  const change=b.rounds===1?b.change:[b.failed&&b.failed+' 轮无通过',b.switches&&'切换 '+b.switches+' 次'].filter(Boolean).join(' · ')
  return [time,b.rounds>1&&b.rounds+' 轮','通过 '+b.ok+'/'+b.total+'（'+percent(b.ok,b.total)+'）',
   values[i]?(b.rounds>1?'平均 ':'首选 ')+rate(values[i])+' Mbps':'无测速数据',change].filter(Boolean).join(' · ')
 }
 const labels=buckets.map((b,i)=>esc(label(b,i)))
 const x=i=>(i+.5)*100/buckets.length
 const path=values.map((v,i)=>v?(values[i-1]?'L':'M')+x(i)+' '+(100-v/max*100):'').join(' ')
 function plot(line){
  const axis=line?[max,max/2,0]:['100%','50%','0%']
  return `<div class="plot"><div>${axis.map(n=>`<small>${n}</small>`).join('')}</div>
   <div class="trend">
   ${line?`<svg viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true"><path d="${path}" vector-effect="non-scaling-stroke"/></svg>`:''}
   ${buckets.map((b,i)=>{
    const dot=values[i]?`<i class="speedPoint ${b.switches?'changed':''}" style="bottom:${values[i]/max*100}%"></i>`:''
    const bar=`<i class="passBar" style="height:${100*b.ok/b.total}%"></i>${b.failed?'<i class="zeroMark"></i>':''}`
    return `<button type="button" aria-label="${labels[i]}">${line?dot:bar}</button>`
   }).join('')}</div></div>`
 }
 const metric=(name,value)=>`<div><small>${name}</small><b>${value}</b></div>`
 root.innerHTML=period+`<div class="stats">
  ${metric('可用轮次',a.filter(v=>v.OK>0).length+' / '+a.length)}
  ${metric('线路通过率',percent(sum('OK'),sum('Total')))}
  ${metric('首选切换',a.filter(switched).length+' 次')}</div>
  <div class="trendHead"><b>线路通过率</b><small><i class="zeroKey"></i>橙色标记表示${grouped?'该时段有轮次':'该轮'}无线路通过</small></div>
  ${plot(false)}
  <div class="trendHead"><b>首选线路测速</b><small>最近 ${rate(a.at(-1).Speed)} · 均速 ${rate(mean(speeds))} Mbps</small></div>
  ${speeds.length?plot(true):empty('该时段没有测速数据')}
  <div class="trendHead"><small>${stamp(a[0].At,true)}</small><small>${stamp(a.at(-1).At,true)}</small></div>
  <small class="trendHint">${grouped?'按时段汇总通过率和平均测速':'每柱一轮'} · 蓝色空心点表示切换首选 · 缺测时断线</small>
  <div id="trendValue" class="note">${labels.map(text=>`<span>${text}</span>`).join('')}</div>
  <div class="trendHead"><b>检测明细</b><div class="trendFilters"><button type="button">全部记录</button><button type="button">仅看变化</button></div></div>
  <div id="trendRows"></div><button type="button" class="link" id="moreRounds">查看更多 ↓</button>`
 const charts=[...root.querySelectorAll('.trend')].map(el=>el.querySelectorAll('button'))
 // Overlap labels in one grid cell so the tallest sets the height at any width.
 const captions=$('trendValue').children
 let current
 function selectRound(i){
  if(i===current)return
  captions[current]?.classList.remove('selected')
  captions[i].classList.add('selected')
  current=i
  for(const buttons of charts)buttons.forEach((el,j)=>el.classList.toggle('selected',i===j))
 }
 for(const buttons of charts)buttons.forEach((el,i)=>{
  el.onpointerenter=el.onfocus=el.onclick=()=>selectRound(i)
 })
 selectRound(buckets.length-1)
 renderRounds(a)
}

function renderRounds(a){
 const filters=$('trends').querySelectorAll('.trendFilters button')
 const more=$('moreRounds')
 const rows=$('trendRows')
 const all=a.slice().reverse(),changes=all.filter(v=>v.Change)
 const badge=v=>v.Change?`<span class="${switchedClass(v.Change)}">${esc(v.Change)}</span>`:'—'
 function switchedClass(change){
  return change==='切换首选'?'switch':change==='恢复可用'?'restored':'lost'
 }
 function show(list,start=0){
  if(!start)rows.innerHTML=list.length?'<div><span>检测时间</span><span>通过/检测</span><span>首选测速 (Mbps)</span><span>变化</span></div>':empty('该时段没有首选或可用状态变化')
  rows.insertAdjacentHTML('beforeend',list.slice(start,start+8).map(v=>`<div><time>${stamp(v.At,true)}</time><span>${v.OK}/${v.Total}</span><span>${v.Speed>0?Number(v.Speed).toFixed(2):'—'}</span><span>${badge(v)}</span></div>`).join(''))
  more.hidden=start+8>=list.length
  more.onclick=()=>show(list,start+8)
 }
 filters.forEach((btn,i)=>btn.onclick=()=>{
  filters.forEach(el=>el.setAttribute('aria-pressed',el===btn))
  show(i?changes:all)
 })
 filters[0].onclick()
}
