<script lang="ts">
 import {Search,SlidersHorizontal,ArrowUpDown} from '@lucide/svelte'
 import type {PortRow,Port} from './types'
 import {usage,percentage,rate,status} from './format'
 let {rows,id,showPort,edit}:{rows:PortRow[];id:string;showPort:(p:Port)=>void;edit:(p:Port)=>void}=$props()
 let filter=$state(''),desc=$state(true)
 const size=100
 let page=$state(0),query=$derived(filter.toLowerCase().trim())
 let found=$derived((query?rows.filter(({device,port})=>(device.name+' '+port.name+' '+port.alias).toLowerCase().includes(query)):rows.slice()).sort((a,b)=>(desc?1:-1)*((usage(b.port)??-1)-(usage(a.port)??-1))))
 const pages=$derived(Math.max(1,Math.ceil(found.length/size)))
 const index=$derived(Math.min(page,pages-1))
</script>
<section class="panel porttable">
 <div class="panelhead"><h2>All ports <span class="count">{found.length}</span></h2>
  {#if pages>1}
   <div class="row"><button class="btn" disabled={!index} onclick={()=>page=index-1}>Previous</button>
    <span>{index+1} / {pages}</span>
    <button class="btn" disabled={index+1>=pages} onclick={()=>page=index+1}>Next</button></div>
  {/if}
  <label class="field row"><Search size={15}/><input aria-label="Filter ports" placeholder="Device, port or alias" bind:value={filter} oninput={()=>page=0}/></label></div>
 <div class="tablewrap">
  <table>
   <thead><tr><th>Device</th><th>Port</th><th>Status</th><th>Link speed</th><th>Receive</th><th>Transmit</th><th><button onclick={()=>{desc=!desc;page=0}}>Utilization <ArrowUpDown size={13}/></button></th><th>Threshold</th></tr></thead>
   <tbody>
    {#each found.slice(index*size,(index+1)*size) as {device,port:p} (p.id)}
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
