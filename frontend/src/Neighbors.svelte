<script lang="ts">
 import {Radar,Search,Download,ArrowUpRight,ArrowRight,Plus,ChevronRight} from '@lucide/svelte'
 import type {Snapshot,Device,Link} from './types'
 import {api} from './api'
 import {csvRows} from './csv'
 import {errorText,stamp} from './format'
 import Enroll from './Enroll.svelte'
 let {snapshot,openDevice,finished}:{snapshot:Snapshot;openDevice:(d:Device)=>void;finished:(message:string)=>void}=$props()
 let filter=$state(''),tab=$state('all'),method=$state('')
 let dialog=$state<Enroll>()
 let inventory=$derived(new Map(snapshot.devices.map(d=>[d.id,d])))
 let all=$derived(snapshot.neighbors??[])
 const status=(l:Link)=>l.conflict?'conflict':l.to?'known':'new'
 const labels={known:'In inventory',new:'New',conflict:'Ambiguous'}
 const tabs=[{key:'all',name:'All'},{key:'new',name:'New'},{key:'known',name:'In inventory'},{key:'conflict',name:'Ambiguous'}]
 let rows=$derived(all.filter(l=>{
  const d=inventory.get(l.from)
  return (tab==='all'||status(l)===tab)&&(!method||method===l.source)&&[l.name,l.address,l.remote,l.local,d?.name,d?.site].join(' ').toLowerCase().includes(filter.toLowerCase().trim())
 }))
 async function download(){
  const content=csvRows('source,observer,site,local_port,method,remote_system,management_ip,remote_port,match,inventory_id',rows.map(l=>[
   snapshot.mode,inventory.get(l.from)?.name,inventory.get(l.from)?.site,l.local,l.source,l.name,l.address,l.remote,status(l),l.to
  ]))
  try{if(await api.save(content,'Neighbors-'+snapshot.mode))finished('Neighbors exported')}catch(e){finished(errorText(e))}
 }
</script>

<section class="panel neighbors">
 <div class="panelhead">
  <h2 class="row"><Radar size={17}/>Discovered neighbors</h2>
  <span class="muted">{rows.length} of {all.length} links</span>
  <button class="btn" disabled={!rows.length} onclick={download}><Download size={15}/>Export neighbors</button>
  {#if snapshot.mode==='live'}
   <Enroll bind:this={dialog} proposals devices={snapshot.devices} {finished}/>
  {/if}
 </div>
 <p>{snapshot.mode==='demo'?'Simulated LLDP and CDP reports.':'Your monitored SNMP devices reported these neighbors.'} Both protocols can report the same link. Polling starts after you add a target.</p>
 <div class="toolbar">
  <div class="tabs">{#each tabs as t}<button class={{active:t.key===tab}} aria-pressed={t.key===tab} onclick={()=>tab=t.key}>{t.name}</button>{/each}</div>
  <select bind:value={method} aria-label="Discovery protocol">
   <option value="">LLDP and CDP</option><option>LLDP</option><option>CDP</option>
  </select>
  <label class="row"><Search size={16}/><input aria-label="Filter neighbors" type="search" placeholder="Name, site, IP or port" bind:value={filter}/></label>
 </div>
 {#if rows.length}
  <div class="tablewrap">
   <table>
    <thead><tr><th>Reported by</th><th>Link</th><th>Neighbor</th><th>Management IP</th><th>Protocol</th><th>Match</th><th></th></tr></thead>
    <tbody>
     {#each rows as row}
      {const observer=$derived(inventory.get(row.from))}
      {const neighbor=$derived(inventory.get(row.to))}
      {const stale=$derived(observer?.status==='down'||observer?.status==='unknown')}
      <tr>
       <td>
        {#if observer}
         <button class="row link" onclick={()=>openDevice(observer)}>{observer.name}<ArrowUpRight size={13}/></button>
         <small class="subline">{observer.site}</small>
         {#if stale}<small class="amber" title={stamp(observer.lastSeen)}>Last known data</small>{/if}
        {/if}
       </td>
       <td><span class="row path"><span title={row.local}>{row.local||'–'}</span><ArrowRight size={14}/><span title={row.remote}>{row.remote||'–'}</span></span></td>
       <td class="remote">{row.name||'Unnamed'}</td>
       <td class="mono">{row.address||'–'}</td>
       <td>{row.source}</td>
       <td><span class={['badge',row.conflict?'warning':row.to?'up':'new']}><i class="dot"></i>{labels[status(row)]}</span></td>
       <td>
        {#if neighbor}
         <button class="iconbtn" aria-label={'Open '+neighbor.name} onclick={()=>openDevice(neighbor)}><ChevronRight size={16}/></button>
        {:else if snapshot.mode==='live'&&observer&&!row.conflict}
         <button class="btn" disabled={stale || api.readOnly()} onclick={()=>dialog?.propose(row,observer)}><Plus size={14}/>Add target</button>
        {/if}
       </td>
      </tr>
     {/each}
    </tbody>
   </table>
  </div>
 {:else if all.length}<div class="empty">No neighbors match these filters.</div>
 {:else}
  <div class="empty"><Radar size={24}/><b>No neighbors reported yet</b>
   <span>In Devices, add an SNMP target with access to LLDP-MIB or CISCO-CDP-MIB.</span>
  </div>
 {/if}
</section>
<style>
 .panelhead,.toolbar{display:flex;align-items:center;gap:12px;flex-wrap:wrap}
 p{font-size:12px;line-height:1.55;color:var(--secondary);max-width:950px;padding:10px 12px}
 .toolbar{padding:10px 12px}
 .toolbar label{flex:1;min-width:190px;max-width:370px;margin-left:auto;padding:0 10px;border:1px solid var(--border-strong);color:var(--muted);background:var(--well);border-radius:3px}
 .toolbar label:focus-within{border-color:var(--cyan)}
 .toolbar input{background:none;border:none;outline:none;padding:9px 0;flex:1;color:var(--text)}
 .new{--status:var(--cyan)}
 .path{color:var(--muted);gap:6px}
 .path span{max-width:145px;overflow:hidden;text-overflow:ellipsis;color:var(--secondary);font-size:11.5px}
 .remote{white-space:normal;overflow-wrap:anywhere;min-width:116px;max-width:230px;color:var(--text);font-weight:550}
 .link{color:var(--text);font-weight:530;font-size:12.5px}
 .link:hover{color:var(--cyan)}
</style>
