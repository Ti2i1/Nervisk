<script lang="ts">
 import {ArrowDownLeft,ArrowUpRight,Download,Maximize2,SlidersHorizontal,ChevronLeft,ChevronRight,RotateCcw,ChevronDown,ChartNoAxesCombined} from '@lucide/svelte'
 import type {Snapshot,PortRow,Series,Port} from './types'
 import {api} from './api'
 import {shortName,usage,percentage,rate,scaled,units,unit,stamp,errorText} from './format'
 import Graph from './Graph.svelte'
 let {snapshot,rows,portId=$bindable(),full=false,expand,edit,notify}:{snapshot:Snapshot;rows:PortRow[];portId:string;full?:boolean;expand:()=>void;edit:(port:Port)=>void;notify:(msg:string)=>void}=$props()
 let chosen=$derived(rows.find(row=>row.port.id===portId)??rows[0])
 let port=$derived(chosen?.port)
 let span=$state(3600),fixed=$state(0),custom=$state(false)
 let end=$derived(fixed||snapshot.time),from=$derived(end-span)
 let series=$state<Series>(),previous=$state<Series>(),source=$state('')
 let chartError=$state(''),compare=$state(false),showThreshold=$state(false),rx=$state(true),tx=$state(true),exporting=$state(false)
 const ranges=[{s:900,name:'15 Min.'},{s:3600,name:'1 Std.'},{s:21600,name:'6 Std.'},{s:86400,name:'24 Std.'},{s:604800,name:'7 Tage'}]
 let earliest=$derived(snapshot.time-604800)
 let canCompare=$derived(from-span>=earliest)
 let chartKey=$derived([snapshot.mode,port?.id,span,fixed,compare].join('|'))
 $effect(()=>{
  const id=port?.id
  const key=chartKey
  const start=from,stop=end,mode=snapshot.mode
  const enabled=compare&&canCompare
  let stale=false
  if(!id)return
  Promise.all([api.history(mode,id,start,stop),enabled?api.history(mode,id,start-span,start):undefined])
   .then(([s,p])=>{if(!stale){series=s;previous=p;source=key;chartError=''}})
   .catch(err=>{if(!stale)chartError=errorText(err)})
  return ()=>{stale=true}
 })
 function range(s:number){span=s;fixed=0;custom=false;if(!canCompare)compare=false}
 function zoom(a:number,b:number){span=b-a;fixed=b;custom=true;if(!canCompare)compare=false}
 function move(dir:number){
  const next=end+dir*span
  fixed=next>=snapshot.time?0:Math.max(earliest+span,next)
  if(!canCompare)compare=false
 }
 async function exportData(){
  exporting=true
  try{if(await api.export(snapshot.mode,port.id,from,end))notify('CSV exportiert')}catch(e){notify(errorText(e))}
  finally{exporting=false}
 }
 let stats=$derived.by(()=>{
  const pts=series?.points.filter(p=>p.valid)??[]
  const value=(key:'rx'|'tx')=>{
   const values=pts.map(p=>p[key])
   return {avg:values.reduce((sum,v)=>sum+v,0)/values.length,max:Math.max(...values)}
  }
  return pts.length?{rx:value('rx'),tx:value('tx')}:null
 })
