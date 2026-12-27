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
   dialog.close();finished(remove?'Maintenance window ended':'Maintenance window saved')
  }catch(e){error=errorText(e)}
  finally{saving=false}
 }
</script>
<button class="btn" disabled={api.readOnly()} onclick={open}><CalendarClock size={15}/>{existing?'Edit maintenance':'Schedule maintenance'}</button>
{#if existing}<small class="purple">{existing.start<=snapshot.time?'Active':stamp(existing.start)} to {stamp(existing.end)}</small>{/if}
<dialog bind:this={dialog}>
 <form onsubmit={e=>{e.preventDefault();void save()}}>
  <h2>Maintenance · {device.name}</h2>
  <p>Monitoring continues during maintenance. SteadyNet suppresses new alarms and excludes these checks from availability. Existing alarms stay open.</p>
  {#if existing}<p class="purple">Current window from {stamp(existing.start)} to {stamp(existing.end)}. Saving will replace this window.</p>{/if}
  <label><input type="checkbox" bind:checked={now}/>Start now</label>
  {#if !now}<label>Start time<input type="datetime-local" required bind:value={start}/></label>{/if}
  <label>Duration (minutes)<input type="number" min="1" max="43200" required bind:value={minutes}/></label>
  {#if error}<div class="notice">{error}</div>{/if}
  <div class="formactions">
   {#if existing}<button type="button" class="textbtn" disabled={saving} onclick={()=>save(true)}>End maintenance</button>{/if}
   <button type="button" class="btn" onclick={()=>dialog.close()}>Cancel</button>
   <button type="submit" class="btn primary" disabled={saving}>Save</button>
  </div>
 </form>
</dialog>
<style>label{margin:17px 0;justify-content:flex-start}label input:not([type=checkbox]){margin-left:auto}.textbtn{margin-right:auto}</style>
