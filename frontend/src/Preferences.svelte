<script lang="ts">
 import {Monitor,Database,Palette,LayoutGrid} from '@lucide/svelte'
 import type {Mode,ServiceHealth} from './types'
 import {api} from './api'
 let {updated,mode,setMode,refreshSeconds=$bindable(),dark=$bindable(),widgets=$bindable() }:{updated:number;mode:Mode;setMode:(mode:Mode)=>void;refreshSeconds:number;dark:boolean;widgets:Record<string,boolean>}=$props()
 let health=$state.raw<ServiceHealth>()
 let unavailable=$state(false)
 $effect(()=>{
  void updated
  let dead=false
  api.health().then(h=>{if(!dead){health=h;unavailable=false}}).catch(()=>{if(!dead)unavailable=true})
  return ()=>{dead=true}
 })
 const names:Record<string,string>={stats:'Summary',chart:'Port traffic',map:'Topology',alerts:'Active alarms',ports:'Port utilization'}
</script>
<div class="settings">
 <section class="panel">
  <h2><Database size={18}/>Data source</h2>
  <p>Local interfaces continue to update in demo mode. Each data source has its own thresholds and alarms.</p>
  <div class="tabs">
   <button class={{active:mode==='live'}} onclick={()=>setMode('live')}>Live network</button>
   <button class={{active:mode==='demo'}} onclick={()=>setMode('demo')}>Demo network</button>
  </div>
 </section>
 <section class="panel">
  <h2><Palette size={18}/>Appearance</h2>
  <p>Your theme and refresh interval are saved on this device.</p>
  <div class="tabs"><button class={{active:dark}} onclick={()=>dark=true}>Dark</button><button class={{active:!dark}} onclick={()=>dark=false}>Light</button></div>
  <label class="refresh">Display refresh
   <select bind:value={refreshSeconds}>
    <option value={5}>5 seconds</option>
    <option value={15}>15 seconds</option>
    <option value={30}>30 seconds</option>
   </select>
  </label>
  <small>Longer intervals reduce display work. Monitoring continues at its configured rate, even when this window is hidden.</small>
 </section>
 <section class="panel">
  <h2><LayoutGrid size={18}/>Overview panels</h2>
  {#each Object.entries(names) as [key,title]}
   <label><input type="checkbox" disabled={widgets[key]&&Object.values(widgets).filter(Boolean).length===1} bind:checked={widgets[key]}/>{title}</label>
  {/each}
 </section>
 <section class="panel">
  <h2><Monitor size={18}/>SteadyNet</h2>
  <dl>
   <dt>Version</dt><dd>0.2.0 development</dd>
   <dt>Interface</dt><dd>{api.native()?'Desktop · Wails':'Local service · Browser'}</dd>
   <dt>Database</dt><dd>SQLite</dd>
   <dt>Local poll interval</dt><dd>Every 5 seconds</dd>
   <dt>Access</dt><dd>{api.readOnly()?'Read only':'Operator'}</dd>
   {#if unavailable}
    <dt>Service</dt><dd class="down">Health unavailable</dd>
   {:else if health}
    <dt>Service</dt><dd class={health.status==='ok'?'up':'down'}>{health.status==='ok'?'Healthy':'Degraded'}</dd>
    <dt>Targets</dt><dd>{health.polling.targets} / {health.polling.limit}</dd>
    <dt>Polling</dt><dd>{health.polling.busy} / {health.polling.workers} busy · {health.polling.queued} queued</dd>
    <dt>Port history</dt><dd>{health.budget.rawDays} d raw · {health.budget.archiveDays} d total</dd>
    <dt>Flow archive</dt><dd>{health.flowArchiveAvailable?health.budget.flowHours+' hours':'Unavailable'}</dd>
    <dt>Resolved alarms</dt><dd>{health.budget.alarmDays} days</dd>
    <dt>Disk space</dt><dd class={{down:health.space.low}}>{!health.space.known?'Unknown':health.space.low?'Low · writes suspended':(health.space.freeBytes/1073741824).toFixed(1)+' GiB free'}</dd>
   {/if}
   <dt>License</dt><dd>MIT</dd>
  </dl>
 </section>
</div>
<style>
.settings{display:grid;grid-template-columns:1fr 1fr;gap:var(--gap)}
.panel{padding:15px}
h2{display:flex;gap:12px;align-items:center;margin-bottom:18px}
p{font-size:13px;color:var(--secondary);line-height:1.7;margin-bottom:17px}
label{display:flex;align-items:center;gap:10px;padding:10px 0;cursor:pointer}
.refresh{margin-top:8px;flex-wrap:wrap}
small{line-height:1.55}
dl{display:grid;grid-template-columns:1fr auto;gap:14px}
dt{color:var(--secondary)}
dd{margin:0;text-align:right}
@media(max-width:830px){.settings{grid-template-columns:1fr}}
</style>
