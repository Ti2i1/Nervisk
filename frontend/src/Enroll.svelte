<script lang="ts">
 import {Plus,Trash2,Server,ShieldCheck} from '@lucide/svelte'
 import type {Device,Enrollment,Link} from './types'
 import {api} from './api'
 import {errorText} from './format'
 let {detail,devices,finished,proposals=false}:{proposals?:boolean;detail?:Device;devices:Device[];finished:(message:string)=>void}=$props()
 let dialog:HTMLDialogElement
 const native=api.native()
 const ports:Record<string,number>={icmp:0,snmp:161,https:443,http:80,tcp:443}
 let name=$state(''),host=$state(''),site=$state(''),interval=$state(30),protocol=$state('https'),port=$state(443),path=$state('/'),parent=$state('')
 let user=$state(''),community=$state(''),auth=$state(''),privacy=$state(''),version=$state('3')
 let saving=$state(false),error=$state('')
 export function propose(row:Link,observer:Device){
  if(!proposals||detail||row.conflict||row.to||observer.id!==row.from)return
  reset()
  name=(row.name||row.address||'').slice(0,90)
  site=observer.site
  host=row.address??''
  protocol='icmp'
  parent=observer.id
  port=0
  show()
 }
 function clear(){auth=privacy=community=''}
 function show(){error='';clear();dialog.showModal()}
 function reset(){
  name=host=site=parent=user='';path='/';interval=30;version='3';protocol='https';port=443;clear()
 }
 async function save(e:SubmitEvent){
  e.preventDefault()
  if(saving)return
  saving=true;error=''
  try{
   if(detail){
    await api.removeTarget(detail.id)
    dialog.close()
    finished('Target removed')
   }else{
    const enrollment:Enrollment={target:{name,host,site,interval,protocol,parent,port:protocol==='icmp'?0:port},secret:{}}
    if(protocol==='http'||protocol==='https')enrollment.target.path=path
    if(protocol==='snmp'){
     enrollment.target.version=version
     if(version==='3'){enrollment.target.user=user;enrollment.secret={auth,privacy}}
     else enrollment.secret={community}
    }
    await api.addTarget(enrollment)
    dialog.close();reset();finished('Target added')
   }
  }catch(e){error=errorText(e)}
  finally{saving=false;clear()}
 }
</script>

{#if !proposals&&!detail}
 <button class="btn primary" disabled={api.readOnly()} onclick={show}><Plus size={16}/>Add target</button>
{:else if detail&&detail.id.startsWith('host-')}
 <button class="btn red" disabled={api.readOnly()} onclick={show}><Trash2 size={15}/>Remove</button>
{/if}
<dialog bind:this={dialog} onclose={clear} oncancel={e=>{if(saving)e.preventDefault()}}>
 <form onsubmit={save}>
  {#if detail}
   <h2 class="row"><Trash2 size={18}/>Remove target</h2>
   <p>Stop monitoring <b>{detail.name}</b>? This closes active alarms and deletes sensor history and saved credentials. Port readings and availability reports expire on their normal schedule.</p>
  {:else}
   <h2 class="row"><Server size={18}/>Add monitoring target</h2>
   {#if proposals}<p>Check the reported address and name before adding a device you manage. Enter credentials separately for the new target.</p>
   {:else}<p>Enter a device or service on a network you manage.</p>{/if}
   <div class="fields">
    <label>Name<input required maxlength="90" placeholder="Core switch" bind:value={name}/></label>
    <label>Site<input maxlength="90" placeholder="Default" bind:value={site}/></label>
    <label class="wide">IP address or DNS name<input required maxlength="253" placeholder="switch.example.org" bind:value={host} autocapitalize="off" spellcheck="false"/></label>
    <label>Check type<select value={protocol} onchange={e=>{protocol=e.currentTarget.value;port=ports[protocol];clear()}}>
     <option value="https">HTTPS</option><option value="http">HTTP</option><option value="tcp">TCP</option>
     <option value="icmp">ICMP</option><option value="snmp" disabled={!native}>SNMP{native?'':' · Desktop or import'}</option>
    </select></label>
    {#if protocol!=='icmp'}<label>Port<input type="number" required min="1" max="65535" step="1" bind:value={port}/></label>{/if}
    {#if protocol==='http'||protocol==='https'}<label class="wide">Path<input bind:value={path} placeholder="/" maxlength="512"/></label>{/if}
    <label>Poll interval (seconds)<input type="number" min="5" max="3600" required bind:value={interval}/></label>
    <label>Connected to<select bind:value={parent}><option value="">Unknown</option>
     {#each devices.filter(d=>d.kind!=='sensor') as d}<option value={d.id}>{d.name}</option>{/each}
    </select></label>
    {#if protocol==='snmp'}
     <label>SNMP version<select bind:value={version} onchange={clear}><option value="3">v3 · authPriv</option><option value="2c">v2c</option><option value="1">v1</option></select></label>
     {#if version==='3'}
      <label>Username<input required maxlength="32" autocomplete="off" bind:value={user}/></label>
      <label>Auth · SHA-256<input required type="password" minlength="8" autocomplete="new-password" bind:value={auth}/></label>
      <label>Privacy · AES-128<input required type="password" minlength="8" autocomplete="new-password" bind:value={privacy}/></label>
     {:else}
      <label>Read-only community<input type="password" required autocomplete="off" bind:value={community}/></label>
      <span class="wide amber">This version sends the community in plain text.</span>
     {/if}
     <small class="row wide"><ShieldCheck size={16}/>The system keyring stores the credentials.</small>
    {/if}
   </div>
  {/if}
  {#if error}<p class="notice" role="alert">{error}</p>{/if}
  <div class="formactions">
   <button type="button" class="btn" disabled={saving} onclick={()=>dialog.close()}>Cancel</button>
   <button class={['btn',detail?'remove':'primary']} type="submit" disabled={saving}>{saving?'Saving…':detail?'Remove target':'Start monitoring'}</button>
  </div>
 </form>
</dialog>
<style>
dialog{width:min(510px,94vw);max-height:92vh}
.fields{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:15px;margin-bottom:19px}
.fields label{display:grid;grid-template-columns:minmax(0,1fr);align-content:start;gap:7px;color:var(--secondary);font-size:12px}
.fields input,.fields select{width:100%;color:var(--text);font-size:13px}
.wide{grid-column:span 2;font-size:12px}
.remove{color:white;background:#b9334a}
.remove:hover:not(:disabled){background:#a52338}
</style>
