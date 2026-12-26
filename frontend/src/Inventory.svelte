<script lang="ts">
 import {Search,ChevronRight,ChartSpline,SlidersHorizontal,ArrowDownLeft,ArrowUpRight,ArrowUpDown,ArrowLeft} from '@lucide/svelte'
 import type {Device,Snapshot,Port} from './types'
 import {kind,status,rate,num,stamp,uptime,usage,percentage} from './format'
 import Maintenance from './Maintenance.svelte'
 import Icon from './Icon.svelte'
 import Sensors from './Sensors.svelte'
 let view=$state<'ports'|'sensors'>('ports')
 let {finished,snapshot,openDevice,showPort,edit,detail,back }:{finished:(msg:string)=>void;snapshot:Snapshot;openDevice:(d:Device)=>void;showPort:(p:Port)=>void;edit:(p:Port)=>void;detail?:Device;back:()=>void}=$props()
 let sensorsOpen=$derived(!!detail?.sensors?.length&&(view==='sensors'||!detail.ports.length))
 let filter=$state(''),site=$state(''),filterState=$state(''),sort=$state<'name'|'site'|'status'|'usage'>('name'),desc=$state(false)
 const sites=$derived([...new Set(snapshot.devices.map(d=>d.site))])
 const loading=(d:Device)=>Math.max(-1,...d.ports.map(p=>usage(p)??-1))
 function sortBy(k:typeof sort){desc=k===sort?!desc:k==='usage';sort=k}
 let devices=$derived(snapshot.devices.filter(d=>
  (!site||d.site===site)&&(!filterState||d.status===filterState)&&[d.name,d.address,d.model,d.vendor,d.site,kind[d.kind]??d.kind].join(' ').toLowerCase().includes(filter.toLowerCase().trim())
 ).sort((a,b)=>(desc?-1:1)*(sort==='usage'?loading(a)-loading(b):a[sort].localeCompare(b[sort],'de',{numeric:true}))))
</script>

