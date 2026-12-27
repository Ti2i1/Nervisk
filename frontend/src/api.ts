import type { IntegrationInfo, Trend, Journal, FlowReport, Snapshot,Mode,Audit,Series,Enrollment,Report,Maintenance,WatchConfig,ServiceHealth } from './types'

interface Bridge {
 Request:(method:string,route:string,body:string)=>Promise<string>
 SaveCSV:(content:string)=>Promise<boolean>
}
declare global { interface Window {go?:{main?:{Bridge:Bridge}}} }
const bridge=()=>window.go?.main?.Bridge
const signIn='Open a new console with steadyctl open.'
const denied='Read-only session. Run steadyctl open --operator to make changes.'
const readOnly=()=>!bridge() && sessionStorage.getItem('sn.role')==='reader'

async function exchange():Promise<void>{
 if(bridge())return
 const ticket=new URLSearchParams(location.hash.slice(1)).get('ticket')
 if(location.hash)history.replaceState(null,'',location.pathname)
 if(!ticket)return
 sessionStorage.removeItem('sn.key')
 sessionStorage.removeItem('sn.role')
 const response=await fetch('/api/v1/session',{
  method:'POST',headers:{'Content-Type':'application/json'},redirect:'error',
  body:JSON.stringify({ticket}),signal:AbortSignal.timeout(10000)
 })
 if(!response.ok)throw new Error(signIn)
 const session:{token:string;readOnly:boolean}=await response.json()
 sessionStorage.setItem('sn.key',session.token)
 sessionStorage.setItem('sn.role',session.readOnly?'reader':'operator')
}

// Consume the launch fragment once, before parallel widgets request data.
const ready=exchange().then(()=>true,()=>false)
async function request<T>(route:string,parameters:Record<string,unknown>,post=false):Promise<T>{
 const method=post?'POST':'GET'
 const body=post?JSON.stringify(parameters):''
 if(!post)route+='?'+new URLSearchParams(Object.entries(parameters).map(([k,v])=>[k,String(v)]))
 const native=bridge()
 if(native)return JSON.parse(await native.Request(method,route,body)) as T
 if(!await ready)throw new Error(signIn)
 const key=sessionStorage.getItem('sn.key')
 if(!key)throw new Error(signIn)
 if(post && readOnly())throw new Error(denied)
 const headers:Record<string,string>={Authorization:'Bearer '+key}
 const init:RequestInit={headers,method,redirect:'error',signal:AbortSignal.timeout(route==='analyze'?40000:15000)}
 if(post){init.body=body;headers['Content-Type']='application/json'}
 const response=await fetch('/api/v1/'+route,init)
 if(response.status===401)throw new Error(signIn)
 if(response.status===403)throw new Error(denied)
 if(response.status===429)throw new Error('The local service is busy. Please retry shortly.')
 if(!response.ok)throw new Error((await response.json().catch(()=>({}))).error||'The local service is not responding.')
 return response.json()
}

export const api={
 readOnly,
 health:()=>request<ServiceHealth>('health',{}),
 integrations:(mode:Mode)=>request<IntegrationInfo>('integrations',{mode}),
 analyze:(preview:string)=>request<string>('analyze',{preview},true),
 configureWatch:(mode:Mode,config:WatchConfig)=>request<void>('watch',{mode,config},true),
 checkNow:(mode:Mode)=>request<void>('watch/check',{mode},true),
 trend:(mode:Mode,device:string,metric:string,hours:number)=>request<Trend>('trend',{mode,device,metric,hours}),
 journal:(mode:Mode,kind:string,severity:number,search:string)=>request<Journal>('events',{mode,kind,severity,search}),
 flows:(mode:Mode,minutes:number,exporter:string)=>request<FlowReport>('flows',{mode,minutes,exporter}),
 report:(mode:Mode,hours:number)=>request<Report>('report',{mode,hours}),
 window:(mode:Mode,window:Maintenance)=>request<void>('maintenance',{mode,window},true),
 addTarget:(input:Enrollment)=>request<string>('targets',{...input},true),
 removeTarget:(id:string)=>request<void>('remove',{id},true),
 state:(mode:Mode)=>request<Snapshot>('state',{mode}),
 audit:(mode:Mode)=>request<Audit[]>('audit',{mode}),
 history:(mode:Mode,port:string,start:number,end:number,buckets=420)=>request<Series>('history',{mode,port,start,end,buckets}),
 ack:(mode:Mode,id:number)=>request<void>('ack',{mode,id},true),
 limit:(mode:Mode,port:string,value:number)=>request<void>('threshold',{mode,port,value},true),
 native:()=>!!bridge(),
 async export(mode:Mode,port:string,start:number,end:number){
  const series=await api.history(mode,port,start,end,10000)
  const data=['source,port,timestamp_utc,rx_bit_s,tx_bit_s',...series.points.map(p=>[p.aggregated?'live-hourly':mode,'"'+port.replaceAll('"','""')+'"',new Date(p.time*1000).toISOString(),p.valid?Math.round(p.rx):'',p.valid?Math.round(p.tx):''].join(','))].join('\r\n')+'\r\n'
  return api.save(data,'Traffic-'+mode+'-'+new Date(end*1000).toISOString().slice(0,10))
 },
 async save(data:string,filename:string){
  const native=bridge()
  if(native)return native.SaveCSV(data)
  const a=document.createElement('a')
  a.href=URL.createObjectURL(new Blob([data],{type:'text/csv;charset=utf-8'}))
  a.download='SteadyNet-'+filename+'.csv'
  a.click();setTimeout(()=>URL.revokeObjectURL(a.href),1000)
  return true
 }
}
