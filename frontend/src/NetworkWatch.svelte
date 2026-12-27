<script lang="ts">
 import { onMount } from 'svelte'
 import { Download, Globe, Network, Play, RefreshCw, Router, Search, Square } from '@lucide/svelte'
 import type { Device, Peer, Snapshot, WatchConfig } from './types'
 import { api } from './api'
 import { csvRows } from './csv'
 import { clock, errorText, num, stamp, status } from './format'
 import Enroll from './Enroll.svelte'

 let { snapshot, openDevice, finished, live, devices }: {
  snapshot: Snapshot
  openDevice: (device: Device) => void
  finished: (message: string) => void
  live: () => void
  devices: () => void
 } = $props()
 let watch = $derived(snapshot.watch)
 let demo = $derived(snapshot.mode === 'demo')
 const targets = $derived(snapshot.devices.filter(d => d.id !== 'local' && d.source !== 'Device API'))
 const online = $derived(targets.filter(d => d.status === 'up' && !d.maintenance).length)
 let enabled = $derived(!!watch.config.network || watch.config.internet)
 let network = $state(''), interval = $state(300), internet = $state(true)
 let filter = $state(''), view = $state('all'), busy = $state(false), error = $state('')
 let dialog = $state<Enroll>()
 let configured = $state(false)
 let selected = $derived(watch.networks.find(n => n.id === network))
 let dirty = $derived(network !== watch.config.network || interval !== watch.config.interval || internet !== watch.config.internet)
 const labels = {up:'Online',warning:'No reply',down:'No reply',unknown:'Unknown',cached:'Cached',disabled:'Off'}
 const checks = $derived([
  {name:'Gateway', icon:Router, check:watch.gateway},
  {name:'DNS', icon:Network, check:watch.dns},
  {name:'Internet', icon:Globe, check:watch.internet}
 ])
 onMount(() => {
  network = enabled ? watch.config.network : watch.networks[0]?.id ?? ''
  interval = watch.config.interval
  internet = enabled ? watch.config.internet : true
  configured = true
 })
 const byAddress = $derived.by(() => {
  const index = new Map<string, Device | null>()
  for (const device of snapshot.devices) {
   index.set(device.address, index.has(device.address) ? null : device)
  }
  return index
 })
 const query = $derived(filter.trim().toLowerCase())
 let rows = $derived(watch.peers.map(peer => {
  const member = byAddress.get(peer.address)
  return {peer, device:member ?? undefined, conflict:member === null}
 }).filter(({peer,device}) => {
  const match = !query || [peer.address, peer.mac, peer.network, device?.name].join(' ').toLowerCase().includes(query)
  return match && (view === 'all' || peer.status === view || (view === 'down' && peer.status === 'warning'))
 }))
 async function update(config?: WatchConfig) {
  if (busy || demo) return
  busy = true
  error = ''
  try {
   if (config) {
    await api.configureWatch('live', config)
    network = config.network
    internet = config.internet
    finished(network || internet ? 'Monitoring settings saved' : 'Active checks stopped')
   } else {
    await api.checkNow('live')
    finished('Check requested')
   }
  } catch (e) {
   error = errorText(e)
  } finally {
   busy = false
  }
 }
 function propose(peer: Peer) {
  const local = snapshot.devices.find(d => d.id === 'local')
  if (local) dialog?.propose({from:local.id,to:'',port:'',address:peer.address,source:'LAN'}, local)
 }
 async function download() {
  const content = csvRows('source,network,address,mac,device,status,last_response_utc,latency_ms,misses',
   rows.map(({peer:p,device}) => [snapshot.mode,p.network,p.address,p.mac,device?.name,labels[p.status],
    p.lastSeen ? new Date(p.lastSeen*1000).toISOString() : '',p.status === 'up' ? p.latency : null,p.misses]))
  try {
   if (await api.save(content,'Network-'+snapshot.mode)) finished('Network list exported')
  } catch(e) { error = errorText(e) }
 }
</script>

