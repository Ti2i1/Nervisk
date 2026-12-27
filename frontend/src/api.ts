import type { IntegrationInfo, Trend, Journal, FlowReport, Snapshot,Mode,Audit,Series,Enrollment,Report,Maintenance,WatchConfig } from './types'

interface Bridge{
 Integrations:(mode:Mode)=>Promise<IntegrationInfo>
 Analyze:(preview:string)=>Promise<string>
 ConfigureWatch:(mode:Mode,config:WatchConfig)=>Promise<void>
 CheckNow:(mode:Mode)=>Promise<void>
 Trend:(mode:Mode,device:string,metric:string,hours:number)=>Promise<Trend>
 Journal:(mode:Mode,kind:string,severity:number,search:string)=>Promise<Journal>
 Flows:(mode:Mode,minutes:number,exporter:string)=>Promise<FlowReport>
 Report:(mode:Mode,hours:number)=>Promise<Report>
 SetWindow:(mode:Mode,window:Maintenance)=>Promise<void>
 AddTarget:(input:Enrollment)=>Promise<string>
 RemoveTarget:(id:string)=>Promise<void>
 State:(mode:Mode)=>Promise<Snapshot>
 History:(mode:Mode,port:string,start:number,end:number,buckets:number)=>Promise<Series>
 Audit:(mode:Mode)=>Promise<Audit[]>
 Ack:(mode:Mode,id:number)=>Promise<void>
 SetLimit:(mode:Mode,port:string,value:number)=>Promise<void>
 SaveCSV:(content:string)=>Promise<boolean>
}
declare global { interface Window {go?:{main?:{Bridge:Bridge}}} }
const bridge=()=>window.go?.main?.Bridge
const fragment=new URLSearchParams(location.hash.slice(1))
if(fragment.has('token')){
 sessionStorage.setItem('sn.key',fragment.get('token')!)
 history.replaceState(null,'',location.pathname)
}
async function request<T>(route:string,parameters:Record<string,unknown>,post=false):Promise<T>{
 const headers:Record<string,string>={Authorization:'Bearer '+(sessionStorage.getItem('sn.key')??'')}
 const init:RequestInit={headers,method:post?'POST':'GET',signal:AbortSignal.timeout(route==='analyze'?40000:15000)}
 if(post){init.body=JSON.stringify(parameters);headers['Content-Type']='application/json'}
 else route+='?'+new URLSearchParams(Object.entries(parameters).map(([k,v])=>[k,String(v)]))
 const response=await fetch('/api/v1/'+route,init)
 if(response.status===401)throw new Error('Open the full link printed by the SteadyNet service.')
 if(!response.ok)throw new Error((await response.json().catch(()=>({}))).error||'The local service is not responding.')
 return response.json()
}
export const api={
 integrations:(mode:Mode)=>bridge()?.Integrations(mode)??request<IntegrationInfo>('integrations',{mode}),
 analyze:(preview:string)=>bridge()?.Analyze(preview)??request<string>('analyze',{preview},true),
 configureWatch:(mode:Mode,config:WatchConfig)=>bridge()?.ConfigureWatch(mode,config)??request<void>('watch',{mode,config},true),
 checkNow:(mode:Mode)=>bridge()?.CheckNow(mode)??request<void>('watch/check',{mode},true),
 trend:(mode:Mode,device:string,metric:string,hours:number)=>bridge()?.Trend(mode,device,metric,hours)??request<Trend>('trend',{mode,device,metric,hours}),
 journal:(mode:Mode,kind:string,severity:number,search:string)=>bridge()?.Journal(mode,kind,severity,search)??request<Journal>('events',{mode,kind,severity,search}),
 flows:(mode:Mode,minutes:number,exporter:string)=>bridge()?.Flows(mode,minutes,exporter)??request<FlowReport>('flows',{mode,minutes,exporter}),
 report:(mode:Mode,hours:number)=>bridge()?.Report(mode,hours)??request<Report>('report',{mode,hours}),
 window:(mode:Mode,window:Maintenance)=>bridge()?.SetWindow(mode,window)??request<void>('maintenance',{mode,window},true),
 addTarget:(input:Enrollment)=>bridge()?.AddTarget(input)??request<string>('targets',{...input},true),
 removeTarget:(id:string)=>bridge()?.RemoveTarget(id)??request<void>('remove',{id},true),
 state:(mode:Mode)=>bridge()?.State(mode)??request<Snapshot>('state',{mode}),
 audit:(mode:Mode)=>bridge()?.Audit(mode)??request<Audit[]>('audit',{mode}),
 history:(mode:Mode,port:string,start:number,end:number,buckets=420)=>bridge()?.History(mode,port,start,end,buckets)??request<Series>('history',{mode,port,start,end,buckets}),
 ack:(mode:Mode,id:number)=>bridge()?.Ack(mode,id)??request<void>('ack',{mode,id},true),
 limit:(mode:Mode,port:string,value:number)=>bridge()?.SetLimit(mode,port,value)??request<void>('threshold',{mode,port,value},true),
 native:()=>!!bridge(),
 async export(mode:Mode,port:string,start:number,end:number){
  const series=await api.history(mode,port,start,end,10000)
  const data=['source,port,timestamp_utc,rx_bit_s,tx_bit_s',...series.points.map(p=>[mode,'"'+port.replaceAll('"','""')+'"',new Date(p.time*1000).toISOString(),p.valid?Math.round(p.rx):'',p.valid?Math.round(p.tx):''].join(','))].join('\r\n')+'\r\n'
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
