<script lang="ts">
 import {Download,CalendarDays,ArrowUpRight} from '@lucide/svelte'
 import type {Snapshot,Health,Report,Device} from './types'
 import {api} from './api'
 import {num,stamp,errorText} from './format'
 let {snapshot,notify,openDevice}:{snapshot:Snapshot;notify:(msg:string)=>void;openDevice:(d:Device)=>void}=$props()
 let hours=$state(24),report=$state.raw<Report>(),error=$state('')
 const ranges=[{h:24,name:'24 Std.'},{h:168,name:'7 Tage'},{h:720,name:'30 Tage'}]
 function total(bins:Health[]){
  const value:Health={up:0,down:0,unknown:0,maintenance:0,timed:0,milliseconds:0,sent:0,received:0}
  for(const sample of bins)for(const key of Object.keys(value) as (keyof Health)[])value[key]+=sample[key]
  return value
 }
 let rows=$derived(snapshot.devices.map(d=>{
  const bins=report?.devices[d.id]??[]
  const all=total(bins)
  return {d,bins,all}
 }))
 function quality(h:Health){
  if(h.down>0)return h.up?'partial':'lost'
  if(h.maintenance&&!h.up)return 'maintenance'
  return h.up?'good':'missing'
 }
 const ratio=(h:Health)=>h.up+h.down?num(h.up*100/(h.up+h.down),2)+' %':'–'
 const delay=(h:Health)=>h.timed?num(h.milliseconds/h.timed,2)+' ms':'–'
 const loss=(h:Health)=>h.sent?num(Math.max(0,100-100*h.received/h.sent),1)+' %':'–'
 function title(h:Health,i:number){
  return stamp(report!.start+i*report!.step)+' · '+h.up+' erfolgreich · '+h.down+' fehlgeschlagen · '+h.maintenance+' Wartung · '+h.unknown+' unbekannt'
 }
 $effect(()=>{
  let stale=false
  api.report(snapshot.mode,hours).then(r=>{if(!stale){report=r;error=''}}).catch(e=>{if(!stale)error=errorText(e)})
  return ()=>{stale=true}
 })
 async function download(){
  if(!report)return
  const lines=['source,device_id,name,from_utc,until_utc,successful,failed,unknown,maintenance,avg_latency_ms,icmp_sent,icmp_received']
  const iso=(ts:number)=>new Date(ts*1000).toISOString()
  for(const {d,all:h} of rows){
   const safeName=d.name.replace(/^[=+@-]/,"'$&").replaceAll('"','""')
   lines.push([snapshot.mode,d.id,'"'+safeName+'"',iso(report.start),iso(snapshot.time),h.up,h.down,h.unknown,h.maintenance,h.timed?(h.milliseconds/h.timed).toFixed(3):'',h.sent,h.received].join(','))
  }
  try{if(await api.save(lines.join('\r\n')+'\r\n','Verfügbarkeit-'+snapshot.mode))notify('Bericht exportiert')}catch(e){notify(errorText(e))}
 }
</script>
<section class="panel">
 <div class="panelhead">
  <h2 class="row"><CalendarDays size={17}/>Erreichbarkeit</h2>
  <div class="tabs">{#each ranges as range}<button class={{active:hours===range.h}} onclick={()=>{hours=range.h;report=undefined}}>{range.name}</button>{/each}</div>
  <button class="btn" disabled={!report} onclick={download}><Download size={15}/>Bericht als CSV</button>
 </div>
 {#if error}<div class="notice">{error}</div>
 {:else if report}
  <p>{stamp(report.start)} – {stamp(snapshot.time)} · Ein Feld entspricht {report.step===3600?'einer Stunde':report.step===86400?'einem Tag':'sechs Stunden'}.</p>
  <div class="tablewrap">
   <table>
    <thead><tr><th>Gerät</th><th>Verlauf</th><th>Erreichbar</th><th>Prüfungen</th><th>Fehler</th><th>Ø Latenz</th><th>ICMP-Verlust</th><th>Wartung</th><th>Unbekannt</th></tr></thead>
    <tbody>
     {#each rows as {d,bins,all}}
      <tr>
       <td><button class="row name" onclick={()=>openDevice(d)}>{d.name}<ArrowUpRight size={13}/></button><small class="subline">{d.site}</small></td>
       <td><div class="heatmap">{#each bins as h,i}<span class={quality(h)} title={title(h,i)}></span>{/each}</div></td>
       <td class={{green:all.up&&!all.down,amber:all.up&&all.down,red:!all.up&&all.down}}>{ratio(all)}</td>
       <td>{all.up+all.down}</td><td>{all.down}</td><td>{delay(all)}</td><td>{loss(all)}</td><td>{all.maintenance}</td><td>{all.unknown}</td>
      </tr>
     {/each}
    </tbody>
   </table>
  </div>
  <div class="legend">
   <span><i class="good"></i>Erreichbar</span><span><i class="partial"></i>Teilweise</span><span><i class="lost"></i>Ausfall</span><span><i class="maintenance"></i>Wartung</span><span><i class="missing"></i>Keine verwertbaren Daten</span>
  </div>
  <p>Die Quote zählt erfolgreiche Prüfungen im Verhältnis zu allen auswertbaren Prüfungen. Zeiten ohne Messungen, Wartung und unbekannte Zustände gehen nicht in die Quote ein. Die aktuelle Zeitscheibe ist noch unvollständig.</p>
 {/if}
</section>
<style>
.panel{padding-bottom:4px}
.panelhead{flex-wrap:wrap;gap:12px}
p{font-size:12px;color:var(--muted);max-width:980px;line-height:1.55;padding:0 20px 17px}
.heatmap{min-width:190px;display:flex;gap:2px;height:24px}
.heatmap span{display:inline-block;flex:1;min-width:4px;border-radius:2px}
.good{background:color-mix(in srgb,var(--green) 73%,var(--panel))}
.lost{background:var(--red)}
.partial{background:var(--amber)}
.maintenance{background:var(--purple)}
.missing{background:var(--selected)}
.name{font-size:12px;font-weight:570;color:var(--text);gap:5px}
.name:hover{color:var(--cyan)}
.legend{padding:18px 20px 14px;display:flex;flex-wrap:wrap;align-items:center;gap:16px;border-top:1px solid var(--border)}
.legend span{display:flex;align-items:center;gap:6px;color:var(--secondary);font-size:11.5px}
.legend i{display:inline-block;width:10px;height:10px;border-radius:3px}
</style>
