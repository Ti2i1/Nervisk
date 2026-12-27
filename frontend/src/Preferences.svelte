<script lang="ts">
 import {Monitor,Database,Palette,LayoutGrid} from '@lucide/svelte'
 import type {Mode} from './types'
 import {api} from './api'
 let {mode,setMode,refreshSeconds=$bindable(),dark=$bindable(),widgets=$bindable()}:{mode:Mode;setMode:(mode:Mode)=>void;refreshSeconds:number;dark:boolean;widgets:Record<string,boolean>}=$props()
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
   <dt>Version</dt><dd>0.1.0</dd>
   <dt>Interface</dt><dd>{api.native()?'Desktop · Wails':'Local service · Browser'}</dd>
   <dt>Database</dt><dd>SQLite</dd>
   <dt>Local poll interval</dt><dd>Every 5 seconds</dd>
   <dt>Reading retention</dt><dd>7 days</dd>
   <dt>Resolved alarms</dt><dd>90 days</dd>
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
