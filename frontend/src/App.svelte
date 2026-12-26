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
  {id:'overview',name:'Übersicht',title:'Netzwerkübersicht',icon:LayoutDashboard},
  {id:'devices',name:'Geräte',title:'Geräte',icon:Server},
  {id:'neighbors',name:'Erkennung',title:'Nachbarerkennung',icon:Radar},
  {id:'map',name:'Topologie',title:'Topologie',icon:Workflow},
  {id:'traffic',name:'Traffic',title:'Traffic-Analyse',icon:ChartSpline},
  {id:'flows',name:'Flows',title:'Flow-Analyse',icon:ChartPie},
  {id:'alarms',name:'Alarme',title:'Alarme',icon:Bell},
  {id:'events',name:'Ereignisse',title:'Netzwerkereignisse',icon:RadioTower},
  {id:'health',name:'Verfügbarkeit',title:'Verfügbarkeit',icon:Activity},
  {id:'audit',name:'Protokoll',title:'Änderungsprotokoll',icon:ScrollText},
  {id:'settings',name:'Einstellungen',title:'Einstellungen',icon:Settings}
 ]
 const defaults={stats:true,chart:true,map:true,alerts:true,ports:true}
 function loadWidgets(){
  try{return {...defaults,...JSON.parse(localStorage.getItem('sn.widgets')||'{}')}}catch{return defaults}
 }
 const auditNames:Record<string,string>={ack:'Alarm bestätigt',maintenance:'Wartungsfenster',threshold:'Grenzwert geändert',add:'Ziel hinzugefügt',remove:'Ziel entfernt'}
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
  if(p)showPort(p);else if(device)openDevice(device);else notify('Gerät ist nicht mehr erfasst')
 }
 async function ack(a:Alarm){
  try{await api.ack(mode,a.id);notify('Alarm bestätigt');await refresh()}catch(e){notify(errorText(e))}
 }
 async function edit(port:Port){
  editing=port;value=port.threshold;saveError='';await tick();limitDialog.showModal()
 }
 async function saveLimit(e:SubmitEvent){
  e.preventDefault();if(!editing||saving)return
  saving=true;saveError=''
  try{await api.limit(mode,editing.id,value);limitDialog.close();notify('Grenzwert gespeichert');await refresh()}catch(e){saveError=errorText(e)}finally{saving=false}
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
 {#if mobile}<button class="scrim" aria-label="Menü schließen" onclick={()=>mobile=false}></button>{/if}
 <aside>
  <button class="brand" onclick={()=>go('overview')} aria-label="SteadyNet Übersicht"><img src="/mark.svg" alt="" width="34" height="34"/><span>Steady<b>Net</b></span></button>
  <nav aria-label="Hauptnavigation">
   {#each nav as item,i}
    {#if i===0||item.id==='alarms'}<div class="navlabel">{i===0?'Netzwerk':'Betrieb'}</div>{/if}
    {#if item.id==='settings'}<div class="spacer"></div>{/if}
    <button class={['navitem',{active:page===item.id}]} aria-label={item.name} aria-current={page===item.id?'page':undefined} title={item.name} onclick={()=>go(item.id)}>
     <item.icon size={18}/><span>{item.name}</span>
     {#if item.id==='alarms'&&unread}<b>{unread}</b>{/if}
    </button>
   {/each}
  </nav>
  <div class="sidefoot">
   <div class={['db',error?'down':'up']}><Database size={17}/><i class="dot"></i></div>
   <div><b>Lokaler Dienst</b><small>{error?'Verbindung gestört':snapshot?'Verbunden':'Verbinde …'}</small></div>
   <span>v0.1</span>
  </div>
 </aside>
 <div class="content">
  <header>
   <button class="iconbtn" aria-label="Navigation umschalten" onclick={()=>{if(window.innerWidth<=800)mobile=!mobile;else collapsed=!collapsed}}><PanelLeft size={18}/></button>
   <i class="divider"></i>
   <div class="breadcrumbs">Netzwerk <ChevronRight size={14}/><b>{current.name}</b></div>
   <button class="search" aria-label="Suchen" onclick={openSearch}><Search size={16}/><span>Geräte und Ports suchen</span><kbd>Strg K</kbd></button>
   <label class="mode">
    {#if mode==='demo'}<FlaskConical size={15}/>Demo-Netz{:else}<Radio size={15}/>Live-Netz{/if}
    <ChevronDown size={14}/>
    <select aria-label="Datenquelle" value={mode} onchange={e=>setMode(e.currentTarget.value as Mode)}>
     <option value="demo">Demo-Netz · Simulation</option>
     <option value="live">Live-Netz · Echte Messwerte</option>
    </select>
   </label>
   <i class="divider"></i>
   <button class="iconbtn" aria-label={dark?'Helles Design':'Dunkles Design'} title="Design wechseln" onclick={()=>dark=!dark}>{#if dark}<Sun size={18}/>{:else}<Moon size={18}/>{/if}</button>
   <button class="iconbtn bell" aria-label="Alarme öffnen" onclick={()=>go('alarms')}><Bell size={18}/>{#if unread}<i></i>{/if}</button>
  </header>
  <main bind:this={main}>
   <div class="inner">
    <div class="titlebar">
     <div><h1>{current.title}</h1>
     {#if snapshot&&page==='overview'}<div class="subtitle">{sites} {sites===1?'Standort':'Standorte'} <i>·</i> {snapshot.devices.length} Geräte <i>·</i> {mode==='demo'?'Simulierte Daten':'Lokale und konfigurierte Ziele'}</div>{/if}
     </div>
     <div class="actions">
      {#if page==='devices'&&snapshot&&mode==='live'}
       <Enroll {detail} devices={snapshot.devices} finished={msg=>{notify(msg);selectedDevice='';void refresh()}}/>
      {/if}
      {#if snapshot}
       <span class={['live',error?'down':paused?'warning':'up']}><i class="dot"></i>{error?'Getrennt':paused?'Pausiert':'Aktuell'}</span>
       <span class="time">{clock(snapshot.time)}</span>
       <button class="iconbtn bordered" title={paused?'Aktualisierung fortsetzen':'Ansicht pausieren'} aria-label={paused?'Aktualisierung fortsetzen':'Ansicht pausieren'} onclick={togglePause}>{#if paused}<Play size={14}/>{:else}<Pause size={14}/>{/if}</button>
      {/if}
     </div>
    </div>
    {#if error}<div class="notice row" role="alert">{error}<button class="btn" onclick={refresh}><RefreshCw size={14}/>Erneut versuchen</button></div>{/if}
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
       <div class="mode-note row">Du siehst simulierte Geräte. <button class="textbtn" onclick={()=>setMode('live')}>Zum Live-Netz wechseln</button></div>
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
       <div class="panelhead"><h2>Letzte Änderungen</h2><span class="muted">{mode==='demo'?'Demo-Netz':'Live-Netz'}</span></div>
       <table><thead><tr><th>Zeitpunkt</th><th>Aktion</th><th>Objekt</th><th>Wert</th></tr></thead><tbody>
       {#each audit as entry}
        {const target=$derived(rows.find(r=>r.port.id===entry.subject))}
        <tr><td>{stamp(entry.time)}</td><td>{auditNames[entry.action]??entry.action}</td>
        <td>{entry.action==='ack'?'Alarm #'+entry.value:target?target.device.name+' / '+target.port.name:snapshot.devices.find(d=>d.id===entry.subject)?.name??entry.subject}</td>
        <td>{entry.action==='threshold'?entry.value+' %':entry.action==='maintenance'?(entry.value?'Bis '+stamp(entry.value):'Beendet'):'–'}</td></tr>
       {/each}
       </tbody></table>
       {#if !audit.length}<div class="empty"><ScrollText size={22}/>Noch keine Änderungen</div>{/if}
      </section>
     {:else}
      <Preferences bind:dark bind:widgets {mode} {setMode}/>
     {/if}
    {:else if !error}
     <div class="empty"><Activity size={24}/>Messdaten werden geladen …</div>
    {/if}
   </div>
  </main>
 </div>
</div>

<dialog bind:this={searchDialog} class="searchdialog">
 <div class="row find"><Search size={18}/><input aria-label="Gerät oder Port suchen" placeholder="Name, Adresse oder Port" bind:value={search} bind:this={searchInput} onkeydown={enter}/><button class="iconbtn" aria-label="Suche schließen" onclick={()=>searchDialog.close()}><X size={18}/></button></div>
 <div class="results">
  {#each matches.devices as d}
   <button onclick={()=>{searchDialog.close();openDevice(d)}}><Icon kind={d.kind}/><b>{d.name}</b><span>{d.address}</span></button>
  {/each}
  {#each matches.ports as {device,port}}
   <button onclick={()=>{searchDialog.close();showPort(port)}}><ChartSpline size={17}/><b>{port.name} · {port.alias}</b><span>{device.name}</span></button>
  {/each}
  {#if !matches.devices.length&&!matches.ports.length}<div class="empty"><ScanLine size={20}/>Keine Treffer</div>{/if}
 </div>
</dialog>
<dialog bind:this={limitDialog}>
 <form onsubmit={saveLimit}>
  <h2 class="row"><SlidersHorizontal size={17}/>Grenzwert ändern</h2>
  <p>{editing?.name} · {mode==='demo'?'Demo-Netz':'Live-Netz'}</p>
  <label>Auslastung in Prozent<input aria-label="Auslastung in Prozent" type="number" min="5" max="100" step="1" required bind:value/></label>
  <p>Der höhere Wert aus Empfang und Versand löst den Alarm aus. Er endet, sobald die Last mehr als drei Prozentpunkte unter dem Grenzwert liegt.</p>
  {#if saveError}<div class="notice">{saveError}</div>{/if}
  <div class="formactions"><button type="button" class="btn" onclick={()=>limitDialog.close()}>Abbrechen</button><button type="submit" class="btn primary" disabled={saving}><Check size={16}/>Speichern</button></div>
 </form>
</dialog>
{#if toast}<div class="toast" role="status">{toast}</div>{/if}
