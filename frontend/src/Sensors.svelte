<script lang="ts">
 import {Activity,Search,Download,ChevronRight} from '@lucide/svelte'
 import type {Snapshot,Device,Sensor,Trend,TrendPoint} from './types'
 import {api} from './api'
 import {clock,date,stamp,num,errorText} from './format'

 let {snapshot,device,finished}:{snapshot:Snapshot;device:Device;finished:(message:string)=>void}=$props()
 let query=$state(''),selected=$state(''),hours=$state(24),error=$state('')
 let data=$state.raw<{key:string;trend:Trend}>()
 let width=$state(640),pointer=$state<number|null>(null)
 const names:Record<string,string>={cpu:'Prozessor',memory:'Speicher',storage:'Datenträger',fan:'Kühlung',temperature:'Temperatur',voltage:'Spannung',current:'Strom',optics:'Optik',supply:'Stromversorgung',power:'Leistung',poe:'Power over Ethernet',humidity:'Luftfeuchte',frequency:'Frequenz',network:'Netzwerk',state:'Status'}
 const states={up:'OK',warning:'Warnung',down:'Fehler',unknown:'Unbekannt',disabled:'Inaktiv'}
 const ranges=[{h:3,title:'3 Std.'},{h:24,title:'24 Std.'},{h:168,title:'7 Tage'}]
 let filtered=$derived((device.sensors??[]).filter(s=>[s.name,s.source,names[s.category]].join(' ').toLowerCase().includes(query.trim().toLowerCase())))
 let sensor=$derived(filtered.find(s=>s.id===selected)??filtered[0])
 let key=$derived([snapshot.mode,device.id,sensor?.id,sensor?.unit,hours].join(':'))
 let trend=$derived(data?.key===key?data.trend:undefined)
 let points=$derived(trend?.points??[])
 $effect(()=>{
  const id=key
  if(!sensor?.unit)return
  let stale=false
  api.trend(snapshot.mode,device.id,sensor.id,hours).then(r=>{
    if(!stale){error='';data={key:id,trend:r}}
  }).catch(e=>{if(!stale)error=errorText(e)})
  return ()=>{stale=true}
 })
 function format(s:Sensor,v:number|null,short=false){
  if(v===null)return s.unit?'–':(s.note||states[s.status])
  if(s.unit==='B'){
    const n=Math.max(0,Math.min(5,Math.floor(Math.log(Math.max(v,1))/Math.log(1024))))
    return num(v/1024**n,n?(short?Math.max(1,Math.min(4,-Math.floor(Math.log10(Math.max(.00001,(stats.hi-stats.lo)/4/1024**n))))):2):0)+' '+['B','KiB','MiB','GiB','TiB','PiB'][n]
  }
  if(s.unit==='W'&&v!==0&&Math.abs(v)<.1){
   return Math.abs(v)<.001?num(v*1e6,1)+' µW':num(v*1000,2)+' mW'
  }
  const digits=short?Math.min(5,Math.max(1,-Math.floor(Math.log10(Math.max(.000001,(stats.hi-stats.lo)/4))))):s.unit==='U/min'?0:s.unit==='°C'||s.unit==='%'?1:2
  return num(v,digits)+' '+(s.unit??'')
 }
 let stats=$derived.by(()=>{
  if(!points.length)return {min:0,max:0,mean:0,lo:0,hi:1}
  const min=Math.min(...points.map(p=>p.low)),max=Math.max(...points.map(p=>p.high))
  const mean=points.reduce((sum,p)=>sum+p.mean*p.samples,0)/points.reduce((n,p)=>n+p.samples,0)
  const pad=Math.max((max-min)*.15,Math.abs(max)*.01,.000001)
  return {min,max,mean,lo:min>=0?Math.max(0,min-pad):min-pad,hi:max+pad}
 })
 const left=90,top=16,height=170
 let plotWidth=$derived(Math.max(1,width-left-18))
 const x=(t:number)=>left+plotWidth*(t-(trend?.start??0))/Math.max(1,(trend?.end??1)-(trend?.start??0))
 const y=(n:number)=>top+height*(stats.hi-n)/(stats.hi-stats.lo)
 let lines=$derived.by(()=>{
  const chunks:TrendPoint[][]=[]
  for(const p of points){
    const current=chunks.at(-1)
    if(!current||p.time-current.at(-1)!.time>(trend?.step??300))chunks.push([p])
    else current.push(p)
  }
  const pos=(p:TrendPoint,k:'mean'|'high'|'low')=>x(p.time).toFixed(2)+','+y(p[k]).toFixed(2)
  return chunks.map(group=>({
   path:group.map(p=>pos(p,'mean')).join(' '),
   area:group.map(p=>pos(p,'high')).concat(group.slice().reverse().map(p=>pos(p,'low'))).join(' '),
   single:group.length===1?group[0]:null
  }))
 })
 let hit=$derived.by(()=>{
  if(pointer===null||!points.length||!trend)return
  const at=trend.start+(pointer-left)*(trend.end-trend.start)/plotWidth
  const nearest=points.reduce((a,b)=>Math.abs(a.time-at)<Math.abs(b.time-at)?a:b)
  if(Math.abs(nearest.time-at)<=trend.step*.75)return nearest
 })
 async function download(){
  if(!trend||!sensor)return
  const lines=['source,device_id,sensor_id,unit,timestamp_utc,step_seconds,count,min,mean,max']
  for(const p of points)lines.push([snapshot.mode,device.id,sensor.id,sensor.unit,new Date(1000*p.time).toISOString(),trend.step,p.samples,p.low,p.mean,p.high].join(','))
  try{if(await api.save(lines.join('\r\n')+'\r\n','Sensor-'+snapshot.mode))finished('Messwerte exportiert')}catch(e){finished(errorText(e))}
 }