<section class="panel">
 <div class="panelhead">
  <h2>Automatic checks</h2>
  {#if demo}
   <button class="btn" onclick={live}>Switch to live data</button>
  {:else}
   <button class="btn" disabled={api.readOnly() || busy || watch.scanning || watch.checking || !enabled} onclick={()=>update()}><RefreshCw size={14}/>Check now</button>
   {#if enabled}<button class="btn" disabled={api.readOnly() || busy} onclick={()=>update({network:'',internet:false,interval})}><Square size={13}/>Stop checks</button>{/if}
  {/if}
 </div>
 {#if demo}
  <p>These checks are simulated. Switch to live data to monitor your network.</p>
 {:else}
  <div class="config">
   <label>Local network
    <select bind:value={network} disabled={api.readOnly()}>
     <option value="">Passive discovery only</option>
     {#if network && !selected}<option value={network}>Disconnected network</option>{/if}
     {#each watch.networks as lan}<option value={lan.id}>{lan.name} · {lan.prefix}</option>{/each}
    </select>
   </label>
   <label>LAN scan interval
    <select bind:value={interval} disabled={api.readOnly() || !network}>
     {#each [60,300,900] as seconds}<option value={seconds}>{seconds/60} {seconds===60?'minute':'minutes'}</option>{/each}
    </select>
   </label>
   <label class="row"><input type="checkbox" disabled={api.readOnly()} bind:checked={internet}/>Check Internet access</label>
   <button class="btn primary" disabled={api.readOnly() || !configured || busy || (!selected && !!network) || (!network && !internet) || !dirty}
    onclick={()=>update({network,interval,internet})}><Play size={13}/>{enabled?'Apply changes':'Start checks'}</button>
  </div>
  <p>{#if selected}Ping {selected.prefix} from {selected.address}. {/if}Gateway and Internet tests run every 30 seconds. Internet checks use DNS and HTTPS to www.google.com/generate_204 via the system route. Settings persist after restart.</p>
  <Enroll bind:this={dialog} proposals devices={snapshot.devices} {finished}/>
 {/if}
 {#if error || watch.notice}<div class="notice" role="alert">{error || watch.notice}</div>{/if}
 <div class="checks">
  {#each checks as item}
   <div class="check">
    <item.icon size={20}/>
    <div><b>{item.name}</b><small>{item.check.detail}</small></div>
    <div class="right"><span class={['badge',item.check.status]}><i class="dot"></i>{item.check.status==='warning'?'Check':item.check.status==='down'?'Failed':labels[item.check.status]}</span>
     {#if item.check.status==='up'}<small>{num(item.check.latency)} ms</small>{/if}
    </div>
   </div>
  {/each}
 </div>
 {#if watch.history.length}
  <div class="history row">
   <span>Internet history</span>
   <div class="samples">
    {#each watch.history as point}
     <i class={point.status} title={stamp(point.time)+' · '+point.detail}></i>
    {/each}
   </div>
   <span>{watch.checking?'Checking…':'Last check '+clock(watch.internet.time)}</span>
  </div>
 {/if}
</section>
{#if !demo}
 <section class="panel targets">
  <div class="panelhead">
   <h2>Monitored targets <span class="count">{online} / {targets.length} online</span></h2>
   <button class="btn" onclick={devices}>Manage targets</button>
  </div>
  {#if targets.length}
   <div class="tablewrap">
    <table>
     <thead><tr><th>Target</th><th>Site</th><th>Address</th><th>Check</th><th>Status</th><th>Latency</th><th>Last attempt</th></tr></thead>
     <tbody>
      {#each targets as d (d.id)}
       <tr>
        <td><button class="link" onclick={()=>openDevice(d)}>{d.name}</button></td>
        <td>{d.site}</td><td class="mono">{d.address}</td><td>{d.model || d.source}</td>
        <td><span class={['badge',d.maintenance?'unknown':d.status]} title={d.message}>
         <i class="dot"></i>{d.maintenance?'Maintenance':status[d.status]}
        </span></td>
        <td>{d.status==='up' && !d.maintenance && d.latency != null ? num(d.latency)+' ms' : '–'}</td>
        <td>{stamp(d.lastAttempt ?? 0)}</td>
       </tr>
      {/each}
     </tbody>
    </table>
   </div>
  {:else}
   <p>Use Devices → Add target to monitor a VPS, a remote router or a service over an authorized connection.</p>
  {/if}
 </section>
{/if}
<section class="panel peers">
 <div class="panelhead"><h2>LAN devices <span class="count">{rows.length}</span></h2>
  <button class="btn" disabled={!rows.length} onclick={download}><Download size={14}/>Export CSV</button>
 </div>
 <div class="toolbar">
  <label class="field row"><Search size={14}/><input aria-label="Filter LAN devices" placeholder="Device, IP or MAC address" bind:value={filter}/></label>
  <select aria-label="Response status" bind:value={view}>
   <option value="all">All devices</option><option value="up">Online</option><option value="down">No reply</option><option value="cached">Cached</option><option value="unknown">Unknown</option>
  </select>
  <span class="muted" role="status">
   {#if watch.scanning}Scanning {watch.done} of {watch.total}<progress value={watch.done} max={watch.total}></progress>
   {:else if watch.lastScan}Last scan {clock(watch.lastScan)} · Next scan {clock(watch.nextScan)}
   {:else if !watch.config.network}Local neighbor cache · 15 s refresh{/if}
  </span>
 </div>
 <div class="tablewrap">
  <table>
   <thead><tr><th>IP address</th><th>Device</th><th>Status</th><th>Latency</th><th>Last reply</th><th>Misses</th><th>MAC address</th><th>Adapter</th><th></th></tr></thead>
   <tbody>
    {#each rows as {peer,device,conflict}}
     <tr>
      <td class="mono">{peer.address}</td>
      <td>{#if device}<button class="link" onclick={()=>openDevice(device)}>{device.name}</button>{:else}{conflict?'Multiple matches':'–'}{/if}</td>
      <td><span class={['badge',peer.status]}><i class="dot"></i>{labels[peer.status]}</span></td>
      <td>{peer.status==='up'?num(peer.latency)+' ms':'–'}</td>
      <td>{stamp(peer.lastSeen)}</td><td>{peer.misses}</td><td class="mono">{peer.mac || '–'}</td><td>{peer.network}</td>
      <td>{#if !demo && !device && !conflict}<button class="btn" disabled={api.readOnly()} onclick={()=>propose(peer)}>Add target</button>{/if}</td>
     </tr>
    {/each}
   </tbody>
  </table>
  {#if !rows.length}<div class="empty">{watch.peers.length?'No matching devices':'No LAN devices observed yet'}</div>{/if}
 </div>
 <p>Cached entries come from the operating system. Only an echo reply confirms reachability. A device can block ping. Two consecutive misses turn the indicator red.</p>
</section>
<style>
 .config,.checks,.history,.toolbar{padding:10px 12px}
 .config{display:flex;align-items:end;gap:12px;flex-wrap:wrap}
 .config label:not(.row){display:grid;min-width:0;gap:5px}
 .config label:first-child{flex:1 1 240px}
 .config label.row{min-height:28px}
 .config .btn{margin-left:auto}
 p{color:var(--secondary);font-size:12px;padding:10px 12px;line-height:1.55}
 .config+p{padding-top:0}
 .checks{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));border-top:1px solid var(--border);gap:10px}
 .check{display:flex;align-items:center;gap:12px;padding:7px 12px;color:var(--secondary);min-width:0}
 .check+.check{border-left:1px solid var(--border)}
 .check b{color:var(--text)}
 .check small{display:block;margin-top:3px;overflow-wrap:anywhere}
 .right{margin-left:auto;text-align:right}
 .history{border-top:1px solid var(--border);font-size:12px;flex-wrap:wrap}
 .samples{display:flex;gap:2px;flex:1;min-width:120px;height:15px}
 .samples i{flex:1;max-width:20px;background:var(--status)}
 .peers,.targets{margin-top:var(--gap)}
 .targets .tablewrap{max-height:320px}
 .targets th{position:sticky;top:0;background:var(--cap)}
 .toolbar{margin:0}
 .cached{--status:var(--muted)}
 progress{display:inline-block;vertical-align:middle;margin-left:8px;max-width:100px}
 @media(max-width:1050px){.checks{grid-template-columns:1fr}.check+.check{border:0}.check{padding:3px}.config .btn{margin-left:0}}
</style>
