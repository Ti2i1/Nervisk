<script lang="ts">
 import {Download,Search,RadioTower,ArrowUpRight,FilterX,Inbox} from '@lucide/svelte'
 import type {Snapshot,Device,Journal,Receiver} from './types'
 import {api} from './api'
 import {csvCell as textCell} from './csv'
 import {stamp,errorText} from './format'
 let {snapshot,notify,openDevice}:{snapshot:Snapshot;notify:(msg:string)=>void;openDevice:(d:Device)=>void}=$props()
 let journal=$state.raw<Journal>(),error=$state(''),kind=$state(''),severity=$state(7),search=$state('')
 let fetching=$state(false)
 const levels=['Emergency','Alert','Critical','Error','Warning','Notice','Info','Debug']
 const tabs=[{key:'',name:'All'},{key:'syslog',name:'Syslog'},{key:'trap',name:'SNMP traps'}]
 let filtered=$derived(!!search||severity<7||!!kind)
 let devices=$derived(new Map(snapshot.devices.map(d=>[d.id,d])))
 let total=$derived(journal?.items.reduce((sum,e)=>sum+e.count,0)??0)
 $effect(()=>{
  const mode=snapshot.mode,source=kind,level=severity,query=search.trim()
  let stale=false
  fetching=true
  const timer=setTimeout(()=>{
   api.journal(mode,source,level,query).then(v=>{if(!stale){journal=v;error=''}}).catch(e=>{if(!stale)error=errorText(e)}).finally(()=>{if(!stale)fetching=false})
  },query?180:0)
  return ()=>{stale=true;clearTimeout(timer)}
 })
 async function download(){
  if(!journal||fetching)return
  const lines=['source,received_utc,sender,device,transport,severity,topic,message,count']
  for(const r of journal.items)lines.push([snapshot.mode,new Date(r.time*1000).toISOString(),textCell(r.source),textCell(devices.get(r.device??'')?.name??''),r.kind,r.severity,textCell(r.topic),textCell(r.message),r.count].join(','))
  try{
   if(await api.save(lines.join('\r\n')+'\r\n','Events-'+snapshot.mode))notify('Events exported')
  }catch(e){notify(errorText(e))}
 }
</script>

