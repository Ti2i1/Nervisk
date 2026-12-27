<script lang="ts">
 import {Server,Activity,Cable,BellRing} from '@lucide/svelte'
 import type {Snapshot,PortRow,Page} from './types'
 import {num} from './format'
 let {snapshot,rows,go}:{snapshot:Snapshot;rows:PortRow[];go:(p:Page)=>void}=$props()
 let online=$derived(snapshot.devices.filter(d=>d.status==='up'||d.status==='warning').length)
 let down=$derived(snapshot.devices.filter(d=>d.status==='down').length)
 let delays=$derived(snapshot.devices.flatMap(d=>d.latency===null?[]:[d.latency]))
 let ports=$derived(rows.filter(r=>r.port.status==='up').length)
 let open=$derived(snapshot.alarms.filter(a=>!a.closed))
 let critical=$derived(open.filter(a=>a.severity==='critical').length)
</script>
<div class="summary">
 <button class="panel kpi" onclick={()=>go('devices')}>
  <div class="k-title"><span class="k-icon"><Server size={17}/></span>Devices online</div>
  <div class="k-value">{online}<span>/ {snapshot.devices.length}</span></div>
  <div class={['k-note',down?'red':'green']}><i class="dot"></i>{down} offline</div>
 </button>
 <button class="panel kpi" onclick={()=>go('traffic')}>
  <div class="k-title"><span class="k-icon"><Cable size={17}/></span>Active ports</div>
  <div class="k-value">{ports}<span>/ {rows.length}</span></div>
  <div class="blocks" aria-hidden="true">
   {#each Array(16) as _,i}<i class={{on:rows.length&&i<Math.floor(16*ports/rows.length)}}></i>{/each}
  </div>
 </button>
 <button class="panel kpi" onclick={()=>go('devices')}>
  <div class="k-title"><span class="k-icon"><Activity size={18}/></span>Avg. latency</div>
  <div class="k-value">{delays.length?num(delays.reduce((s,d)=>s+d,0)/delays.length):'–'}<span>ms</span></div>
  <div class="k-note">{delays.length?delays.length+' targets':'No targets'}</div>
 </button>
 <button class="panel kpi" onclick={()=>go('alarms')}>
  <div class="k-title"><span class="k-icon"><BellRing size={17}/></span>Active alarms</div>
  <div class="k-value">{open.length}</div>
  <div class={['k-note',critical?'red':'green']}><i class="dot"></i>{critical} critical</div>
 </button>
</div>
<style>
.summary{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:1px;background:var(--border);border:1px solid var(--border);border-radius:var(--radius);overflow:hidden;box-shadow:var(--panel-shadow);margin-bottom:var(--gap)}
.kpi{border:0;border-radius:0;box-shadow:none;--accent:var(--green);display:grid;grid-template-columns:1fr auto;text-align:left;gap:6px;padding:10px 14px;transition:border-color .15s,background .15s}
.kpi:focus-visible{outline-offset:-3px}
.kpi:hover{border-color:var(--border-strong);background:var(--hover)}
.kpi:nth-child(2){--accent:var(--cyan)}
.kpi:nth-child(3){--accent:var(--purple)}
.kpi:nth-child(4){--accent:var(--amber)}
.k-title{grid-column:span 2;color:var(--secondary);font-size:13px;font-weight:500;display:flex;align-items:center;gap:10px}
.k-icon{color:var(--accent);background:color-mix(in srgb,var(--accent) 11%,transparent);width:23px;height:23px;display:grid;place-items:center;border-radius:6px}
.k-value{font-size:24px;letter-spacing:-.9px;font-weight:600;line-height:1.16;font-variant-numeric:tabular-nums;white-space:nowrap}
.k-value span{font-size:16px;letter-spacing:-.3px;font-weight:450;color:var(--muted);margin-left:7px}
.k-note,.blocks{font-size:12px;display:flex;gap:6px;align-items:center;align-self:end;margin-bottom:4px;white-space:nowrap}
.k-note:not(.red,.green){color:var(--muted)}
.k-note .dot{background:currentColor;width:6px;height:6px}
.blocks{gap:2px;height:17px}
.blocks i{flex:none;height:100%;width:3px;border-radius:1px;background:var(--selected)}
.blocks i.on{background:var(--cyan);opacity:.82}
@media (max-width:1180px){.kpi{padding:11px}.k-value{font-size:22px}.blocks i{width:2px}.k-note{font-size:11px}}
@media(max-width:850px){.summary{grid-template-columns:1fr 1fr}}
@media(max-width:520px){.kpi{display:flex;flex-direction:column;gap:5px}.k-note,.blocks{align-self:start;margin:0}.k-title{font-size:12px;gap:6px}}
</style>
