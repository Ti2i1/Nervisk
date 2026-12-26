<script lang="ts">
 import {Maximize2,RotateCcw,Minus,Plus} from '@lucide/svelte'
 import type {Device,Snapshot} from './types'
 import {status} from './format'
 import Icon from './Icon.svelte'
 let {snapshot,openDevice,expand,full=false}:{snapshot:Snapshot;openDevice:(d:Device)=>void;expand:()=>void;full?:boolean}=$props()
 type Pos={x:number;y:number}
 let width=$state(450),height=$state(300),zoom=$state(1)
 let drag=$state<{id:string;start:Pos;at:Pos}|null>(null)
 let moved=false
 const simulated=[[49,48],[18,16],[22,47],[77,47],[50,15],[12,80],[36,80],[81,80],[81,16]]
 let canvas=$state<HTMLDivElement>()
 let custom=$state<Record<string,Pos>>({})
 let selected=$state('')
 let warnings=$derived(new Set(snapshot.alarms.filter(a=>!a.closed&&a.severity==='warning').map(a=>a.device)))
 let nodes=$derived.by(()=>{
  const devices=snapshot.devices
  const n=devices.length
  const cols=Math.max(1,Math.ceil(Math.sqrt(n*1.35))),rows=Math.ceil(n/cols)
  return devices.map((device,i)=>{
   const [x,y]=snapshot.mode==='demo'&&simulated[i]?simulated[i]:[((i%cols)+.5)*100/Math.min(n,cols),(Math.floor(i/cols)+.5)*100/rows-3]
   const pos=custom[device.id]??{x,y}
   const state=device.status==='up'&&warnings.has(device.id)?'warning':device.status
   return {id:device.id,device,...pos,state,core:device.id==='demo-0'}
  })
 })
 let links=$derived.by(()=>{
  const byID=new Map(nodes.map(node=>[node.id,node]))
  return snapshot.links.flatMap(link=>{
   const a=byID.get(link.from),b=byID.get(link.to)
   if(!a||!b)return []
   return [{a,b,link,down:a.state==='down'||b.state==='down'}]
  })
 })
 function start(e:PointerEvent,id:string,x:number,y:number){
  moved=false
  if(!full||e.button!==0)return
  drag={id,start:{x:e.clientX,y:e.clientY},at:{x,y}}
  ;(e.currentTarget as HTMLElement).setPointerCapture(e.pointerId)
 }
 function move(e:PointerEvent){
  if(!full||!drag||!canvas)return
  const dx=e.clientX-drag.start.x,dy=e.clientY-drag.start.y
  if(Math.abs(dx)+Math.abs(dy)<5&&!moved)return
  moved=true
  custom[drag.id]={x:Math.min(94,Math.max(6,drag.at.x+dx*100/width)),y:Math.min(90,Math.max(9,drag.at.y+dy*100/height))}
 }
 function finish(){
  if(moved&&full)localStorage.setItem('sn.pos.'+snapshot.mode,JSON.stringify(custom))
  drag=null
 }
 $effect(()=>{
  const current=snapshot.mode
  if(full){try{custom=JSON.parse(localStorage.getItem('sn.pos.'+current)||'{}')}catch{custom={}}}
 })
