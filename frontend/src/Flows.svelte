<script lang="ts">
 import {Download,Radio,ArrowUpRight,ArrowDownLeft,ChartPie,Activity} from '@lucide/svelte'
 import type {Snapshot,FlowReport,FlowRow} from './types'
 import {api} from './api'
 import {clock,errorText,num} from './format'

 let {snapshot,notify}:{snapshot:Snapshot;notify:(msg:string)=>void}=$props()
 let minutes=$state(15),exporter=$state(''),report=$state.raw<FlowReport>(),error=$state('')
 let ports=$state(false)
 const int=new Intl.NumberFormat('en-GB',{maximumFractionDigits:0})
 const colors=['var(--cyan)','var(--purple)','var(--green)','var(--amber)','var(--red)','var(--muted)']
 function size(value:number){
  const n=Math.min(6,Math.floor(Math.log10(Math.max(1,value))/3))
  return num(value/1000**n,n?2:0)+' '+['B','kB','MB','GB','TB','PB','EB'][n]
 }
 function share(value:number){
  const percent=100*value/(report?.total.bytes||1)
  return percent>0&&percent<.1?'< 0.1%':num(percent,1)+'%'
 }
 const protocols=$derived.by(()=>{
  if(!report)return []
  const list=report.protocols.slice(0,5).map(r=>({name:r.name,bytes:r.bytes}))
  const rest=report.total.bytes-list.reduce((n,r)=>n+r.bytes,0)
  if(rest>0)list.push({name:'Other',bytes:rest})
  return list
 })
 const donut=$derived.by(()=>{
  let start=0
  return 'conic-gradient('+protocols.map((r,i)=>{
   const end=start+100*r.bytes/(report?.total.bytes||1)
   const range=colors[i]+' '+start+'% '+end+'%'
   start=end
   return range
  }).join(',')+')'
 })
 const peak=$derived(Math.max(1,...(report?.series.map(r=>r.bytes)??[])))
 $effect(()=>{
  let stale=false
  api.flows(snapshot.mode,minutes,exporter).then(r=>{if(!stale){report=r;error=''}}).catch(e=>{if(!stale)error=errorText(e)})
  return ()=>{stale=true}
 })
 async function download(){
  if(!report)return
  const lines=['source,exporter,from_utc,until_utc,group,key,bytes,packets,records,sampled,overflow,dropped_datagrams_total,discarded_records']
  const iso=(ts:number)=>new Date(ts*1000).toISOString()
  const common=[snapshot.mode,exporter||'all']
  for(const field of ['sources','destinations','ports','protocols','formats'] as const){
   for(const r of report[field]){
    lines.push([...common,iso(report.start),iso(report.end),field,r.name,r.bytes,r.packets,r.records,r.sampled,r.overflow,report.dropped,report.discarded].join(','))
   }
  }
  for(const r of report.series){
   lines.push([...common,iso(r.time),iso(Math.min(r.time+60,report.end)),'minute','',r.bytes,r.packets,r.records,r.sampled,r.overflow,report.dropped,report.discarded].join(','))
  }
  try{
   if(await api.save(lines.join('\r\n')+'\r\n','Flows-'+snapshot.mode))notify('Flow report exported')
  }catch(e){notify(errorText(e))}
 }
</script>

