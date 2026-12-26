<script lang="ts">
 import {Monitor,Database,Palette,LayoutGrid} from '@lucide/svelte'
 import type {Mode} from './types'
 import {api} from './api'
 let {mode,setMode,dark=$bindable(),widgets=$bindable()}:{mode:Mode;setMode:(mode:Mode)=>void;dark:boolean;widgets:Record<string,boolean>}=$props()
 const names:Record<string,string>={stats:'Kennzahlen',chart:'Port-Traffic',map:'Topologie',alerts:'Aktive Alarme',ports:'Port-Auslastung'}
</script>
<div class="settings">
 <section class="panel">
  <h2><Database size={18}/>Datenquelle</h2>
  <p>Die Messung lokaler Schnittstellen läuft auch bei geöffneter Simulation weiter. Grenzwerte und Alarme werden getrennt gespeichert.</p>
  <div class="tabs">
   <button class={{active:mode==='live'}} onclick={()=>setMode('live')}>Live-Netz</button>
   <button class={{active:mode==='demo'}} onclick={()=>setMode('demo')}>Demo-Netz</button>
  </div>
 </section>
 <section class="panel">
  <h2><Palette size={18}/>Darstellung</h2>
  <p>Die Auswahl wird auf diesem Gerät gespeichert.</p>
  <div class="tabs"><button class={{active:dark}} onclick={()=>dark=true}>Dunkel</button><button class={{active:!dark}} onclick={()=>dark=false}>Hell</button></div>
 </section>
 <section class="panel">
  <h2><LayoutGrid size={18}/>Übersicht anpassen</h2>
  {#each Object.entries(names) as [key,title]}
   <label><input type="checkbox" disabled={widgets[key]&&Object.values(widgets).filter(Boolean).length===1} bind:checked={widgets[key]}/>{title}</label>
  {/each}
 </section>
 <section class="panel">
  <h2><Monitor size={18}/>SteadyNet</h2>
  <dl>
   <dt>Version</dt><dd>0.1.0</dd>
   <dt>Oberfläche</dt><dd>{api.native()?'Desktop · Wails':'Lokal · Browser'}</dd>
   <dt>Datenbank</dt><dd>SQLite</dd>
   <dt>Lokale Messung</dt><dd>Alle 5 Sekunden</dd>
   <dt>Messwerte</dt><dd>7 Tage</dd>
   <dt>Behobene Alarme</dt><dd>90 Tage</dd>
   <dt>Lizenz</dt><dd>MIT</dd>
  </dl>
 </section>
</div>
<style>
.settings{display:grid;grid-template-columns:1fr 1fr;gap:var(--gap)}
.panel{padding:22px}
h2{display:flex;gap:12px;align-items:center;margin-bottom:18px}
p{font-size:13px;color:var(--secondary);line-height:1.7;margin-bottom:17px}
label{display:flex;align-items:center;gap:10px;padding:10px 0;cursor:pointer}
dl{display:grid;grid-template-columns:1fr auto;gap:14px}
dt{color:var(--secondary)}
dd{margin:0;text-align:right}
@media(max-width:830px){.settings{grid-template-columns:1fr}}
</style>