</script>
<section class={['panel traffic',{full}]}>
 <div class="panelhead">
  <h2>Port-Traffic</h2>
  {#if port}
  <label class="portselect" title={chosen.device.name+' · '+port.name+' '+port.alias}>
   <span>{chosen.device.name} <i>/</i> {shortName(port.name)}</span><ChevronDown size={14}/>
   <select aria-label="Netzwerkport" value={port.id} onchange={e=>portId=e.currentTarget.value}>
   {#each snapshot.devices as d}
    {#if d.ports.length}<optgroup label={d.name}>
     {#each d.ports as p}<option value={p.id}>{p.name}{p.alias?' · '+p.alias:''}</option>{/each}
    </optgroup>{/if}
   {/each}
   </select>
  </label>
  {#if full}
   <button class="btn" onclick={exportData} disabled={exporting}><Download size={15}/>CSV</button>
  {:else}
   <button class="iconbtn" title="Traffic-Analyse öffnen" aria-label="Traffic-Analyse öffnen" onclick={expand}><Maximize2 size={16}/></button>
  {/if}
  {/if}
 </div>
 {#if port}
 <div class="metrics">
  {#each (['rx','tx'] as const) as key}
   {const enabled=$derived(key==='rx'?rx:tx)}
   <button class={['metric',key,{off:!enabled}]} aria-pressed={enabled} onclick={()=>{if(key==='rx'){rx=!rx;if(!rx)tx=true}else{tx=!tx;if(!tx)rx=true}}}>
    <span>{#if key==='rx'}<ArrowDownLeft size={16}/>Empfang{:else}<ArrowUpRight size={16}/>Versand{/if} <small>{key.toUpperCase()}</small></span>
    <strong>{port.valid?scaled(port[key]):'–'}</strong>
    <b>{port.valid?units[unit(port[key])]:''}</b>
   </button>
  {/each}
  <div class="ranges">
   {#each ranges as r}
    <button class={{active:!custom&&span===r.s}} onclick={()=>range(r.s)}>{r.name}</button>
   {/each}
  </div>
 </div>
 {#if full||fixed}
  <div class="window row">
   <button class="iconbtn" aria-label="Vorheriger Zeitraum" disabled={from<=earliest} onclick={()=>move(-1)}><ChevronLeft size={16}/></button>
   <span>{stamp(from)} – {stamp(end)}</span>
   <button aria-label="Nächster Zeitraum" class="iconbtn" disabled={!fixed} onclick={()=>move(1)}><ChevronRight size={16}/></button>
   {#if fixed}<button class="textbtn" onclick={()=>range(3600)}><RotateCcw size={14}/>Zurück</button>{/if}
   {#if full}
    <label class="row"><input type="checkbox" disabled={!canCompare} bind:checked={compare}/>Vorzeitraum</label>
    {#if port.speed}<label class="row"><input type="checkbox" bind:checked={showThreshold}/>Grenzwert</label>{/if}
   {/if}
  </div>
 {/if}
 <div class="chart">
  {#if chartError}<div class="empty">{chartError}</div>
  {:else if series&&source===chartKey}
   <Graph {series} previous={compare?previous:undefined} {rx} {tx} threshold={showThreshold?port.speed*port.threshold/100:0} {zoom}/>
  {:else}<div class="empty">Lade Messwerte …</div>{/if}
 </div>
 {#if full}
  <div class="foot">
   <span>Zeitraum zum Zoomen im Diagramm markieren</span>
   {#if previous&&compare}<span>Gestrichelt · {stamp(previous.start)} – {stamp(previous.end)}</span>{/if}
  </div>
  <div class="details">
   <div><small>Auslastung jetzt</small><b>{percentage(usage(port))}</b></div>
   <div><small>Portgeschwindigkeit</small><b>{port.speed?rate(port.speed,0):'–'}</b></div>
   {#each (['rx','tx'] as const) as key}
    <div><small>{key.toUpperCase()} · Ø / Spitze</small><b>{stats?rate(stats[key].avg)+' / '+rate(stats[key].max):'–'}</b></div>
   {/each}
   <button class="btn" disabled={!port.speed} title="Grenzwert ändern" onclick={()=>edit(port)}><SlidersHorizontal size={15}/>{port.speed?port.threshold+' %':'–'}</button>
  </div>
 {/if}
 {:else}
 <div class="empty"><ChartNoAxesCombined size={25}/>Keine messbare Schnittstelle vorhanden</div>
 {/if}
</section>
<style>
.traffic{display:flex;flex-direction:column;min-width:0}
.panelhead{gap:10px}
.portselect{border:1px solid var(--border-strong);background:var(--button);border-radius:8px;display:flex;align-items:center;padding:7px 10px;gap:12px;cursor:pointer;position:relative;font-size:12px;min-width:0;color:var(--secondary)}
.portselect:focus-within{outline:2px solid var(--cyan)}
.portselect span{overflow:hidden;text-overflow:ellipsis;white-space:nowrap;max-width:250px}
.portselect i{color:var(--muted);font-style:normal;padding:0 3px}
.portselect select{opacity:0;position:absolute;inset:0;width:100%;height:100%;cursor:pointer}
.metrics{display:flex;align-items:center;gap:clamp(16px,2vw,34px);padding:10px 22px 4px;flex-wrap:wrap}
.metric{text-align:left;padding:0;white-space:nowrap}
.metric.rx{color:var(--cyan)}
.metric.tx{color:var(--purple)}
.metric.off{opacity:.42}
.metric span{font-size:12px;color:var(--secondary);display:flex;align-items:center;gap:5px;margin-bottom:3px}
.metric :global(svg){stroke-width:2.5}
.rx :global(svg){color:var(--cyan)}
.tx :global(svg){color:var(--purple)}
.metric small{font-size:10px;color:var(--muted)}
.metric strong{font-size:26px;letter-spacing:-.9px;line-height:1.2;font-weight:600;font-variant-numeric:tabular-nums}
.metric b{font-size:13px;font-weight:500;letter-spacing:-.3px}
.ranges{margin-left:auto;display:flex;background:var(--well);padding:3px;gap:2px;border-radius:8px;align-self:center}
.ranges button{font-size:11px;color:var(--secondary);padding:6px clamp(5px,.6vw,10px);white-space:nowrap;border-radius:5px;font-weight:500}
.ranges button:hover{color:var(--text)}
.ranges button.active{background:var(--selected);color:var(--text);box-shadow:0 1px 3px #0001}
.chart{margin:29px 13px 20px;flex:1;min-height:184px;position:relative}
.chart>.empty{position:absolute;inset:0}
.full .chart{min-height:285px;height:calc(100vh - 575px);flex:none}
.window{padding:10px 22px 0;color:var(--secondary);font-size:12px;gap:6px;flex-wrap:wrap}
.window label:first-of-type{margin-left:auto}
.window label{cursor:pointer;gap:5px;margin-right:8px}
.foot{padding:0 22px 14px;display:flex;gap:15px;justify-content:space-between;font-size:11px;color:var(--muted)}
.details{display:flex;align-items:center;justify-content:space-between;gap:16px;border-top:1px solid var(--border);padding:18px 22px;flex-wrap:wrap}
.details div{display:grid;gap:7px}
.details b{font-size:13px;font-weight:550}
@media(max-width:1220px){.ranges{margin-left:0}.metrics{gap:12px 25px}.chart{min-height:154px}}
@media(max-width:600px){.panelhead{flex-wrap:wrap}.portselect{max-width:80%;order:3}.chart{min-height:200px}.window label:first-of-type{margin:0}}
</style>
