<script lang="ts">
 import {Network,Server,Wifi,BrickWall,Router,Globe,Box} from '@lucide/svelte'
 let {kind,size=18}:{kind:string;size?:number}=$props()
 const icons:Record<string,typeof Server>={switch:Network,server:Server,ap:Wifi,firewall:BrickWall,router:Router,service:Globe}
 let Type=$derived(icons[kind]??Box)
</script>
<Type {size} strokeWidth={1.8} />