</script>
<section class={["panel map",{full}]}>
 <div class="panelhead">
  <h2>{full?'Netzwerkkarte':'Topologie'}</h2>
  {#if full}
   <div class="maptools">
    <span class="muted">{links.length} Verbindungen</span>
    <button class="iconbtn" aria-label="Verkleinern" disabled={zoom<=1} onclick={()=>zoom-=.25}><Minus size={16}/></button>
    <span>{zoom*100} %</span>
    <button class="iconbtn" aria-label="Vergrößern" disabled={zoom>=2.5} onclick={()=>zoom+=.25}><Plus size={16}/></button>
    <button class="iconbtn" title="Layout zurücksetzen" aria-label="Layout zurücksetzen" onclick={()=>{custom={};zoom=1;localStorage.removeItem('sn.pos.'+snapshot.mode)}}><RotateCcw size={16}/></button>
   </div>
  {:else}
   <button class="iconbtn" title="Topologie öffnen" aria-label="Topologie öffnen" onclick={expand}><Maximize2 size={16}/></button>
  {/if}
 </div>
 <div class="viewport">
  <div class="mapcanvas" bind:this={canvas} bind:clientWidth={width} bind:clientHeight={height} style:width={zoom*100+'%'} style:height={zoom*100+'%'}>
   <svg width="100%" height="100%" aria-hidden="true">
    {#each links as edge}
     <line x1={edge.a.x+'%'} y1={edge.a.y+'%'} x2={edge.b.x+'%'} y2={edge.b.y+'%'} class={{down:edge.down,strong:selected===edge.a.id||selected===edge.b.id}}/>
    {/each}
   </svg>
   {#each nodes as node (node.id)}
    <button class={["node",node.state,{hub:node.core}]} style:left={node.x+'%'} style:top={node.y+'%'}
     title={node.device.name+' · '+node.device.address+' · '+status[node.state]} aria-label={node.device.name+' öffnen'}
     onpointerenter={()=>selected=node.id} onpointerleave={()=>selected=''}
     onpointerdown={e=>start(e,node.id,node.x,node.y)} onpointermove={move} onpointerup={finish}
     onpointercancel={finish} onclick={e=>{if(!moved||e.detail===0)openDevice(node.device)}}>
     <span class="symbol"><Icon kind={node.device.kind} size={(node.core?21:17)+(full?7:0)}/><i></i></span>
     <span class="name">{node.device.name}</span>
     {#if full}<span class="addr">{node.device.address}</span>{/if}
    </button>
   {/each}
  </div>
 </div>
 <div class="mapfooter">
  {#each ['up','warning','down'] as state}
   <span><i class={'dot '+state}></i>{state==='up'?'Online':state==='down'?'Offline':'Warnung'}</span>
  {/each}
  {#if full}<small class="muted">Geräte zum Verschieben ziehen</small>{/if}
 </div>
</section>
<style>
.map{display:flex;flex-direction:column;min-height:360px;overflow:hidden}
.map.full{height:calc(100vh - 200px);min-height:520px}
.viewport{flex:1;overflow:auto;position:relative;background:radial-gradient(ellipse at center,color-mix(in srgb,var(--cyan) 4%,transparent),transparent 74%),radial-gradient(var(--grid) .85px,transparent 1px);background-size:auto,16px 16px}
.mapcanvas{position:absolute;inset:0;min-height:250px;min-width:330px}
.full .mapcanvas{min-width:720px;min-height:445px}
.maptools,.mapfooter,.mapfooter span{display:flex;align-items:center;gap:7px}
.maptools{font-size:12px}
.maptools .muted{margin-right:14px}
.mapfooter{justify-content:center;gap:19px;color:var(--secondary);font-size:11px;padding:13px;border-top:1px solid var(--border)}
.mapfooter small{margin-left:auto;font-size:12px}
.mapfooter .dot{width:7px;height:7px}
line{stroke:var(--link);stroke-width:1.55}
line.down{stroke:var(--red);stroke-dasharray:4 4;opacity:.7}
line.strong{stroke:var(--cyan);stroke-width:2}
.node{position:absolute;transform:translate(-50%,-50%);padding:0;display:grid;place-items:center;outline-offset:3px;z-index:1}
.node:hover,.node:focus-visible{z-index:3}
.node .symbol{border:1px solid var(--map-border);background:var(--map-node);color:var(--text);border-radius:11px;width:35px;height:35px;display:grid;place-items:center;position:relative;box-shadow:0 2px 6px #0001;transition:transform .15s}
.node .symbol i{position:absolute;width:10px;height:10px;right:-3px;bottom:-2px;border-radius:50%;background:var(--status);border:2px solid var(--panel)}
.node:hover .symbol,.node:focus-visible .symbol{transform:scale(1.11);border-color:var(--cyan)}
.node.hub .symbol{width:43px;height:43px;border-color:var(--cyan);color:var(--cyan);background:var(--accent-bg);box-shadow:0 0 0 5px var(--cyan-tint),0 0 24px var(--cyan-tint)}
.node.down .symbol{border-color:var(--red);color:var(--red);background:var(--danger-bg)}
.node.warning .symbol{border-color:var(--amber);color:var(--amber)}
.node .name,.node .addr{position:absolute;top:calc(100% + 5px);white-space:nowrap;max-width:106px;overflow:hidden;text-overflow:ellipsis;font-size:10px;color:var(--secondary);text-shadow:0 1px var(--panel);font-weight:550;letter-spacing:-.15px;padding:1px 3px;border-radius:3px;background:var(--panel)}
.node.hub .name{color:var(--cyan)}
.full .node{cursor:grab;touch-action:none}
.full .node:active{cursor:grabbing}
.full .node .name{font-size:12px;color:var(--text);max-width:160px}
.full .node .addr{font:11px var(--mono);top:calc(100% + 23px);color:var(--muted);max-width:165px}
.full .node .symbol{width:50px;height:50px;border-radius:14px}
.full .node.hub .symbol{width:60px;height:60px}
</style>
