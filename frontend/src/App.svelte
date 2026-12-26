<script lang="ts">
 import {onMount,tick} from 'svelte'
 import {LayoutDashboard,Server,Workflow,ChartSpline,ChartPie,Radar,RadioTower,Bell,ScrollText,Settings,Sun,Moon,PanelLeft,ChevronRight,ChevronDown,Search,Pause,Play,X,Database,Radio,FlaskConical,RefreshCw,SlidersHorizontal,Check,Activity,ScanLine} from '@lucide/svelte'
 import type {Page,Mode,Snapshot,Device,Port,Alarm,Audit} from './types'
 import {api} from './api'
 import {clock,errorText,stamp} from './format'
 import Summary from './Summary.svelte'
 import Neighbors from './Neighbors.svelte'
 import NetworkMap from './NetworkMap.svelte'
 import Inventory from './Inventory.svelte'
 import Traffic from './Traffic.svelte'
 import Flows from './Flows.svelte'
 import Journal from './Journal.svelte'
 import PortTable from './PortTable.svelte'
 import Incidents from './Incidents.svelte'
 import PortRanking from './PortRanking.svelte'
 import Preferences from './Preferences.svelte'
 import Enroll from './Enroll.svelte'
 import Availability from './Availability.svelte'
 import Icon from './Icon.svelte'

 const nav:{id:Page;name:string;title:string;icon:typeof Bell}[]=[
  {id:'overview',name:'Overview',title:'Network overview',icon:LayoutDashboard},
  {id:'devices',name:'Devices',title:'Devices',icon:Server},
  {id:'neighbors',name:'Discovery',title:'Neighbor discovery',icon:Radar},
  {id:'map',name:'Topology',title:'Topology',icon:Workflow},
  {id:'traffic',name:'Traffic',title:'Traffic analysis',icon:ChartSpline},
  {id:'flows',name:'Flows',title:'Flow analysis',icon:ChartPie},
  {id:'alarms',name:'Alarms',title:'Alarms',icon:Bell},
  {id:'events',name:'Events',title:'Network events',icon:RadioTower},
  {id:'health',name:'Availability',title:'Availability',icon:Activity},
  {id:'audit',name:'Audit log',title:'Change log',icon:ScrollText},
  {id:'settings',name:'Settings',title:'Settings',icon:Settings}
 ]
 const defaults={stats:true,chart:true,map:true,alerts:true,ports:true}
 function loadWidgets(){
  try{return {...defaults,...JSON.parse(localStorage.getItem('sn.widgets')||'{}')}}catch{return defaults}
 }
 const auditNames:Record<string,string>={ack:'Alarm acknowledged',maintenance:'Maintenance window',threshold:'Threshold changed',add:'Target added',remove:'Target removed'}
 let widgets=$state<Record<string,boolean>>(loadWidgets())
 let dark=$state(localStorage.getItem('sn.theme')!=='light')
 const initialMode:Mode=localStorage.getItem('sn.mode')==='live'?'live':'demo'
 let mode=$state<Mode>(initialMode)
 let page=$state<Page>('overview'),collapsed=$state(false),mobile=$state(false),paused=$state(false)
 let snapshot=$state.raw<Snapshot>(),audit=$state.raw<Audit[]>([]),error=$state(''),toast=$state('')
 let selectedDevice=$state(''),portId=$state(localStorage.getItem('sn.port.'+initialMode)??'')
 let search=$state(''),searchDialog:HTMLDialogElement,searchInput:HTMLInputElement
 let limitDialog:HTMLDialogElement,editing=$state<Port>(),value=$state(85),saving=$state(false),saveError=$state('')
 let main:HTMLElement,ready=$state(false)
 let sequence=0,toastTimer:number
 let current=$derived(nav.find(item=>item.id===page)!)
 let rows=$derived(snapshot?.devices.flatMap(device=>device.ports.map(port=>({device,port})))??[])
 let detail=$derived(snapshot?.devices.find(d=>d.id===selectedDevice))
 let unread=$derived(snapshot?.alarms.filter(a=>!a.acked&&!a.closed).length??0)
 let sites=$derived(new Set(snapshot?.devices.map(d=>d.site)).size)
 let matches=$derived.by(()=>{
  const q=search.toLowerCase().trim()
  const devices=snapshot?.devices.filter(d=>[d.name,d.address,d.site,d.vendor,d.model].join(' ').toLowerCase().includes(q)).slice(0,8)??[]
  const ports=q?rows.filter(r=>[r.device.name,r.port.name,r.port.alias,r.port.mac].join(' ').toLowerCase().includes(q)).slice(0,7):[]
  return {devices,ports}
 })
 $effect(()=>{document.documentElement.dataset.theme=dark?'dark':'light';localStorage.setItem('sn.theme',dark?'dark':'light')})
 $effect(()=>localStorage.setItem('sn.widgets',JSON.stringify(widgets)))
 $effect(()=>{if(portId&&snapshot?.mode===mode)localStorage.setItem('sn.port.'+mode,portId)})
 function notify(msg:string){
  toast=msg;clearTimeout(toastTimer);toastTimer=window.setTimeout(()=>toast='',3600)
 }
 async function refresh(){
  const req=++sequence,source=mode
  try{
   const [s,a]=await Promise.all([api.state(source),page==='audit'?api.audit(source):Promise.resolve(null)])
   if(req!==sequence||mode!==source)return
   if(a)audit=a
   snapshot=s;error=''
   if(!s.devices.some(d=>d.ports.some(p=>p.id===portId)))portId=s.devices.flatMap(d=>d.ports)[0]?.id??''
  }catch(e){if(req===sequence)error=errorText(e)}
 }
 onMount(()=>{
  ready=true
  void refresh()
  const t=setInterval(()=>{if(!paused&&!document.hidden)void refresh()},5000)
  return ()=>{clearInterval(t);clearTimeout(toastTimer)}
 })
 function go(next:Page){
  page=next;selectedDevice='';mobile=false;main?.scrollTo(0,0)
  if(page==='audit')void refresh()
 }
 function togglePause(){paused=!paused;if(!paused)void refresh()}
 function setMode(next:Mode){
  if(mode===next)return
  snapshot=undefined;error='';mode=next;selectedDevice='';portId=localStorage.getItem('sn.port.'+next)??''
  audit=[];paused=false
  localStorage.setItem('sn.mode',mode)
  void refresh()
 }
 function openDevice(d:Device){go('devices');selectedDevice=d.id}
 function showPort(p:Port){portId=p.id;go('traffic')}
 function openAlarm(a:Alarm){
  const device=snapshot?.devices.find(d=>d.id===a.device),p=device?.ports.find(p=>p.id===a.port)
  if(p)showPort(p);else if(device)openDevice(device);else notify('This device is no longer monitored')
 }
 async function ack(a:Alarm){
  try{await api.ack(mode,a.id);notify('Alarm acknowledged');await refresh()}catch(e){notify(errorText(e))}
 }
 async function edit(port:Port){
  editing=port;value=port.threshold;saveError='';await tick();limitDialog.showModal()
 }
 async function saveLimit(e:SubmitEvent){
  e.preventDefault();if(!editing||saving)return
  saving=true;saveError=''
  try{await api.limit(mode,editing.id,value);limitDialog.close();notify('Threshold saved');await refresh()}catch(e){saveError=errorText(e)}finally{saving=false}
 }
 async function openSearch(){
  search='';searchDialog.showModal();await tick();searchInput.focus()
 }
 function keyboard(e:KeyboardEvent){
  if(!ready)return
  if(e.key==='Escape')mobile=false
  if((e.metaKey||e.ctrlKey)&&e.key.toLowerCase()==='k'&&!limitDialog.open){e.preventDefault();void openSearch()}
 }
 function enter(e:KeyboardEvent){
  if(e.key!=='Enter')return
  e.preventDefault()
  const d=matches.devices[0],p=matches.ports[0]?.port
  if(d){searchDialog.close();openDevice(d)}
  else if(p){searchDialog.close();showPort(p)}
 }
