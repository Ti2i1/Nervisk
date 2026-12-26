<script lang="ts">
 import {Search,SlidersHorizontal,ArrowUpDown} from '@lucide/svelte'
 import type {PortRow,Port} from './types'
 import {usage,percentage,rate,status} from './format'
 let {rows,id,showPort,edit}:{rows:PortRow[];id:string;showPort:(p:Port)=>void;edit:(p:Port)=>void}=$props()
 let filter=$state(''),desc=$state(true)
 let found=$derived(rows.filter(({device,port})=>(device.name+' '+port.name+' '+port.alias).toLowerCase().includes(filter.toLowerCase().trim())).sort((a,b)=>(desc?1:-1)*((usage(b.port)??-1)-(usage(a.port)??-1))))
</script>
<section class="panel porttable">
 <div class="panelhead"><h2>All ports <span class="count">{found.length}</span></h2><label class="field row"><Search size={15}/><input aria-label="Filter ports" placeholder="Device, port or alias" bind:value={filter}/></label></div>
 <div class="tablewrap">
  <table>
   <thead><tr><th>Device</th><th>Port</th><th>Status</th><th>Link speed</th><th>Receive</th><th>Transmit</th><th><button onclick={()=>desc=!desc}>Utilization <ArrowUpDown size={13}/></button></th><th>Threshold</th></tr></thead>
   <tbody>
    {#each found as {device,port:p} (p.id)}
    <tr class={{selected:id===p.id}}>
     <td>{device.name}</td>
     <td><button class="link" onclick={()=>showPort(p)}>{p.name}</button><small class="subline" title={p.alias}>{p.alias}</small></td>
     <td><span class={['badge',p.status]}><i class="dot"></i>{status[p.status]}</span></td>
     <td>{p.speed?rate(p.speed,0):'–'}</td>
     <td class="cyan">{p.valid?rate(p.rx):'–'}</td><td class="purple">{p.valid?rate(p.tx):'–'}</td>
     <td class={{amber:(usage(p)??0)>=p.threshold}}>{percentage(usage(p))}</td>
     <td><button class="textbtn" disabled={!p.speed} aria-label={'Threshold '+device.name+' '+p.name} onclick={()=>edit(p)}>{p.speed?p.threshold+'%':'–'} <SlidersHorizontal size={13}/></button></td>
    </tr>
    {/each}
   </tbody>
  </table>
  {#if !found.length}<div class="empty">No matching ports</div>{/if}
 </div>
</section>
<style>
.porttable{margin-top:var(--gap)}
th button{padding:0}
.selected{background:var(--cyan-tint)}
.panelhead{flex-wrap:wrap;gap:12px}
.field{flex:0 1 270px}
</style>