</script>

<section class="panel instruments">
 <div class="picker">
  <label><Search size={16}/><input aria-label="Messwerte filtern" placeholder="Messwerte filtern" type="search" bind:value={query}/></label>
  <div class="choices">
   {#each filtered as s (s.id)}
    <button class={['instrument',s.status,{active:s.id===sensor?.id}]} aria-label={s.name} aria-pressed={s.id===sensor?.id} onclick={()=>selected=s.id}>
     <i class="dot"></i>
     <span>{s.name}<small>{names[s.category]??s.category}</small></span>
     <b>{format(s,s.value)}</b><ChevronRight size={14}/>
    </button>
   {/each}
  </div>
 </div>
 {#if sensor}
  <div class="details">
   <div class="instrument-head">
    <div><h2>{sensor.name}</h2><small>{names[sensor.category]??sensor.category} · {sensor.source}</small></div>
    <span class={['badge',sensor.status]}><i class="dot"></i>{states[sensor.status]}</span>
    {#if sensor.unit}
     <button class="btn" aria-label="Messwerte als CSV" title="Messwerte als CSV" onclick={download} disabled={!points.length}><Download size={15}/>CSV</button>
    {/if}
   </div>
   <div class="reading">
    <strong>{format(sensor,sensor.value)}</strong>
    {#if sensor.capacity&&sensor.value!==null}
     <span>von {format(sensor,sensor.capacity)} · {format(sensor,Math.max(0,sensor.capacity-sensor.value))} frei</span>
    {/if}
    {#if sensor.note&&sensor.unit}<span>{sensor.note}</span>{/if}
   </div>
   {#if sensor.unit}
    <div class="charthead">
     <small class="row"><i></i>Mittelwert<span></span>Min. bis Max.</small>
     <div class="tabs">
      {#each ranges as r}
       <button class={{active:hours===r.h}} aria-pressed={hours===r.h} onclick={()=>hours=r.h}>{r.title}</button>
      {/each}
     </div>
    </div>
    {#if error}<div class="notice">{error}</div>
    {:else if trend&&points.length}
     <div class="trend" bind:clientWidth={width}>
      <svg {width} height="222" role="img" aria-label={'Verlauf · '+sensor.name} onpointermove={e=>pointer=e.clientX-e.currentTarget.getBoundingClientRect().left} onpointerleave={()=>pointer=null}>
       {#each [0,.25,.5,.75,1] as scale}
        <line x1={left} x2={left+plotWidth} y1={top+scale*height} y2={top+scale*height} stroke="var(--grid)" stroke-dasharray="3 4"/>
        <text x={left-9} y={top+scale*height+4} text-anchor="end">{format(sensor,stats.hi-scale*(stats.hi-stats.lo),true)}</text>
       {/each}
       {#each Array.from({length:width<450?3:6},(_,i)=>i/(width<450?2:5)) as fraction}
        {const ts=$derived(trend.start+fraction*(trend.end-trend.start))}
        <text x={left+fraction*plotWidth} y="211" text-anchor={fraction===0?'start':fraction===1?'end':'middle'}>{hours===168?date(ts):hours===24&&width>610&&(fraction===0||fraction===1)?date(ts)+' '+clock(ts,false):clock(ts,false)}</text>
       {/each}
       {#each lines as line}
        {#if line.single}
         <line x1={x(line.single.time)} x2={x(line.single.time)} y1={y(line.single.low)} y2={y(line.single.high)} stroke="var(--cyan)" stroke-width="2"/>
         <circle cx={x(line.single.time)} cy={y(line.single.mean)} r="3" fill="var(--cyan)"/>
        {:else}
         <polygon points={line.area} fill="var(--cyan)" fill-opacity=".14"/>
         <polyline points={line.path} stroke="var(--cyan)" stroke-width="1.8" stroke-linejoin="round" fill="none"/>
        {/if}
       {/each}
       {#if hit}
        <line x1={x(hit.time)} x2={x(hit.time)} y1={top} y2={top+height} stroke="var(--secondary)" stroke-dasharray="3 4"/>
        <circle cx={x(hit.time)} cy={y(hit.mean)} r="4" fill="var(--cyan)" stroke="var(--panel)"/>
       {/if}
      </svg>
      {#if hit}
       <div class="tip" style:left={Math.max(0,Math.min(width-175,x(hit.time)+(x(hit.time)>width*.6?-172:12)))+'px'}>
        <b>{stamp(hit.time)}</b>
        <span>Min. {format(sensor,hit.low)}</span><span>Ø {format(sensor,hit.mean)}</span><span>Max. {format(sensor,hit.high)}</span>
       </div>
      {/if}
     </div>
     <div class="range-stats">
      <div><small>Minimum</small>{format(sensor,stats.min)}</div>
      <div><small>Mittelwert</small>{format(sensor,stats.mean)}</div>
      <div><small>Maximum</small>{format(sensor,stats.max)}</div>
     </div>
     <small class="resolution">{trend.step/60} Min. pro Intervall · fehlende Messungen bleiben leer</small>
    {:else if !trend}<div class="empty">Lade Messwerte …</div>
    {:else}<div class="empty">Noch keine Messungen im gewählten Zeitraum.</div>{/if}
   {:else}
    <div class="empty"><Activity size={21}/>Dieses Bauteil meldet einen Zustand ohne numerischen Messwert.</div>
   {/if}
  </div>
 {:else}<div class="empty">Keine passenden Messwerte.</div>{/if}
</section>
<style>
 .instruments{display:grid;grid-template-columns:minmax(265px,33%) minmax(0,1fr);overflow:hidden;margin-bottom:18px}
 .picker{border-right:1px solid var(--border)}
 label{display:flex;align-items:center;gap:8px;color:var(--muted);background:var(--well);padding:0 12px;border:1px solid var(--border);border-radius:8px;margin:16px}
 label:focus-within{border-color:var(--cyan)}
 input{border:none;background:none;outline:none;color:var(--text);flex:1;padding:10px 0}
 .choices{max-height:448px;overflow:auto;scrollbar-color:var(--border-strong) transparent}
 .instrument{width:100%;display:flex;align-items:center;gap:10px;text-align:left;padding:13px 15px;border-top:1px solid var(--border);font-size:12px}
 .instrument:hover{background:var(--hover)}
 .instrument.active{background:var(--cyan-tint);box-shadow:inset 3px 0 var(--cyan)}
 .instrument span{min-width:0;overflow-wrap:anywhere}
 .instrument b{margin-left:auto;font-size:12px;font-weight:550;white-space:nowrap;font-variant-numeric:tabular-nums}
 small{display:block;color:var(--muted);font-size:11.5px}
 .instrument small,.instrument-head small{margin-top:4px}
 .details{padding:20px 24px;min-width:0}
 .instrument-head,.charthead,.reading,.range-stats{display:flex;gap:12px;align-items:center;flex-wrap:wrap}
 .instrument-head>div{margin-right:auto;overflow-wrap:anywhere;min-width:0}
 .reading{margin:19px 0 15px;color:var(--secondary);font-size:12px;align-items:baseline}
 .reading strong{color:var(--text);font-size:25px;letter-spacing:-.7px;font-weight:580}
 .charthead{justify-content:space-between;margin-bottom:10px}
 .charthead small{display:flex;flex-wrap:wrap;color:var(--secondary)}
 .charthead i{width:16px;height:2px;background:var(--cyan)}
 .charthead span{width:13px;height:10px;background:var(--cyan);opacity:.25;margin-left:4px}
 .trend{width:100%;position:relative}
 svg{display:block;touch-action:pan-y}
 svg text{font:11px Inter,sans-serif;fill:var(--muted);font-variant-numeric:tabular-nums}
 .tip{position:absolute;top:15px;display:grid;gap:6px;min-width:151px;pointer-events:none;background:var(--elevated);border:1px solid var(--border-strong);font-size:12px;padding:12px;border-radius:9px;box-shadow:var(--shadow)}
 .range-stats{margin-top:16px;border-top:1px solid var(--border);padding-top:15px}
 .range-stats div{flex:1;min-width:90px;font-size:15px;font-weight:550}
 .range-stats small{margin-bottom:5px;font-weight:420}
 .resolution{margin-top:16px}
 @media(max-width:980px){.instruments{grid-template-columns:minmax(0,1fr)}.picker{border-right:none;border-bottom:1px solid var(--border)}.choices{max-height:180px}.details{padding:18px 14px}}
</style>