{#if detail}
 <div class="detail-title row">
 <button class="btn" onclick={back}><ArrowLeft size={15}/>Geräteliste</button>
 <Maintenance {snapshot} device={detail} {finished}/><span class="muted">{detail.site}</span><ChevronRight size={14}/><b>{detail.name}</b>
 </div>
 <section class="panel device">
  <div class="summary row">
   <div class="bigicon"><Icon kind={detail.kind} size={26}/></div>
   <div><h2>{detail.name}</h2><p>{detail.vendor} {detail.model} · {kind[detail.kind]??detail.kind}</p></div>
   <span class={['badge',detail.status]}><i class="dot"></i>{status[detail.status]}</span>
  </div>
  {#if detail.message}<p class="notice">{detail.message}</p>{/if}
  <dl>
   <div><dt>Adresse</dt><dd class="mono">{detail.address||'–'}</dd></div>
   <div><dt>Datenquelle</dt><dd>{detail.source} · {detail.interval||snapshot.interval} s</dd></div>
   <div><dt>Uptime</dt><dd>{uptime(detail.uptime)}</dd></div>
   <div><dt>Letzter Kontakt</dt><dd>{stamp(detail.lastSeen)}</dd></div>
   {#each detail.details as entry}<div><dt>{entry.label}</dt><dd>{entry.value}</dd></div>{/each}
  </dl>
 </section>
 {#if detail.sensors?.length}
  <div class="tabs device-tabs">
   {#if detail.ports.length}<button class={{active:!sensorsOpen}} aria-pressed={!sensorsOpen} onclick={()=>view='ports'}>Ports ({detail.ports.length})</button>{/if}
   <button class={{active:sensorsOpen}} aria-pressed={sensorsOpen} aria-label="Messwerte" onclick={()=>view='sensors'}>Messwerte ({detail.sensors.length})</button>
  </div>
 {/if}
 {#if sensorsOpen}
  {#key detail.id}<Sensors device={detail} {snapshot} {finished}/>{/key}
 {:else}
 <section class="panel">
  <div class="panelhead"><h2>Schnittstellen</h2><span class="muted">{detail.ports.length} Ports</span></div>
  {#if detail.ports.length}
  <div class="tablewrap">
   <table>
    <thead><tr><th>Port / Alias</th><th>Status</th><th>Bandbreite</th><th>MTU</th><th><ArrowDownLeft size={14}/> RX</th><th><ArrowUpRight size={14}/> TX</th><th>Auslastung</th><th>Fehler / Discards</th><th>Grenzwert</th><th>Graph</th></tr></thead>
    <tbody>
     {#each detail.ports as p (p.id)}
      <tr>
       <td><button class="link left" onclick={()=>showPort(p)}>{p.name}</button><small class="subline" title={p.alias}>{p.alias||p.mac}</small></td>
       <td><span class={['badge',p.status]}><i class="dot"></i>{status[p.status]}</span></td>
       <td>{p.speed?rate(p.speed,0):'–'}<small class="subline">{p.duplex}</small></td><td>{p.mtu||'–'}</td>
       <td class="cyan">{p.valid?rate(p.rx):'–'}</td><td class="purple">{p.valid?rate(p.tx):'–'}</td>
       <td>{percentage(usage(p))}</td><td>{p.errors} / {p.discards}{#if p.fcsErrors!==undefined}<small class="subline">FCS · {p.fcsErrors}</small>{/if}</td>
       <td><button class="textbtn" disabled={!p.speed} aria-label={'Grenzwert '+p.name} onclick={()=>edit(p)}>{p.speed?p.threshold+' %':'–'} <SlidersHorizontal size={13}/></button></td>
       <td><button class="iconbtn" aria-label={'Graph '+p.name} onclick={()=>showPort(p)}><ChartSpline size={17}/></button></td>
      </tr>
     {/each}
    </tbody>
   </table>
  </div>
  {:else}<div class="empty">Keine Schnittstellen gemeldet</div>{/if}
 </section>
 {/if}
{:else}
 <div class="toolbar">
  <label class="field row"><Search size={16}/><input aria-label="Geräte filtern" placeholder="Gerät, IP oder Hersteller" bind:value={filter}/></label>
  <select aria-label="Standort" bind:value={site}><option value="">Alle Standorte</option>{#each sites as s}<option value={s}>{s}</option>{/each}</select>
  <select aria-label="Gerätestatus" bind:value={filterState}><option value="">Alle Status</option>{#each Object.entries(status) as [key,value]}<option value={key}>{value}</option>{/each}</select>
  <span class="muted">{devices.length} von {snapshot.devices.length} Geräten</span>
 </div>
 <section class="panel tablewrap">
  <table>
   <thead><tr>
    <th><button onclick={()=>sortBy('name')}>Gerät <ArrowUpDown size={13}/></button></th>
    <th><button onclick={()=>sortBy('status')}>Status <ArrowUpDown size={13}/></button></th>
    <th>IP-Adresse</th><th>Modell</th>
    <th><button onclick={()=>sortBy('site')}>Standort <ArrowUpDown size={13}/></button></th>
    <th>Ports</th><th>Latenz</th><th><button onclick={()=>sortBy('usage')}>Max. Last <ArrowUpDown size={13}/></button></th>
    <th></th>
   </tr></thead>
   <tbody>
    {#each devices as d (d.id)}
     <tr>
      <td><button class="devicebtn row" onclick={()=>openDevice(d)}><span class="tile"><Icon kind={d.kind}/></span><span>{d.name}{#if d.maintenance} · Wartung{/if}<small class="subline">{kind[d.kind]??d.kind}</small></span></button></td>
      <td><span class={['badge',d.status]}><i class="dot"></i>{status[d.status]}</span></td>
      <td class="mono">{d.address||'–'}</td>
      <td>{d.vendor||d.source}<small class="subline" title={d.model}>{d.model}</small></td>
      <td>{d.site}</td><td>{d.ports.length}</td><td>{d.latency===null?'–':num(d.latency)+' ms'}</td>
      <td>{loading(d)<0?'–':percentage(loading(d))}</td>
      <td><button class="iconbtn" aria-label={d.name+' öffnen'} onclick={()=>openDevice(d)}><ChevronRight size={16}/></button></td>
     </tr>
    {/each}
   </tbody>
  </table>
  {#if !devices.length}<div class="empty">Keine passenden Geräte</div>{/if}
 </section>
{/if}
<style>
.detail-title{margin-bottom:16px;flex-wrap:wrap}
.detail-title button{margin-right:8px}
.device-tabs{margin-bottom:14px;background:var(--panel)}
.device{padding:21px 24px;margin-bottom:18px}
.summary{gap:15px;margin-bottom:24px;flex-wrap:wrap}
.summary h2{font-size:20px;letter-spacing:-.4px}
.summary p{margin:5px 0 0;color:var(--secondary)}
.summary .badge{margin-left:auto}
.bigicon{width:50px;height:50px;display:grid;place-items:center;border:1px solid var(--border-strong);color:var(--cyan);border-radius:13px;background:var(--cyan-tint)}
dl{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,210px),1fr));gap:20px;margin:0}
dt{color:var(--muted);font-size:12px}
dd{color:var(--text);font-size:13px;margin:6px 0 0;overflow-wrap:anywhere;line-height:1.55}
th button{display:inline-flex;align-items:center;gap:6px;padding:0}
th button:hover{color:var(--text)}
.devicebtn{font-weight:550;gap:12px;color:var(--text);padding:0;text-align:left}
.devicebtn:hover{color:var(--cyan)}
</style>
