<script lang="ts">
 import {clock,date,num,unit,units,rate} from './format'
 import type {Series,Point} from './types'
 let {series,previous,rx=true,tx=true,threshold=0,zoom}:{series:Series;previous?:Series;rx?:boolean;tx?:boolean;threshold?:number;zoom:(from:number,to:number)=>void}=$props()
 let width=$state(620),height=$state(235),pointer=$state<number|null>(null),anchor=$state<number|null>(null)
 let plot=$derived({left:38,top:11,w:Math.max(width-52,1),h:Math.max(height-40,1)})
 let span=$derived(series.end-series.start)
 let data=$derived(series.points.filter(p=>p.valid))
 let scale=$derived.by(()=>{
  let peak=threshold
  for(const s of [series,previous])if(s)for(const p of s.points){
   if(p.valid)peak=Math.max(peak,rx?p.rx:0,tx?p.tx:0)
  }
  const u=unit(peak)
  const base=1000**u
  const peakScaled=Math.max(peak*1.04/base,1)
  const mag=10**Math.floor(Math.log10(peakScaled))
  const ceiling=([1,1.25,1.5,2,2.5,3,4,5,6,8,10].find(v=>v*mag>=peakScaled)??10)*mag
  return {top:ceiling*base,base,label:units[u]}
 })
 const y=(v:number)=>plot.top+plot.h*(1-v/scale.top)
 const x=(t:number,s:Series=series)=>plot.left+plot.w*(t-s.start)/(s.end-s.start)
 const toTime=(px:number)=>Math.round(series.start+span*(px-plot.left)/plot.w)
 function lines(s:Series,key:'rx'|'tx'){
  const paths:{stroke:string;fill:string;dot:boolean;cx:number;cy:number}[]=[]
  let segment:Point[]=[]
  function close(){
   if(!segment.length)return
   const first=x(segment[0].time,s),last=x(segment.at(-1)!.time,s)
   const stroke=segment.map((p,i)=>(i?'L':'M')+x(p.time,s).toFixed(1)+' '+y(p[key]).toFixed(1)).join('')
   paths.push({stroke,fill:stroke+'L'+last+' '+y(0)+'L'+first+' '+y(0)+'Z',dot:segment.length===1,cx:first,cy:y(segment[0][key])})
   segment=[]
  }
  for(const p of s.points){
   if(!p.valid||segment.length&&p.time-segment.at(-1)!.time>s.step*2.5)close()
   if(p.valid)segment.push(p)
  }
  close()
  return paths
 }
 let hovered=$derived.by(()=>{
  if(pointer===null||!data.length)return null
  const t=toTime(pointer)
  const p=data.reduce((a,b)=>Math.abs(a.time-t)<Math.abs(b.time-t)?a:b)
  return Math.abs(p.time-t)<=series.step*2?p:null
 })
 let n=$derived(width<400?3:width<550?4:6)
 function localX(e:PointerEvent){
  const px=e.clientX-(e.currentTarget as SVGElement).getBoundingClientRect().left
  return Math.max(plot.left,Math.min(px,plot.left+plot.w))
 }
 function start(e:PointerEvent){if(e.button!==0)return;(e.currentTarget as SVGElement).setPointerCapture(e.pointerId);pointer=anchor=localX(e)}
 function end(e:PointerEvent){
  if(anchor===null)return
  const a=anchor,b=localX(e);anchor=null
  if(Math.abs(b-a)>12&&Math.abs(toTime(b)-toTime(a))>=60){pointer=null;zoom(toTime(Math.min(a,b)),toTime(Math.max(a,b)))}
 }
 const colors={rx:'var(--cyan)',tx:'var(--purple)'}
</script>

