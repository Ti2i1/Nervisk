import type {Port,Status} from './types'
export const units=['bit/s','kbit/s','Mbit/s','Gbit/s','Tbit/s']
export function unit(value:number){return Math.max(0,Math.min(units.length-1,Math.floor(Math.log10(Math.max(value,1))/3)))}
export function num(value:number,digits=1){return value.toFixed(digits).replace('.',',')}
export function scaled(value:number,digits=2){return num(value/1000**unit(value),digits)}
export function rate(value:number,digits=1){return scaled(value,digits)+' '+units[unit(value)]}
export function usage(p:Port){return p.valid&&p.speed>0?Math.max(p.rx,p.tx)*100/p.speed:null}
export function percentage(value:number|null){return value===null?'–':num(value,value>0&&value<10?1:0)+' %'}
export function uptime(seconds:number){
 if(!seconds)return '–'
 const d=Math.floor(seconds/86400),h=Math.floor(seconds%86400/3600),m=Math.floor(seconds%3600/60)
 return d>0?d+' T '+h+' Std.':h>0?h+' Std. '+m+' Min.':m+' Min.'
}
const timeF=new Intl.DateTimeFormat('de-DE',{hour:'2-digit',minute:'2-digit',second:'2-digit'})
const minuteF=new Intl.DateTimeFormat('de-DE',{hour:'2-digit',minute:'2-digit'})
const dateF=new Intl.DateTimeFormat('de-DE',{day:'2-digit',month:'2-digit'})
export const clock=(ts:number,seconds=true)=>(seconds?timeF:minuteF).format(ts*1000)
export const date=(ts:number)=>dateF.format(ts*1000)
export const stamp=(ts:number)=>ts?date(ts)+' '+clock(ts):'–'
export const kind:Record<string,string>={switch:'Switch',firewall:'Firewall',ap:'Access Point',router:'Router',server:'Server',service:'Dienst',unknown:'Netzwerkgerät'}
export const status:Record<Status,string>={up:'Online',warning:'Warnung',down:'Offline',disabled:'Deaktiviert',unknown:'Unbekannt'}
export const errorText=(e:unknown)=>e instanceof Error?e.message:String(e)
export function shortName(name:string){return name.replace(/^TenGigabitEthernet/i,'Te').replace(/^GigabitEthernet/i,'Gi').replace(/^FastEthernet/i,'Fa')}
