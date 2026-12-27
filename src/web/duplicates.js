'use strict'
let dupRows=[],dupTab='待复核',dupPage=0,dupFilter='',dupCurrent
const dupSource=k=>byId(data.Inputs,k)?.Name||'来源已移除'
const dupName=k=>channels[k]?.Name||'频道已移除'
async function openDuplicates(){
 dupRows=await api('duplicates',{})
 dupTab='待复核';dupFilter='';dupPage=0
 duplicateList()
}
function duplicateList(){
 const sections=['待复核','已合并','保持独立','来源修正']
 modal('重复频道',`<section id="dupPanel">
 ${tabs(sections,dupTab,'dupTab')}
 <p>名称接近或地址相同的频道可能属于不同地区或版本。请对照节目、线路和来源后再合并。</p>
 <div class="row">${input('dupSearch',dupFilter,'搜索名称或短 ID','search')}${act('dupManual','指定频道')}</div>
 <div id="dupList"></div></section>`)
 $('dupSearch').oninput=()=>{dupFilter=val('dupSearch');dupPage=0;duplicateRows()}
 duplicateRows()
}
function duplicateRows(){
 const rows=dupRows.map((r,i)=>({...r,i})).filter(r=>r.Kind===dupTab&&[r.Name,dupName(r.Target),channels[r.ID]?.ShortID,channels[r.Target]?.ShortID].join(' ').toLowerCase().includes(dupFilter.trim().toLowerCase()))
 dupPage=Math.max(0,Math.min(dupPage,Math.ceil(rows.length/15)-1))
 const pending=dupTab==='待复核'
 $('dupList').innerHTML=`<div class="row block"><small>共 ${rows.length} 组</small><div class="spacer"></div>${pending&&rows.length?act('dupBatch','合并本页勾选项','link'):''}</div>`+
 (rows.slice(dupPage*15,dupPage*15+15).map(r=>`<div class="dupRow">
 ${pending?`<input type="checkbox" data-dup="${r.i}" aria-label="选择 ${esc(r.Name)}">`:''}
 <div><b>${esc(r.Name)} → ${esc(dupName(r.Target))}</b>
 <small>${esc(r.Reason||r.Kind)}${r.Source?' · '+esc(dupSource(r.Source)):''}${r.At?' · '+stamp(r.At,true):''}</small></div>
 ${pending?act('dupCompare','对比','',r.i):act('dupApply',({'已合并':'撤销合并','保持独立':'恢复提示','来源修正':'撤销修正'})[dupTab],'link',r.i)}</div>`).join('')||empty('当前没有记录'))+
 (rows.length>15?`<div class="row block">${act('dupPage','上一页','',-1,!dupPage)} ${dupPage+1} / ${Math.ceil(rows.length/15)} ${act('dupPage','下一页','',1,(dupPage+1)*15>=rows.length)}</div>`:'')
}
async function compareDuplicate(r){
 dupCurrent=r
 const ids=[r.ID,r.Target]
 const details=await Promise.all(ids.map(ID=>api('detail',{ID})))
 const cards=details.map(({Channel:c,Lines,Shows})=>`<article>
 <div class="row">${logo(c.ID)}<b>${esc(c.Name)}</b></div>
 <small>${esc(c.ShortID)} · ${esc(c.Group)} · ${esc(c.Status)}</small>
 <p>${esc(c.Now||arr(Shows)[0]?.Title||'暂无节目单')}</p>
 <small>所属库　${txt(libNames(c.ID),'未入库')}</small>
 <small>来源　${txt(arr(c.Sources).map(dupSource).join('、'))}</small>
 <details><summary>${arr(Lines).length} 条候选线路</summary>${arr(Lines).map(l=>`<small>${esc(l.Source)} · ${esc(l.Host)}</small>`).join('')}</details></article>`).join('')
 const targets=Object.fromEntries(ids.filter(id=>id===r.Target||channels[r.Target].ShortID!==r.Target).map(id=>[id,dupName(id)]))
 const origins=Object.fromEntries(arr(channels[r.ID].Sources).map(k=>[k,dupSource(k)]))
 modal('对比频道',`<section id="dupPanel">${act('dupTab','‹ 返回列表','link',dupTab)}
 <div class="dupCards">${cards}</div>
 ${field('合并后保留的频道',select('dupKeep',targets,r.Target))}
 <p>合并后沿用目标频道的设置。同一库已有两台时保留目标条目。可在「已合并」撤销。</p>
 <div class="row wrap">${act('dupApply','保持独立','','skip')}${act('dupApply','确认合并','primary','merge')}</div>
 ${Object.keys(origins).length?`<hr><p>仅把指定来源中「${esc(r.Name)}」的线路归到「${esc(dupName(r.Target))}」，保留原频道。</p><div class="row">${select('dupOrigin',origins)}${act('dupApply','修正来源','','scope')}</div>`:''}</section>`)
}
async function duplicateAction(op,v){
 if(op==='dupTab'){dupPage=0;dupTab=v;dupFilter='';return duplicateList()}
 if(op==='dupPage'){dupPage+=Number(v);return duplicateRows()}
 if(op==='dupCompare')return compareDuplicate(dupRows[+v])
 if(op==='dupManual'){
  const find=hint=>{
   const key=prompt(hint)?.trim()
   if(!key)return
   const hits=data.Channels.filter(c=>c.ShortID===key||c.Name===key)
   if(hits.length!==1)throw Error('找不到唯一频道，请输入短 ID')
   return hits[0]
  }
  const a=find('输入要合并的动态频道短 ID 或全名');if(!a)return
  const b=find('输入保留频道的 ID 或全名');if(!b)return
  if(a.ID===b.ID||a.ShortID===a.ID)throw Error('请选择一个动态频道与另一个不同的频道')
  return compareDuplicate({ID:a.ID,Target:b.ID})
 }
 let x={Op:'identity'}
 if(op==='dupBatch'){
  const a=[...document.querySelectorAll('[data-dup]:checked')].map(el=>dupRows[el.dataset.dup])
  if(!a.length)throw Error('请先勾选已核实的频道')
  if(!confirm('将左侧频道合并到右侧，保留目标设置。请逐项确认。\n'+a.map(r=>r.Name+' → '+dupName(r.Target)).join('\n')))return
  Object.assign(x,{Mode:'merge',IDs:a.map(r=>r.ID),Targets:a.map(r=>r.Target)})
 }else if(['merge','scope','skip'].includes(v)){
  const r=dupCurrent
  const ids=[r.ID,r.Target];if(val('dupKeep')===r.ID)ids.reverse()
  Object.assign(x,{Mode:v,ID:r.ID,Key:r.Target,Token:val('dupOrigin'),IDs:[ids[0]],Targets:[ids[1]]})
 }else{
  const r=dupRows[+v]
  if(!confirm('确认更新「'+r.Name+'」的匹配关系？撤销合并后会保持独立。'))return
  Object.assign(x,{Mode:({'已合并':'undo','保持独立':'allow','来源修正':'unmap'})[r.Kind],ID:r.ID,Key:r.Target,Token:r.Source})
 }
 await api('manage',x)
 sel.clear();await sync()
 dupRows=await api('duplicates',{})
 duplicateList();toast('已更新频道匹配')
}
