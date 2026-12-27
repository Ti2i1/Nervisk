<script lang="ts">
 import {api} from './api'
 import {CircleAlert,TriangleAlert,CheckCheck,Check,ArrowUpRight,ShieldCheck} from '@lucide/svelte'
 import type {Snapshot,Alarm} from './types'
 import {stamp,clock} from './format'
 let {snapshot,openAlarm,ack,expand,full=false}:{snapshot:Snapshot;openAlarm:(a:Alarm)=>void;ack:(a:Alarm)=>void;expand:()=>void;full?:boolean}=$props()
 let view=$state('active')
 const filters=[['active','Active'],['unread','Unacknowledged'],['closed','Resolved'],['all','All']]
 let alarms=$derived(snapshot.alarms.filter(a=>view==='all'||(view==='closed'?a.closed:!a.closed&&(view==='active'||!a.acked))))
 let deviceNames=$derived(new Map(snapshot.devices.map(d=>[d.id,d.name])))
</script>
<section class={['panel incidents',{full}]}>
 <div class="panelhead">
  <h2>{full?'Alarm history':'Active alarms'} <span class="count">{alarms.length}</span></h2>
  {#if full}
   <div class="tabs">
   {#each filters as f}<button class={{active:view===f[0]}} onclick={()=>view=f[0]}>{f[1]}</button>{/each}
   </div>
  {:else}<button class="textbtn" onclick={expand}>View all <ArrowUpRight size={15}/></button>{/if}
 </div>
 {#each alarms.slice(0,full?undefined:3) as a (a.id)}
  <div class="incident">
   <div class={['sign',a.closed?'up':a.severity==='critical'?'down':'warning']}>
    {#if a.closed}<CheckCheck size={18}/>{:else if a.severity==='critical'}<CircleAlert size={18}/>{:else}<TriangleAlert size={17}/>{/if}
   </div>
   <button onclick={()=>openAlarm(a)} class="incident-link">
    <strong>{a.message}</strong>
    <small>{deviceNames.get(a.device)??a.device}{#if a.acked} · Acknowledged {full?stamp(a.acked):''}{/if}</small>
   </button>
   {#if full}
   <span class={['badge',a.closed?'up':a.severity==='critical'?'down':'warning']}>{a.closed?'Resolved':a.severity==='critical'?'Critical':'Warning'}</span>
   {/if}
   <div class="when" title={stamp(a.opened)}>{full?stamp(a.opened):clock(a.opened,false)}
    {#if full&&a.closed}<small>Closed · {stamp(a.closed)}</small>{/if}
   </div>
   {#if full}
    {#if !a.closed&&!a.acked}<button class="btn" disabled={api.readOnly()} onclick={()=>ack(a)}><Check size={15}/>Acknowledge</button>
    {:else}<span class="done">{a.acked?'Acknowledged':'Ended'}</span>{/if}
   {/if}
  </div>
 {:else}
 <div class="empty"><ShieldCheck size={23}/>No alarms in this view</div>
 {/each}
</section>
<style>
.incidents{min-width:0}
.incidents .panelhead{flex-wrap:wrap;gap:10px}
.panelhead+.incident{border-top:none}
.incident{display:flex;align-items:center;padding:10px 12px;gap:12px;border-top:1px solid var(--border)}
.sign{flex:none;color:var(--status);width:34px;height:34px;border-radius:7px;display:grid;place-items:center;background:color-mix(in srgb,var(--status) 11%,transparent)}
.incident-link{display:block;text-align:left;min-width:0;flex:1;padding:0}
.incident-link:hover{color:var(--cyan)}
strong{display:block;font-weight:530;font-size:13px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;line-height:1.5}
small,.when,.done{display:block;color:var(--muted);font-size:11.5px}
small{margin-top:4px}
.when{text-align:right;font-variant-numeric:tabular-nums}
.full .incident{gap:24px;padding-top:18px;padding-bottom:18px}
.full .when{min-width:130px}
.done{width:116px;text-align:center}
.full strong{white-space:normal}
@media(max-width:850px){.full .incident{flex-wrap:wrap;gap:12px}.full .incident-link{min-width:60%}}
</style>
