<script lang="ts">
 import {CalendarClock} from '@lucide/svelte'
 import type {Device,Snapshot} from './types'
 import {api} from './api'
 import {stamp,errorText} from './format'
 let {snapshot,device,finished}:{snapshot:Snapshot;device:Device;finished:(message:string)=>void}=$props()
 const existing=$derived(snapshot.windows.find(m=>m.device===device.id&&m.end>snapshot.time))
 let dialog:HTMLDialogElement
 let start=$state(''),minutes=$state(30),now=$state(true),error=$state(''),saving=$state(false)
 function open(){
  now=true;error='';minutes=30
  const next=new Date(Date.now()+3600*1000)
  start=new Date(next.getTime()-next.getTimezoneOffset()*60000).toISOString().slice(0,16)
  dialog.showModal()
 }
 async function save(remove=false){
  if(saving)return
  error='';saving=true
  try{
   const from=now?Math.floor(Date.now()/1000):Math.floor(new Date(start).getTime()/1000)
   await api.window(snapshot.mode,{device:device.id,start:remove||now?0:from,end:remove?0:from+minutes*60})
   dialog.close();finished(remove?'Wartungsfenster beendet':'Wartungsfenster gespeichert')
  }catch(e){error=errorText(e)}
  finally{saving=false}
 }
</script>
<button class="btn" onclick={open}><CalendarClock size={15}/>{existing?'Wartung bearbeiten':'Wartung planen'}</button>
{#if existing}<small class="purple">{existing.start<=snapshot.time?'Aktiv':stamp(existing.start)} bis {stamp(existing.end)}</small>{/if}
<dialog bind:this={dialog}>
 <form onsubmit={e=>{e.preventDefault();void save()}}>
  <h2>Wartung · {device.name}</h2>
  <p>Während der Wartung läuft die Messung weiter. Neue Alarme werden unterdrückt und Prüfungen aus der Verfügbarkeitsquote herausgerechnet. Bereits offene Alarme bleiben sichtbar.</p>
  {#if existing}<p class="purple">Vorhandenes Fenster von {stamp(existing.start)} bis {stamp(existing.end)}. Speichern ersetzt dieses Fenster.</p>{/if}
  <label><input type="checkbox" bind:checked={now}/>Sofort beginnen</label>
  {#if !now}<label>Beginn<input type="datetime-local" required bind:value={start}/></label>{/if}
  <label>Dauer in Minuten<input type="number" min="1" max="43200" required bind:value={minutes}/></label>
  {#if error}<div class="notice">{error}</div>{/if}
  <div class="formactions">
   {#if existing}<button type="button" class="textbtn" disabled={saving} onclick={()=>save(true)}>Beenden</button>{/if}
   <button type="button" class="btn" onclick={()=>dialog.close()}>Abbrechen</button>
   <button type="submit" class="btn primary" disabled={saving}>Speichern</button>
  </div>
 </form>
</dialog>
<style>label{margin:17px 0;justify-content:flex-start}label input:not([type=checkbox]){margin-left:auto}.textbtn{margin-right:auto}</style>