<div class="graph" bind:clientWidth={width} bind:clientHeight={height}>
 <svg role="img" aria-label="Traffic in {scale.label} from {clock(series.start)} to {clock(series.end)}. Drag to zoom in." width="100%" height="100%"
  onpointerdown={start} onpointermove={e=>pointer=localX(e)} onpointerleave={()=>{if(anchor===null)pointer=null}} onpointerup={end} onpointercancel={()=>{anchor=pointer=null}}>
  <defs>
   {#each ['rx','tx'] as key}
   <linearGradient id={'gradient-'+key} x1="0" x2="0" y1="0" y2="1">
    <stop offset="0%" stop-color={key==='rx'?colors.rx:colors.tx} stop-opacity=".26"/>
    <stop offset="100%" stop-color={key==='rx'?colors.rx:colors.tx} stop-opacity=".015"/>
   </linearGradient>
   {/each}
  </defs>
  {#each [4,3,2,1,0] as i}
   {const val=$derived(scale.top*i/4)}
   <line x1={plot.left} y1={y(val)} x2={width-14} y2={y(val)} stroke="var(--grid)" stroke-dasharray={i?'3 4':'none'}/>
   <text x={plot.left-10} y={y(val)+4} text-anchor="end">{String(+((val/scale.base).toFixed(2)))}</text>
  {/each}
  {#each Array(n+1) as _,i}
   {const time=$derived(series.start+i*span/n)}
   <line x1={x(time)} x2={x(time)} y1={plot.top} y2={y(0)} stroke="var(--grid)" stroke-dasharray="2 3"/>
   <text x={x(time)} y={height-5} text-anchor={i===0?'start':i===n?'end':'middle'}>{span>=172800?date(time):clock(time,span<600)}</text>
  {/each}
  {#each (['rx','tx'] as const) as key}
   {#if key==='rx'?rx:tx}
    {#if previous}
     {#each lines(previous,key) as seg}
      <path d={seg.stroke} fill="none" stroke={colors[key]} stroke-width="1.45" stroke-dasharray="4 5" opacity=".52"/>
     {/each}
    {/if}
    {#each lines(series,key) as seg}
     {#if seg.dot}<circle cx={seg.cx} cy={seg.cy} r="3" fill={colors[key]}/>
     {:else}
     <path d={seg.fill} fill={'url(#gradient-'+key+')'}/>
     <path d={seg.stroke} fill="none" stroke={colors[key]} stroke-linejoin="round" stroke-linecap="round" stroke-width="2.15"/>
     {/if}
    {/each}
   {/if}
  {/each}
  {#if threshold>0}
   <line x1={plot.left} x2={width-14} y1={y(threshold)} y2={y(threshold)} stroke="var(--amber)" stroke-dasharray="6 4"/>
   <text style="fill:var(--amber)" x={plot.left+4} y={y(threshold)-5}>Threshold · {rate(threshold)}</text>
  {/if}
  {#if anchor!==null&&pointer!==null}
   <rect x={Math.min(anchor,pointer)} y={plot.top} width={Math.abs(pointer-anchor)} height={plot.h} fill="var(--cyan)" opacity=".14"/>
  {:else if hovered}
   <line x1={x(hovered.time)} x2={x(hovered.time)} y1={plot.top} y2={y(0)} stroke="var(--muted)" stroke-dasharray="3 4"/>
   {#if rx}<circle cx={x(hovered.time)} cy={y(hovered.rx)} r="4" fill="var(--cyan)" stroke="var(--panel)" stroke-width="2"/>{/if}
   {#if tx}<circle cx={x(hovered.time)} cy={y(hovered.tx)} r="4" fill="var(--purple)" stroke="var(--panel)" stroke-width="2"/>{/if}
  {/if}
 </svg>
 <span class="unit">{scale.label}</span>
 {#if !data.length}<div class="nodata">No readings in this time range</div>{/if}
 {#if hovered&&anchor===null}
 <div class="tooltip" style:left={Math.max(0,Math.min(width-168,x(hovered.time)+(x(hovered.time)>width/2?-175:13)))+'px'}>
  <b>{date(hovered.time)} · {clock(hovered.time)}</b>
  {#if rx}<div><span class="cyan">RX</span>{rate(hovered.rx,2)}</div>{/if}
  {#if tx}<div><span class="purple">TX</span>{rate(hovered.tx,2)}</div>{/if}
 </div>
 {/if}
</div>
<style>
.graph{height:100%;width:100%;position:relative;min-width:0;user-select:none;touch-action:pan-y}
svg{display:block;cursor:crosshair;overflow:visible}
text,.unit{font-size:11px;fill:var(--muted);color:var(--muted);font-variant-numeric:tabular-nums}
.unit{position:absolute;left:1px;top:-15px;font-size:10px}
.tooltip{position:absolute;top:15px;padding:12px;width:160px;background:var(--elevated);border:1px solid var(--border-strong);border-radius:3px;box-shadow:var(--shadow);pointer-events:none;font-size:12px}
.tooltip div{display:flex;justify-content:space-between;margin-top:8px;font-variant-numeric:tabular-nums}
.nodata{position:absolute;inset:30% 0 auto;text-align:center;background:var(--panel);padding:14px;color:var(--muted)}
</style>