{#snippet receiver(name:string,r:Receiver)}
 <span class={['badge',r.active?'up':r.address?'down':'unknown']}>
  <i class="dot"></i>
  {name} · {r.active?r.address:r.address?'Interrupted':'Off'}
 </span>
 {#if r.rejected}<span class="amber">{r.rejected} rejected</span>{/if}
{/snippet}

<section class="panel journal">
 <div class="panelhead">
  <h2 class="row"><RadioTower size={18}/>Event journal</h2>
  {#if snapshot.mode==='demo'}
   <span class="muted">Simulated messages</span>
  {:else if journal}
   {@render receiver('Syslog',journal.syslog)}
   {@render receiver('SNMP traps',journal.traps)}
  {/if}
  <button class="btn" disabled={!journal?.items.length||fetching||!!error} onclick={download}><Download size={15}/>Export events</button>
 </div>
 <div class="filters">
  <div class="tabs">
   {#each tabs as tab}
    <button class={{active:tab.key===kind}} aria-pressed={kind===tab.key} onclick={()=>kind=tab.key}>{tab.name}</button>
   {/each}
  </div>
  <select aria-label="Severity" bind:value={severity}>
   <option value={7}>All severities</option>
   <option value={6}>Info and above</option>
   <option value={5}>Notice and above</option>
   <option value={4}>Warning and above</option>
   <option value={3}>Error and above</option>
   <option value={2}>Critical and above</option>
   <option value={1}>Alert and above</option>
   <option value={0}>Emergency only</option>
  </select>
  <label><Search size={16}/><input aria-label="Search events" type="search" placeholder="IP, topic or message" maxlength="60" bind:value={search}/></label>
  {#if filtered}
   <button class="iconbtn bordered" title="Reset filters" aria-label="Reset filters" onclick={()=>{kind='';severity=7;search=''}}><FilterX size={15}/></button>
  {/if}
 </div>
 {#if error}
  <div class="notice" role="alert">{error}</div>
 {:else if journal}
  {#if journal.items.length}
   <div class="tablewrap" aria-busy={fetching}>
    <table>
     <thead><tr><th>Received</th><th>Severity</th><th>Sender</th><th>Source</th><th>Message</th><th>Count</th></tr></thead>
     <tbody>
      {#each journal.items as item (item.id)}
       {const d=$derived(devices.get(item.device??''))}
       <tr>
        <td>{stamp(item.time)}</td>
        <td><span class={['badge',item.severity<=3?'down':item.severity===4?'warning':item.severity<7?'info':'unknown']}><i class="dot"></i>{levels[item.severity]}</span></td>
        <td>
         {#if d}
          <button class="row name" onclick={()=>openDevice(d)}>{d.name}<ArrowUpRight size={13}/></button>
          <small class="subline" title={item.source}>{item.source}</small>
         {:else}
          <span class="mono">{item.source}</span>
         {/if}
        </td>
        <td>{item.kind==='syslog'?'Syslog':'SNMP trap'}<small class="subline" title={item.topic}>{item.topic}</small></td>
        <td class="message">{item.message}</td>
        <td>{item.count}×</td>
       </tr>
      {/each}
     </tbody>
    </table>
   </div>
   <p>{journal.more?'Latest 200 entries':journal.items.length+' '+(journal.items.length===1?'entry':'entries')} · {total} {total===1?'message':'messages'} in view. Repeated messages from the same sender are grouped by minute.</p>
  {:else if filtered}
   <div class="empty" role="status"><Inbox size={24}/>No events match these filters.</div>
  {:else if !journal.syslog.active && !journal.traps.active}
   <div class="setup">
    <h2>No active receivers</h2>
    <p>To receive syslog messages, specify the local address and allowed senders at startup. This example accepts local UDP messages only.</p>
    <code>-syslog 127.0.0.1:5514 -event-sources 127.0.0.1</code>
    <p>For SNMPv1 and v2c traps, set <code>STEADYNET_TRAP_COMMUNITY</code> and start with <code>-traps</code>. Use a trusted management network for both unencrypted protocols.</p>
   </div>
  {:else}
   <div class="empty"><Inbox size={24}/>Waiting for messages.</div>
  {/if}
 {/if}
</section>
<style>
 .panelhead,.filters{display:flex;flex-wrap:wrap;gap:12px;align-items:center}
 .panelhead{font-size:12px}
 .filters{padding:4px 20px 16px}
 .filters select{padding:9px 12px}
 .filters label{flex:1;min-width:190px;max-width:440px;display:flex;gap:8px;align-items:center;border:1px solid var(--border-strong);color:var(--muted);background:var(--well);padding:0 10px;border-radius:8px;margin-left:auto}
 .filters label:focus-within{border-color:var(--cyan)}
 .filters input{background:none;outline:none;border:none;flex:1;padding:9px 0;color:var(--text)}
 .info{--status:var(--cyan)}
 td:last-child,th:last-child{text-align:right;padding-right:20px}
 .message{white-space:normal;overflow-wrap:anywhere;line-height:1.55;min-width:205px;color:var(--text)}
 .name{font-weight:550;font-size:12px;color:var(--text)}
 .name:hover{color:var(--cyan)}
 p{font-size:12px;line-height:1.65;color:var(--muted);padding:15px 20px}
 .setup{border-top:1px solid var(--border);padding:25px 20px}
 .setup p{max-width:710px;padding:12px 0;font-size:13px;color:var(--secondary)}
 code{font:12px var(--mono);overflow-wrap:anywhere}
 .setup>code{display:inline-block;padding:12px 16px;background:var(--well);border-radius:8px;max-width:100%}
</style>
