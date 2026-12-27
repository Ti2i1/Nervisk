<script lang="ts">
 import {onMount,tick} from 'svelte'
 import {LayoutDashboard,Server,Workflow,ChartSpline,ChartPie,Radar,RadioTower,Bell,ScrollText,Settings,Sun,Moon,PanelLeft,ChevronDown,Search,Pause,Play,X,Radio,FlaskConical,RefreshCw,SlidersHorizontal,Check,Activity,ScanLine,Plug} from '@lucide/svelte'
 import type {Page,Mode,Snapshot,Device,Port,Alarm,Audit} from './types'
 import {api} from './api'
 import {clock,errorText,stamp,checkLabel} from './format'
 import NetworkWatch from './NetworkWatch.svelte'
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
 import Integrations from './Integrations.svelte'
 import Preferences from './Preferences.svelte'
 import Enroll from './Enroll.svelte'
 import Availability from './Availability.svelte'
 import Icon from './Icon.svelte'

 const nav:{id:Page;name:string;title:string;icon:typeof Bell}[]=[
  {id:'overview',name:'Overview',title:'Network overview',icon:LayoutDashboard},
  {id:'watch',name:'Network watch',title:'Network watch',icon:Radio},
  {id:'devices',name:'Devices',title:'Devices',icon:Server},
  {id:'neighbors',name:'Discovery',title:'Neighbor discovery',icon:Radar},
  {id:'map',name:'Topology',title:'Topology',icon:Workflow},
  {id:'traffic',name:'Traffic',title:'Traffic analysis',icon:ChartSpline},
  {id:'flows',name:'Flows',title:'Flow analysis',icon:ChartPie},
  {id:'alarms',name:'Alarms',title:'Alarms',icon:Bell},
  {id:'events',name:'Events',title:'Network events',icon:RadioTower},
  {id:'health',name:'Availability',title:'Availability',icon:Activity},
  {id:'audit',name:'Audit log',title:'Change log',icon:ScrollText},
  {id:'settings',name:'Settings',title:'Settings',icon:Settings},
  {id:'integrations',name:'Integrations',title:'Integrations',icon:Plug}
 ]
 const defaults={stats:true,chart:true,map:true,alerts:true,ports:true}
 function loadWidgets(){
  try{return {...defaults,...JSON.parse(localStorage.getItem('sn.widgets')||'{}')}}catch{return defaults}
 }
 const auditNames:Record<string,string>={backup:'Backup requested',stop:'Service stop requested',watch:'Network watch settings',ack:'Alarm acknowledged',maintenance:'Maintenance window',threshold:'Threshold changed',add:'Target added',remove:'Target removed'}
 let widgets=$state<Record<string,boolean>>(loadWidgets())
 let dark=$state(localStorage.getItem('sn.theme')==='dark')
 const initialMode:Mode=localStorage.getItem('sn.mode')==='live'?'live':'demo'
 let mode=$state<Mode>(initialMode)
 const storedRefresh=Number(localStorage.getItem('sn.refresh'))
 let refreshSeconds=$state([5,15,30].includes(storedRefresh)?storedRefresh:5)
 let visible=$state(!document.hidden),refreshing=$state(false),searchOpen=$state(false)
 $effect(()=>localStorage.setItem('sn.refresh',String(refreshSeconds)))
 let page=$state<Page>('overview'),collapsed=$state(false),mobile=$state(false),paused=$state(false)
 let snapshot=$state.raw<Snapshot>(),audit=$state.raw<Audit[]>([]),error=$state(''),toast=$state('')
 let selectedDevice=$state(''),portId=$state(localStorage.getItem('sn.port.'+initialMode)??'')
 let search=$state(''),searchDialog:HTMLDialogElement,searchInput:HTMLInputElement
 let limitDialog:HTMLDialogElement,editing=$state<Port>(),value=$state(85),saving=$state(false),saveError=$state('')
 let main:HTMLElement,ready=$state(false)
 let sequence=0,toastTimer:number
 let failures=$state(0),readOnly=$state(false)
 let current=$derived(nav.find(item=>item.id===page)!)
 let rows=$derived(snapshot?.devices.flatMap(device=>device.ports.map(port=>({device,port})))??[])
 let detail=$derived(snapshot?.devices.find(d=>d.id===selectedDevice))
 let unread=$derived(snapshot?.alarms.filter(a=>!a.acked&&!a.closed).length??0)
 let sites=$derived(new Set(snapshot?.devices.map(d=>d.site)).size)
 let matches=$derived.by(()=>{
  if(!searchOpen)return {devices:[],ports:[] as typeof rows}
  const q=search.toLowerCase().trim()
  const devices=snapshot?.devices.filter(d=>[d.name,d.address,d.site,d.vendor,d.model].join(' ').toLowerCase().includes(q)).slice(0,8)??[]
  const ports:typeof rows=[]
  if(q)for(const r of rows){
   if([r.device.name,r.port.name,r.port.alias,r.port.mac].join(' ').toLowerCase().includes(q))ports.push(r)
   if(ports.length===7)break
  }
  return {devices,ports}
 })
 $effect(()=>{document.documentElement.dataset.theme=dark?'dark':'light';localStorage.setItem('sn.theme',dark?'dark':'light')})
 $effect(()=>localStorage.setItem('sn.widgets',JSON.stringify(widgets)))
 $effect(()=>{if(portId)localStorage.setItem('sn.port.'+mode,portId)})
 function notify(msg:string){
  toast=msg;clearTimeout(toastTimer);toastTimer=window.setTimeout(()=>toast='',3600)
 }
 async function refresh(){
  const req=++sequence,source=mode
  refreshing=true
  try{
   const [s,a]=await Promise.all([api.state(source),page==='audit'?api.audit(source):Promise.resolve(null)])
   if(req!==sequence||mode!==source)return
   if(a)audit=a
   snapshot=s;error='';failures=0;readOnly=api.readOnly()
   if(!s.devices.some(d=>d.ports.some(p=>p.id===portId)))portId=s.devices.find(d=>d.ports.length)?.ports[0].id??''
  }catch(e){if(req===sequence){error=errorText(e);failures=Math.min(6,failures+1)}}
  finally{if(req===sequence)refreshing=false}
 }
 // Arm a single timer only after a response. Hidden and paused views need no timer.
 $effect(()=>{
  if(!ready||!visible||paused||refreshing)return
  const delay=failures?Math.min(30,2**(failures-1)):refreshSeconds
  const timer=window.setTimeout(refresh,delay*1000)
  return ()=>clearTimeout(timer)
 })
 onMount(()=>{
  ready=true
  void refresh()
  function visibilityChanged(){
   visible=!document.hidden
   if(visible&&!paused&&!refreshing)void refresh()
  }
  document.addEventListener('visibilitychange',visibilityChanged)
  return ()=>{document.removeEventListener('visibilitychange',visibilityChanged);clearTimeout(toastTimer)}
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
  if(readOnly){notify('Read-only session. Run steadyctl open --operator to edit thresholds.');return}
  editing=port;value=port.threshold;saveError='';await tick();limitDialog.showModal()
 }
 async function saveLimit(e:SubmitEvent){
  e.preventDefault();if(!editing||saving)return
  saving=true;saveError=''
  try{await api.limit(mode,editing.id,value);limitDialog.close();notify('Threshold saved');await refresh()}catch(e){saveError=errorText(e)}finally{saving=false}
 }
 async function openSearch(){
  search='';searchOpen=true;searchDialog.showModal();await tick();searchInput.focus()
 }
 function keyboard(e:KeyboardEvent){
  if(!ready)return
  if(e.key==='Escape')mobile=false
  if((e.metaKey||e.ctrlKey)&&e.key.toLowerCase()==='k'&&!document.querySelector('dialog[open]')){e.preventDefault();void openSearch()}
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
  <header>
   <button class="brand" onclick={()=>go('overview')} aria-label="Nervisk overview">
    <img src="/mark.png" alt="" width="34" height="34"/><span>Nervisk</span>
   </button>
   <span class="product">Network Monitor</span>
   <label class="mode">
    {#if mode==='demo'}<FlaskConical size={15}/>Demo network{:else}<Radio size={15}/>Live network{/if}
    <ChevronDown size={14}/>
    <select aria-label="Data source" value={mode} onchange={e=>setMode(e.currentTarget.value as Mode)}>
     <option value="demo">Demo network (simulated)</option>
     <option value="live">Live network (measured)</option>
    </select>
   </label>
   <button class="title-button" aria-label={dark?'Use light theme':'Use dark theme'} title="Switch theme" onclick={()=>dark=!dark}>{#if dark}<Sun size={17}/>{:else}<Moon size={17}/>{/if}</button>
  </header>
  <div class="commandbar">
   <button class="iconbtn" title="Toggle navigation" aria-label="Toggle navigation" onclick={()=>{if(window.innerWidth<=800)mobile=!mobile;else collapsed=!collapsed}}><PanelLeft size={16}/></button>
   <i class="divider"></i>
   <button class="btn" aria-label="Refresh" disabled={refreshing} title="Refresh now" onclick={()=>refresh()}><RefreshCw size={14}/><span>Refresh</span></button>
   <button class="btn" disabled={!snapshot} title={paused?'Resume updates':'Pause display updates'} aria-label={paused?'Resume updates':'Pause updates'} onclick={togglePause}>
    {#if paused}<Play size={14}/><span>Resume</span>{:else}<Pause size={14}/><span>Pause</span>{/if}
   </button>
   <i class="divider"></i>
   <button class="btn" aria-label="Open network watch" title="Network watch" onclick={()=>go('watch')}><Radar size={16}/><span>Network watch</span></button>
   <button class="btn bell" aria-label="Open alarms" title="Open alarms" onclick={()=>go('alarms')}><Bell size={15}/><span>Alarms</span>{#if unread}<b>{unread}</b>{/if}</button>
   <button class="search" aria-label="Search" onclick={openSearch}><Search size={15}/><span>Search devices and ports</span><kbd>Ctrl+K</kbd></button>
  </div>
  {#if mobile}<button class="scrim" aria-label="Close navigation" onclick={()=>mobile=false}></button>{/if}
  <aside>
   <nav aria-label="Main navigation">
    {#each nav as item}
     {#if item.id==='overview'||item.id==='traffic'||item.id==='alarms'||item.id==='settings'}
      <div class="navlabel">{item.id==='overview'?'Network':item.id==='traffic'?'Analysis':item.id==='alarms'?'Operations':'System'}</div>
     {/if}
     <button class={['navitem',{active:page===item.id}]} aria-label={item.name} aria-current={page===item.id?'page':undefined} title={item.name} onclick={()=>go(item.id)}>
      <item.icon size={16}/><span>{item.name}</span>
      {#if item.id==='alarms'&&unread}<b>{unread}</b>{/if}
     </button>
    {/each}
   </nav>
   {#if snapshot}
    <div class="connectivity">
     <div class="navlabel">Connectivity</div>
     <button title="View connection checks" onclick={()=>go('watch')}>
      {#each ['gateway','dns','internet'] as check}
       {const item=$derived(snapshot.watch[check as 'gateway'|'dns'|'internet'])}
       <span class="row"><i class={'dot '+item.status}></i>{check==='dns'?'DNS':check==='gateway'?'Gateway':'Internet'}<small>{checkLabel[item.status]}</small></span>
      {/each}
     </button>
    </div>
   {/if}
  </aside>
  <div class="content">
   <main bind:this={main}>
   <div class="inner">
    <div class="titlebar">
     <div class="heading"><current.icon size={21}/><h1>{current.title}</h1>
     {#if snapshot&&page==='overview'}<div class="subtitle">{sites} {sites===1?'site':'sites'} <i>·</i> {snapshot.devices.length} {snapshot.devices.length===1?'device':'devices'} <i>·</i> {mode==='demo'?'Simulated data':'Local and configured targets'}</div>{/if}
     </div>
     <div class="actions">
      {#if page==='devices'&&snapshot&&mode==='live'}
       <Enroll {detail} devices={snapshot.devices} finished={msg=>{notify(msg);selectedDevice='';void refresh()}}/>
      {/if}
      {#if snapshot&&page==='overview'}
        <button class="btn" onclick={()=>go('settings')}><SlidersHorizontal size={14}/>Customize</button>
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
     {:else if page==='watch'}
       <NetworkWatch {snapshot} {openDevice} devices={()=>go('devices')} live={()=>setMode('live')} finished={msg=>{notify(msg);void refresh()}}/>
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
     {:else if page==='integrations'}
      {#key mode}<Integrations {mode} devices={()=>{setMode('live');go('devices')}}/>{/key}
     {:else if page==='audit'}
      <section class="panel tablewrap">
       <div class="panelhead"><h2>Recent changes</h2><span class="muted">{mode==='demo'?'Demo network':'Live network'}</span></div>
       <table><thead><tr><th>Time</th><th>Action</th><th>Object</th><th>Value</th></tr></thead><tbody>
       {#each audit as entry}
        {const target=$derived(rows.find(r=>r.port.id===entry.subject))}
        <tr><td>{stamp(entry.time)}</td><td>{auditNames[entry.action]??entry.action}</td>
        <td>{entry.action==='ack'?'Alarm #'+entry.value:target?target.device.name+' / '+target.port.name:snapshot.devices.find(d=>d.id===entry.subject)?.name??entry.subject}</td>
        <td>{entry.action==='watch'&&entry.subject.includes('LAN')?entry.value/60+' min':entry.action==='threshold'?entry.value+'%':entry.action==='maintenance'?(entry.value?'Until '+stamp(entry.value):'Ended'):'–'}</td></tr>
       {/each}
       </tbody></table>
       {#if !audit.length}<div class="empty"><ScrollText size={22}/>No changes yet</div>{/if}
      </section>
     {:else}
      <Preferences updated={snapshot.time} bind:refreshSeconds bind:dark bind:widgets {mode} {setMode}/>
     {/if}
    {:else if !error}
     <div class="empty"><Activity size={24}/>Loading data…</div>
    {/if}
   </div>
  </main>
 </div>
 <footer>
   <span class={['row',error?'down':snapshot?'up':'unknown']}><i class="dot"></i>{api.native()?'Desktop':'Local service'} · {error?'Disconnected':snapshot?'Connected':'Connecting…'}</span>
   {#if snapshot}
    <span class="status-source">{mode==='demo'?'Simulated data':'Live measurements'}</span>
    <span class="clock">{paused?'Paused':'Updated '+clock(snapshot.time)}</span>
    {#if !paused}<span class="cycle">{failures?'Retry interval '+Math.min(30,2**(failures-1))+' s':'Refresh '+refreshSeconds+' s'}</span>{/if}
   {/if}
   {#if readOnly}<span class="role">Read only</span>{/if}
   <span class="version">0.2.0 dev</span>
  </footer>
 </div>

<dialog bind:this={searchDialog} class="searchdialog" onclose={()=>searchOpen=false}>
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
