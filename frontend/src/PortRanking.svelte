<script lang="ts">
 import {ArrowUpRight} from '@lucide/svelte'
 import type {PortRow,Port} from './types'
 import {usage,percentage,shortName} from './format'
 let {rows,showPort,expand}:{rows:PortRow[];showPort:(p:Port)=>void;expand:()=>void}=$props()
 let top=$derived(rows.filter(r=>usage(r.port)!==null).sort((a,b)=>usage(b.port)!-usage(a.port)!).slice(0,4))
</script>
<section class="panel ranking">
 <div class="panelhead"><h2>Port-Auslastung</h2><button class="textbtn" onclick={expand}>Alle Ports <ArrowUpRight size={15}/></button></div>
 {#each top as row}
  {const load=$derived(usage(row.port)!)}
  <button class="portrow" onclick={()=>showPort(row.port)}>
   <span>{row.device.name} <i>/</i> {shortName(row.port.name)}</span>
   <span class="track"><span style:width={Math.min(load,100)+'%'} style:background={load>=row.port.threshold?'var(--amber)':'var(--cyan)'}></span></span>
   <b class={{amber:load>=row.port.threshold}}>{percentage(load)}</b>
  </button>
 {:else}<div class="empty">Keine Ports mit bekannter Geschwindigkeit und Messwerten</div>{/each}
</section>
<style>
.ranking{min-width:0;padding-bottom:7px}
.portrow{display:grid;grid-template-columns:minmax(0,1.35fr) minmax(40px,1fr) 47px;align-items:center;gap:14px;width:100%;padding:11px 20px;text-align:left;font-size:12px}
.portrow:hover{background:var(--hover)}
.portrow>span:first-child{overflow:hidden;text-overflow:ellipsis;white-space:nowrap;color:var(--secondary)}
.portrow i{font-style:normal;color:var(--muted);padding:0 3px}
.portrow b{text-align:right;font-size:12px;font-variant-numeric:tabular-nums;font-weight:550}
.track{height:6px;border-radius:6px;background:var(--selected)}
.track span{display:block;border-radius:inherit;height:100%}
</style>
