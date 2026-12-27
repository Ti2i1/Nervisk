export type Mode='live'|'demo'
export interface IntegrationInfo {
 api: boolean
 senders: number
 provider: string
 model: string
 preview: string
 summary: {mode:Mode;time:number;[key:string]:number|string}
}
export type Page='integrations'|'watch'|'neighbors'|'events'|'flows'|'health'|'overview'|'devices'|'traffic'|'map'|'alarms'|'audit'|'settings'
export type Status='up'|'warning'|'down'|'unknown'|'disabled'
export interface Point{ time:number;rx:number;tx:number;valid:boolean;aggregated?:boolean }
export interface Port extends Point{fcsErrors?:number;
 id:string;name:string;alias:string;speed:number;mtu:number;mac:string;duplex:string;
 status:Status;errors:number;discards:number;threshold:number
}
export interface Device{sensors?:Sensor[];maintenance:boolean;
 failure?:string;lastAttempt?:number;nextPoll?:number;
 id:string;name:string;site:string;kind:string;address:string;vendor:string;model:string;
 status:Status;source:string;interval:number;lastSeen:number;uptime:number;latency:number|null;
 details:{label:string;value:string}[];ports:Port[];message?:string
}
export interface Link{name?:string;address?:string;local?:string;remote?:string;conflict?:boolean;from:string;to:string;port:string;source:string}
export interface Alarm{
 id:number;device:string;port:string;rule:string;severity:'critical'|'warning';message:string;
 opened:number;acked:number;closed:number
}
export interface Snapshot{watch:WatchState;neighbors?:Link[];windows:Maintenance[];mode:Mode;time:number;interval:number;devices:Device[];links:Link[];alarms:Alarm[]}

export interface WatchConfig {
 network: string
 interval: number
 internet: boolean
}
export interface LAN {
 id: string
 name: string
 prefix: string
 address: string
 gateway: string
}
export interface Peer {
 network: string
 address: string
 mac: string
 status: Status | 'cached'
 lastSeen: number
 latency: number
 misses: number
}
export interface Check {
 status: Status
 detail: string
 time: number
 latency: number
}
export interface WatchState {
 config: WatchConfig
 networks: LAN[]
 peers: Peer[]
 gateway: Check
 dns: Check
 internet: Check
 history: Check[]
 checking: boolean
 scanning: boolean
 done: number
 total: number
 lastScan: number
 nextScan: number
 nextTest: number
 notice: string
}
export interface Series{source:"simulated"|"live";start:number;end:number;step:number;points:Point[]}
export interface Audit{time:number;action:string;subject:string;value:number}
export type PortRow={device:Device;port:Port}
export interface Enrollment{
 target:{name:string;site:string;host:string;protocol:string;port:number;interval:number;parent:string;path?:string;user?:string;version?:string}
 secret:{community?:string;auth?:string;privacy?:string}
}
export interface Maintenance {device:string;start:number;end:number}
export interface Health {up:number;down:number;unknown:number;maintenance:number;timed:number;milliseconds:number;sent:number;received:number}
export interface Report {start:number;end:number;step:number;devices:Record<string,Health[]>}

export interface Volume {bytes:number; packets:number; records:number; sampled:boolean; overflow:boolean}
export interface FlowRow extends Volume {name:string}
export interface FlowReport {
 enabled:boolean
 bind:string
 exporters:string[]
 dropped:number
 discarded:number
 start:number
 end:number
 total:Volume
 series:(Volume & {time:number})[]
 sources:FlowRow[]
 destinations:FlowRow[]
 protocols:FlowRow[]
 ports:FlowRow[]
 formats:FlowRow[]
}

export interface Receiver{address:string;active:boolean;rejected:number}
export interface NetworkEvent{id:number;time:number;source:string;kind:'syslog'|'trap';severity:number;topic:string;message:string;count:number;device?:string}
export interface Journal{syslog:Receiver;traps:Receiver;items:NetworkEvent[];more:boolean}

export interface Sensor {
 id:string;name:string;category:string;source:string
 unit?:string;value:number|null;capacity?:number;status:Status;note?:string
}
export interface TrendPoint{time:number;low:number;high:number;mean:number;samples:number}
export interface Trend{start:number;end:number;step:number;points:TrendPoint[]}

export interface ServiceHealth {
 status:'ok'|'degraded'
 uptimeSeconds:number
 internalErrors:number
 heapBytes:number
 polling:{workers:number;busy:number;queued:number;targets:number;limit:number;committed:number;writeErrors:number}
 budget:{rawDays:number;archiveDays:number;flowHours:number;alarmDays:number;cacheMiB:number}
 space:{known:boolean;freeBytes:number;low:boolean}
 flowArchiveAvailable:boolean
 unsavedFlowMinutes:number
}