</script>

<svelte:window onkeydown={keyboard}/>
<div class={['shell',{collapsed,mobile}]}>
 {#if mobile}<button class="scrim" aria-label="Close navigation" onclick={()=>mobile=false}></button>{/if}
 <aside>
  <button class="brand" onclick={()=>go('overview')} aria-label="SteadyNet overview"><img src="/mark.svg" alt="" width="34" height="34"/><span>Steady<b>Net</b></span></button>
  <nav aria-label="Main navigation">
   {#each nav as item,i}
    {#if i===0||item.id==='alarms'}<div class="navlabel">{i===0?'Network':'Operations'}</div>{/if}
    {#if item.id==='settings'}<div class="spacer"></div>{/if}
    <button class={['navitem',{active:page===item.id}]} aria-label={item.name} aria-current={page===item.id?'page':undefined} title={item.name} onclick={()=>go(item.id)}>
     <item.icon size={18}/><span>{item.name}</span>
     {#if item.id==='alarms'&&unread}<b>{unread}</b>{/if}
    </button>
   {/each}
  </nav>
  <div class="sidefoot">
   <div class={['db',error?'down':'up']}><Database size={17}/><i class="dot"></i></div>
   <div><b>Local service</b><small>{error?'Connection failed':snapshot?'Connected':'Connecting…'}</small></div>
   <span>v0.1</span>
  </div>
 </aside>
 <div class="content">
  <header>
   <button class="iconbtn" aria-label="Toggle navigation" onclick={()=>{if(window.innerWidth<=800)mobile=!mobile;else collapsed=!collapsed}}><PanelLeft size={18}/></button>
   <i class="divider"></i>
   <div class="breadcrumbs">Network <ChevronRight size={14}/><b>{current.name}</b></div>
   <button class="search" aria-label="Search" onclick={openSearch}><Search size={16}/><span>Search devices and ports</span><kbd>Ctrl+K</kbd></button>
   <label class="mode">
    {#if mode==='demo'}<FlaskConical size={15}/>Demo network{:else}<Radio size={15}/>Live network{/if}
    <ChevronDown size={14}/>
    <select aria-label="Data source" value={mode} onchange={e=>setMode(e.currentTarget.value as Mode)}>
     <option value="demo">Demo network (simulated)</option>
     <option value="live">Live network (measured)</option>
    </select>
   </label>
   <i class="divider"></i>
   <button class="iconbtn" aria-label={dark?'Use light theme':'Use dark theme'} title="Switch theme" onclick={()=>dark=!dark}>{#if dark}<Sun size={18}/>{:else}<Moon size={18}/>{/if}</button>
   <button class="iconbtn bell" aria-label="Open alarms" onclick={()=>go('alarms')}><Bell size={18}/>{#if unread}<i></i>{/if}</button>
  </header>
  <main bind:this={main}>
   <div class="inner">
    <div class="titlebar">
     <div><h1>{current.title}</h1>
     {#if snapshot&&page==='overview'}<div class="subtitle">{sites} {sites===1?'site':'sites'} <i>·</i> {snapshot.devices.length} Devices <i>·</i> {mode==='demo'?'Simulated data':'Local and configured targets'}</div>{/if}
     </div>
     <div class="actions">
      {#if page==='devices'&&snapshot&&mode==='live'}
       <Enroll {detail} devices={snapshot.devices} finished={msg=>{notify(msg);selectedDevice='';void refresh()}}/>
      {/if}
      {#if snapshot}
       <span class={['live',error?'down':paused?'warning':'up']}><i class="dot"></i>{error?'Disconnected':paused?'Paused':'Up to date'}</span>
       <span class="time">{clock(snapshot.time)}</span>
       <button class="iconbtn bordered" title={paused?'Resume updates':'Pause updates'} aria-label={paused?'Resume updates':'Pause updates'} onclick={togglePause}>{#if paused}<Play size={14}/>{:else}<Pause size={14}/>{/if}</button>
      {/if}
     </div>
    </div>
    {#if error}<div class="notice row" role="alert">{error}<button class="btn" onclick={refresh}><RefreshCw size={14}/>Retry</button></div>{/if}
    {#if snapshot}
     {#if page==='overview'}
      {#if widgets.stats}<Summary {snapshot} {rows} {go}/>{/if}
      <div class="overview-grid">
       {#if widgets.chart}<Traffic {snapshot} {rows} bind:portId expand={()=>go('traffic')} {edit} {notify}/>{/if}
       {#if widgets.map}<NetworkMap {snapshot} {openDevice} expand={()=>go('map')}/>{/if}
       {#if widgets.alerts}<Incidents {snapshot} {openAlarm} {ack} expand={()=>go('alarms')}/>{/if}
       {#if widgets.ports}<PortRanking {rows} {showPort} expand={()=>go('traffic')}/>{/if}
      </div>
     {:else if page==='devices'}
      {#if mode==='demo'&&!detail}
       <div class="mode-note row">These devices are simulated. <button class="textbtn" onclick={()=>setMode('live')}>Switch to live data</button></div>
      {/if}
      <Inventory finished={msg=>{notify(msg);void refresh()}} {snapshot} {detail} {openDevice} {showPort} {edit} back={()=>go('devices')}/>
     {:else if page==='traffic'}
      <Traffic {snapshot} {rows} bind:portId full expand={()=>go('traffic')} {edit} {notify}/>
      <PortTable {rows} id={portId} {showPort} {edit}/>
     {:else if page==='flows'}
      <Flows {snapshot} {notify}/>
     {:else if page==='neighbors'}
      <Neighbors {snapshot} {openDevice} finished={msg=>{notify(msg);void refresh()}}/>
     {:else if page==='map'}
      <NetworkMap {snapshot} {openDevice} full expand={()=>{}}/>
     {:else if page==='alarms'}
      <Incidents {snapshot} {openAlarm} {ack} full expand={()=>{}}/>
     {:else if page==='events'}
      <Journal {snapshot} {notify} {openDevice}/>
     {:else if page==='health'}
      <Availability {snapshot} {openDevice} {notify}/>
     {:else if page==='audit'}
      <section class="panel tablewrap">
       <div class="panelhead"><h2>Recent changes</h2><span class="muted">{mode==='demo'?'Demo network':'Live network'}</span></div>
       <table><thead><tr><th>Time</th><th>Action</th><th>Object</th><th>Value</th></tr></thead><tbody>
       {#each audit as entry}
        {const target=$derived(rows.find(r=>r.port.id===entry.subject))}
        <tr><td>{stamp(entry.time)}</td><td>{auditNames[entry.action]??entry.action}</td>
        <td>{entry.action==='ack'?'Alarm #'+entry.value:target?target.device.name+' / '+target.port.name:snapshot.devices.find(d=>d.id===entry.subject)?.name??entry.subject}</td>
        <td>{entry.action==='threshold'?entry.value+'%':entry.action==='maintenance'?(entry.value?'Until '+stamp(entry.value):'Ended'):'–'}</td></tr>
       {/each}
       </tbody></table>
       {#if !audit.length}<div class="empty"><ScrollText size={22}/>No changes yet</div>{/if}
      </section>
     {:else}
      <Preferences bind:dark bind:widgets {mode} {setMode}/>
     {/if}
    {:else if !error}
     <div class="empty"><Activity size={24}/>Loading data…</div>
    {/if}
   </div>
  </main>
 </div>
</div>

<dialog bind:this={searchDialog} class="searchdialog">
 <div class="row find"><Search size={18}/><input aria-label="Find device or port" placeholder="Name, address or port" bind:value={search} bind:this={searchInput} onkeydown={enter}/><button class="iconbtn" aria-label="Close search" onclick={()=>searchDialog.close()}><X size={18}/></button></div>
 <div class="results">
  {#each matches.devices as d}
   <button onclick={()=>{searchDialog.close();openDevice(d)}}><Icon kind={d.kind}/><b>{d.name}</b><span>{d.address}</span></button>
  {/each}
  {#each matches.ports as {device,port}}
   <button onclick={()=>{searchDialog.close();showPort(port)}}><ChartSpline size={17}/><b>{port.name} · {port.alias}</b><span>{device.name}</span></button>
  {/each}
  {#if !matches.devices.length&&!matches.ports.length}<div class="empty"><ScanLine size={20}/>No results</div>{/if}
 </div>
</dialog>
<dialog bind:this={limitDialog}>
 <form onsubmit={saveLimit}>
  <h2 class="row"><SlidersHorizontal size={17}/>Edit threshold</h2>
  <p>{editing?.name} · {mode==='demo'?'Demo network':'Live network'}</p>
  <label>Utilization (%)<input aria-label="Utilization (%)" type="number" min="5" max="100" step="1" required bind:value/></label>
  <p>An alarm opens when either direction reaches the threshold. It clears when both fall more than three percentage points below it.</p>
  {#if saveError}<div class="notice">{saveError}</div>{/if}
  <div class="formactions"><button type="button" class="btn" onclick={()=>limitDialog.close()}>Cancel</button><button type="submit" class="btn primary" disabled={saving}><Check size={16}/>Save</button></div>
 </form>
</dialog>
{#if toast}<div class="toast" role="status">{toast}</div>{/if}
