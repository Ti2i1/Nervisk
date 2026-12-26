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
 const labels={known:'Im Inventar',new:'Neu',conflict:'Mehrdeutig'}
 const tabs=[{key:'all',name:'Alle'},{key:'new',name:'Neu'},{key:'known',name:'Im Inventar'},{key:'conflict',name:'Mehrdeutig'}]
 let rows=$derived(all.filter(l=>{
  const d=inventory.get(l.from)
  return (tab==='all'||status(l)===tab)&&(!method||method===l.source)&&[l.name,l.address,l.remote,l.local,d?.name,d?.site].join(' ').toLowerCase().includes(filter.toLowerCase().trim())
 }))
 async function download(){
  const content=csvRows('source,observer,site,local_port,method,remote_system,management_ip,remote_port,match,inventory_id',rows.map(l=>[
   snapshot.mode,inventory.get(l.from)?.name,inventory.get(l.from)?.site,l.local,l.source,l.name,l.address,l.remote,status(l),l.to
  ]))
  try{if(await api.save(content,'Nachbarn-'+snapshot.mode))finished('Nachbarn exportiert')}catch(e){finished(errorText(e))}
 }
</script>

<section class="panel neighbors">
 <div class="panelhead">
  <h2 class="row"><Radar size={17}/>Erkannte Nachbarn</h2>
  <span class="muted">{rows.length} von {all.length} Verbindungen</span>
  <button class="btn" disabled={!rows.length} onclick={download}><Download size={15}/>Nachbarn als CSV</button>
  {#if snapshot.mode==='live'}
   <Enroll bind:this={dialog} proposals devices={snapshot.devices} {finished}/>
  {/if}
 </div>
 <p>{snapshot.mode==='demo'?'Simulierte LLDP- und CDP-Einträge.':'Die Einträge stammen von deinen eingerichteten SNMP-Geräten.'} Eine Verbindung kann über beide Protokolle gemeldet werden. Neue Nachbarn werden erst nach deiner Bestätigung abgefragt.</p>
 <div class="toolbar">
  <div class="tabs">{#each tabs as t}<button class={{active:t.key===tab}} aria-pressed={t.key===tab} onclick={()=>tab=t.key}>{t.name}</button>{/each}</div>
  <select bind:value={method} aria-label="Nachbarprotokoll">
   <option value="">LLDP und CDP</option><option>LLDP</option><option>CDP</option>
  </select>
  <label class="row"><Search size={16}/><input aria-label="Nachbarn filtern" type="search" placeholder="Name, Standort, IP oder Port" bind:value={filter}/></label>
 </div>
 {#if rows.length}
  <div class="tablewrap">
   <table>
    <thead><tr><th>Gemeldet von</th><th>Verbindung</th><th>Nachbar</th><th>Management-IP</th><th>Protokoll</th><th>Zuordnung</th><th></th></tr></thead>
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
         {#if stale}<small class="amber" title={stamp(observer.lastSeen)}>Letzter bekannter Stand</small>{/if}
        {/if}
       </td>
       <td><span class="row path"><span title={row.local}>{row.local||'–'}</span><ArrowRight size={14}/><span title={row.remote}>{row.remote||'–'}</span></span></td>
       <td class="remote">{row.name||'Ohne Namen'}</td>
       <td class="mono">{row.address||'–'}</td>
       <td>{row.source}</td>
       <td><span class={['badge',row.conflict?'warning':row.to?'up':'new']}><i class="dot"></i>{labels[status(row)]}</span></td>
       <td>
        {#if neighbor}
         <button class="iconbtn" aria-label={neighbor.name+' öffnen'} onclick={()=>openDevice(neighbor)}><ChevronRight size={16}/></button>
        {:else if snapshot.mode==='live'&&observer&&!row.conflict}
         <button class="btn" disabled={stale} onclick={()=>dialog?.propose(row,observer)}><Plus size={14}/>Übernehmen</button>
        {/if}
       </td>
      </tr>
     {/each}
    </tbody>
   </table>
  </div>
 {:else if all.length}<div class="empty">Keine Treffer für diese Filter.</div>
 {:else}
  <div class="empty"><Radar size={24}/><b>Noch keine Nachbarn gemeldet</b>
   <span>Für die Erkennung ein SNMP-Gerät mit lesbarer LLDP-MIB oder CISCO-CDP-MIB unter „Geräte“ hinzufügen.</span>
  </div>
 {/if}
</section>
<style>
 .panelhead,.toolbar{display:flex;align-items:center;gap:12px;flex-wrap:wrap}
 p{font-size:12px;line-height:1.55;color:var(--secondary);max-width:950px;padding:0 20px 16px}
 .toolbar{padding:0 20px 16px}
 .toolbar label{flex:1;min-width:190px;max-width:370px;margin-left:auto;padding:0 10px;border:1px solid var(--border-strong);color:var(--muted);background:var(--well);border-radius:8px}
 .toolbar label:focus-within{border-color:var(--cyan)}
 .toolbar input{background:none;border:none;outline:none;padding:9px 0;flex:1;color:var(--text)}
 .new{--status:var(--cyan)}
 .path{color:var(--muted);gap:6px}
 .path span{max-width:145px;overflow:hidden;text-overflow:ellipsis;color:var(--secondary);font-size:11.5px}
 .remote{white-space:normal;overflow-wrap:anywhere;min-width:116px;max-width:230px;color:var(--text);font-weight:550}
 .link{color:var(--text);font-weight:530;font-size:12.5px}
 .link:hover{color:var(--cyan)}
</style>