{#snippet ranking(rows: FlowRow[],color:string)}
 <div class="ranking" style:--bar={color}>
  {#each rows as row,i}
   <div class="entry">
    <small>{i+1}</small>
    <div>
     <div class="caption"><span class="mono" title={row.name}>{row.name}</span><b>{size(row.bytes)}</b></div>
     <div class="meter"><i style:width={100*row.bytes/rows[0].bytes+'%'}></i></div>
    </div>
    <span>{share(row.bytes)}</span>
   </div>
  {:else}
   <p>No matching destination ports in these records.</p>
  {/each}
 </div>
{/snippet}

{#if error}
 <div role="alert" class="notice">{error}</div>
{:else if report}
 {#if !report.enabled && !report.exporters.length}
  <section class="panel setup">
   <Radio size={25} class="cyan"/>
   <h2>Flow receiver is off</h2>
   <p>To receive NetFlow v5 or v9, IPFIX or sFlow v5 over UDP, start SteadyNet with a local address and a list of allowed senders.</p>
   <code>-flows 127.0.0.1:2055 -exporters 127.0.0.1</code>
   <p>This example accepts local packets only. For a switch, use the local management address and the source IP of the switch. Restrict unencrypted UDP traffic to a trusted network.</p>
  </section>
 {:else}
  <div class="flow-controls">
   <div class="row"><Radio size={16} class="cyan"/><span>{snapshot.mode==='demo'?'Simulated exports':report.enabled?'UDP · '+report.bind:'Saved minutes · receiver off'}</span></div>
   <select aria-label="Flow exporter" value={exporter} onchange={e=>{exporter=e.currentTarget.value;report=undefined}}>
    <option value="">All exporters</option>
    {#each report.exporters as sender}<option value={sender}>{sender}</option>{/each}
   </select>
   <div class="tabs">{#each [5,15,60] as range}
    <button class={{active:minutes===range}} aria-pressed={minutes===range} onclick={()=>{if(minutes!==range){minutes=range;report=undefined}}}>{range} min</button>
   {/each}</div>
   <button class="btn" disabled={!report.total.records} onclick={download}><Download size={15}/>Export flows</button>
  </div>
  {#if report.dropped||report.discarded||report.total.overflow}
   <div class="notice" role="status">
    {#if report.dropped}{int.format(report.dropped)} datagrams rejected or truncated since startup.{/if}
    {#if report.discarded}{int.format(report.discarded)} records omitted because the memory limit was reached.{/if}
    {#if report.total.overflow}Counter limit reached. Totals are incomplete.{/if}
   </div>
  {/if}
  {#if !report.total.records}
   <section class="panel setup">
    <Activity class="cyan" size={24}/>
    <h2>Waiting for flows</h2>
    <p>No records match this selection yet. NetFlow v9 and IPFIX require a template from the exporter. This view refreshes every five seconds.</p>
   </section>
  {:else}
   <div class="flow-grid">
    <section class="panel">
     <div class="panelhead"><h2 class="row"><Activity size={17}/>Traffic volume</h2><small>{report.formats.map(r=>r.name).join(' · ')}</small></div>
     <div class="volume">
      <strong>{size(report.total.bytes)}</strong>
      <span>{int.format(report.total.packets)} packets</span>
      <span>{int.format(report.total.records)} records</span>
     </div>
     <div class="histogram" aria-label="Traffic volume per minute" role="img">
      {#each report.series as point}
       <div title={clock(point.time,false)+' · '+size(point.bytes)+' · '+int.format(point.records)+' records'}>
        <i style:height={100*point.bytes/peak+'%'}></i>
       </div>
      {/each}
     </div>
     <div class="axis"><span>{clock(report.start,false)}</span><span>per minute</span><span>{clock(report.end,false)}</span></div>
    </section>
    <section class="panel">
     <div class="panelhead"><h2 class="row"><ChartPie size={17}/>Protocols</h2><small>by volume</small></div>
     <div class="mix">
      <div class="donut" style:background={donut} aria-hidden="true"><div><strong>{share(protocols[0].bytes)}</strong><small>{protocols[0].name}</small></div></div>
      <div class="legend">
       {#each protocols as row,i}
        <div title={size(row.bytes)}><i style:background={colors[i]}></i>{row.name}<b>{share(row.bytes)}</b></div>
       {/each}
      </div>
     </div>
    </section>
    <section class="panel">
     <div class="panelhead"><h2 class="row"><ArrowUpRight size={17} class="cyan"/>Top Talkers</h2><small>Source addresses</small></div>
     {@render ranking(report.sources,'var(--cyan)')}
    </section>
    <section class="panel">
     <div class="panelhead"><h2 class="row"><ArrowDownLeft size={17} class="purple"/>Destinations</h2>
      <div class="tabs">
       <button class={{active:!ports}} onclick={()=>ports=false}>Addresses</button>
       <button class={{active:ports}} onclick={()=>ports=true}>Destination ports</button>
      </div>
     </div>
     {@render ranking(ports?report.ports:report.destinations,'var(--purple)')}
    </section>
   </div>
   <p class="footnote">Rankings show up to ten entries per group, based on receipt time. The current minute is still in progress.
    {#if report.total.sampled}SteadyNet scales sFlow traffic by the reported sampling rate and uses the reported counts for NetFlow and IPFIX.{/if}
    {#if !exporter&&report.exporters.length>1}Multiple exporters may report the same traffic.{/if}
   </p>
  {/if}
 {/if}
{:else}
 <div class="muted" role="status">Loading flows…</div>
{/if}

<style>
 .flow-controls{display:flex;align-items:center;gap:12px;flex-wrap:wrap;margin-bottom:var(--gap)}
 .flow-controls .row{margin-right:auto;font-size:13px;color:var(--secondary);overflow-wrap:anywhere}
 select{padding:9px 14px;max-width:100%}
 .flow-grid{display:grid;grid-template-columns:1.15fr 1fr;gap:var(--gap)}
 .panelhead{gap:10px;flex-wrap:wrap}
 .panelhead small{text-align:right}
 .volume{padding:0 20px;display:flex;align-items:baseline;gap:16px;flex-wrap:wrap;font-size:12px;color:var(--secondary)}
 strong{font-weight:600;letter-spacing:-.7px;font-size:24px;color:var(--text)}
 .histogram{margin:18px 20px 8px;display:flex;height:110px;gap:4px;border-bottom:1px solid var(--grid);background:repeating-linear-gradient(to top,transparent 0,transparent calc(25% - 1px),var(--border) calc(25% - 1px),var(--border) 25%)}
 .histogram div{flex:1;display:flex;align-items:end;justify-content:center}
 .histogram i{display:block;width:100%;max-width:68px;border-radius:4px 4px 0 0;background:linear-gradient(to bottom,var(--cyan),color-mix(in srgb,var(--cyan) 44%,var(--panel)))}
 .histogram div:hover i{background:var(--cyan)}
 .axis{display:flex;justify-content:space-between;font-size:11px;color:var(--muted);padding:0 20px 20px;font-variant-numeric:tabular-nums}
 .mix{display:flex;align-items:center;justify-content:space-evenly;flex-wrap:wrap;padding:6px 22px 24px;gap:20px}
 .donut{width:156px;aspect-ratio:1;border-radius:50%;display:grid;place-items:center}
 .donut div{width:78%;height:78%;background:var(--panel);border-radius:50%;display:flex;align-items:center;justify-content:center;flex-direction:column;gap:4px}
 .donut strong{font-size:21px}
 .legend{min-width:145px;flex:1;max-width:250px}
 .legend div{display:flex;align-items:center;gap:9px;padding:6px 0;font-size:13px}
 b{font-size:12px;font-weight:540;white-space:nowrap;font-variant-numeric:tabular-nums}
 .legend b{margin-left:auto;color:var(--secondary)}
 .legend i{width:9px;height:9px;border-radius:3px}
 .ranking{padding:0 20px 18px}
 .entry{display:grid;grid-template-columns:18px minmax(0,1fr) 60px;align-items:center;gap:12px;padding:10px 0}
 .entry>span{font-size:12px;color:var(--secondary);text-align:right;font-variant-numeric:tabular-nums}
 .meter{height:4px;border-radius:3px;background:var(--grid);margin-top:7px}
 .meter i{height:100%;background:var(--bar);display:block;border-radius:3px}
 .caption{display:flex;align-items:center;justify-content:space-between;gap:8px;flex-wrap:wrap}
 .caption span{overflow-wrap:anywhere;min-width:0}
 p{color:var(--secondary);line-height:1.6;font-size:13px}
 .footnote{color:var(--muted);margin:15px 0;font-size:12px}
 .setup{padding:28px;display:grid;gap:14px}
 .setup p{max-width:670px}
 code{font:13px var(--mono);padding:12px 16px;background:var(--well);border-radius:3px;width:fit-content;overflow-wrap:anywhere;max-width:100%}
 @media(max-width:1090px){.flow-grid{grid-template-columns:1fr}}
 @media(max-width:500px){.entry{grid-template-columns:15px minmax(0,1fr) 48px;gap:7px}.ranking{padding:0 14px 14px}.volume{gap:9px}.histogram{gap:1px}.panelhead small{text-align:left}.setup{padding:18px}}
</style>
