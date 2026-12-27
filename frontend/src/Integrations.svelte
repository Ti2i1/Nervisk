<script lang="ts">
 import { onMount } from 'svelte'
 import { Cable, Cpu, KeyRound, RefreshCw, Send, ShieldCheck } from '@lucide/svelte'
 import { api } from './api'
 import type { IntegrationInfo, Mode } from './types'
 import { errorText, stamp } from './format'

 let { mode, devices }: { mode: Mode; devices: () => void } = $props()
 let info = $state.raw<IntegrationInfo>()
 let error = $state(''), answer = $state(''), loading = $state(false), sending = $state(false)
 let consumed = $state(false)
 const sample = JSON.stringify({ temperatureC: 22.6, humidityPct: 47, rssiDbm: -56 }, null, 2)

 // Keep the reviewed payload stable while the rest of the console refreshes.
 onMount(() => { void preview() })
 async function preview() {
  if (loading || sending) return
  loading = true
  error = answer = ''
  info = undefined
  try {
   info = await api.integrations(mode)
   consumed = false
  } catch (e) { error = errorText(e) }
  finally { loading = false }
 }
 async function analyze() {
  if (!info?.preview || sending || consumed) return
  sending = consumed = true
  error = ''
  try { answer = await api.analyze(info.preview) }
  catch (e) { error = errorText(e) }
  finally { sending = false }
 }
</script>

{#if loading}<div class="empty">Preparing status preview…</div>{/if}
{#if error}
 <div class="notice row" role="alert">{error}
  <button class="btn" onclick={preview}>Refresh preview</button>
 </div>
{/if}
{#if info}
 <div class="integrations">
  <section class="panel">
   <div class="panelhead">
    <h2 class="row"><Cable size={17}/>Device API</h2>
    <span class={['badge',info.api?'up':'disabled']}><i class="dot"></i>{info.api?'Enabled':'Off'}</span>
   </div>
   <div class="body">
    <p>Connect an ESP32 or another client to the live network. The device API stays separate from the management console.</p>
    <div class="route"><b class="cyan">GET</b><code>/api/v1/status</code></div>
    <p>Read device counts, open alarms and connection checks.</p>
    <div class="route"><b class="green">POST</b><code>/api/v1/telemetry</code></div>
    <p>Send readings every 30 seconds. The response includes the live status.</p>
    <pre>{sample}</pre>
    <div class="row hint"><KeyRound size={16}/>One bearer key per sender. Use HTTPS on your LAN.</div>
    {#if info.api}
     <p>Configured senders · {info.senders}</p>
     {#if info.senders}<button class="btn" onclick={devices}>View live devices</button>{/if}
    {:else}
     <details>
      <summary>Enable the device API</summary>
      <p>Generate a key with <code>steadynetd -generate-key</code>. Set it in <code>STEADYNET_DEVICE_ROOM1_KEY</code> and start SteadyNet with these options for a local test.</p>
      <pre>-api 127.0.0.1:9740 -api-devices room1</pre>
      <p>For a LAN address, also set <code>-api-cert</code> and <code>-api-key-file</code>. See docs/INTEGRATIONS.md for key generation and setup.</p>
     </details>
    {/if}
   </div>
  </section>
  <section class="panel">
   <div class="panelhead">
    <h2 class="row"><Cpu size={17}/>AI analysis</h2>
    <span class={['badge',info.provider?'up':'disabled']}><i class="dot"></i>{info.provider?'Configured':'Off'}</span>
   </div>
   <div class="body">
    {#if info.provider}
     <p>Send this snapshot to <strong>{info.provider}</strong> using <strong>{info.model}</strong>. The provider may charge for this request. Previews expire after five minutes.</p>
    {:else}
     <p>Use an external provider that supports the OpenAI Chat Completions format. SteadyNet sends a snapshot to the provider only when you request an analysis.</p>
     <details>
      <summary>Configure a provider</summary>
      <p>Set these environment variables on the computer running SteadyNet and restart it.</p>
      <dl>
       <dt>STEADYNET_AI_URL</dt><dd>Full HTTPS chat completions endpoint</dd>
       <dt>STEADYNET_AI_MODEL</dt><dd>Model ID from the provider</dd>
       <dt>STEADYNET_AI_KEY</dt><dd>Private provider API key</dd>
      </dl>
     </details>
    {/if}
    <div class="row preview">
     <strong>{mode==='demo'?'Demo':'Live'} snapshot · {stamp(info.summary.time)}</strong>
     <button class="btn" onclick={preview} disabled={sending}><RefreshCw size={14}/>Refresh preview</button>
    </div>
    <pre>{JSON.stringify(info.summary,null,2)}</pre>
    <div class="row hint"><ShieldCheck size={17}/>Only the fields above and a fixed instruction are sent. No names, addresses, raw sensor values or logs.</div>
    {#if info.provider}
     <button class="btn primary" onclick={analyze} disabled={api.readOnly()||consumed}><Send size={14}/>{sending?'Analyzing…':'Send for analysis'}</button>
    {/if}
    {#if answer}
     <div class="result" role="status">
      <strong>AI response</strong>
      <p>{answer}</p>
      <small>Verify this advice against your measurements. No changes were made.</small>
     </div>
    {/if}
   </div>
  </section>
 </div>
{/if}
<style>
 .integrations{display:grid;grid-template-columns:1fr 1.15fr;align-items:start;gap:var(--gap)}
 .body{display:grid;gap:13px;padding:15px;grid-template-columns:minmax(0,1fr);line-height:1.55;color:var(--secondary);overflow-wrap:anywhere}
 h2 :global(svg),.hint :global(svg){color:var(--cyan)}
 .route{display:flex;gap:10px;align-items:center;margin-bottom:-9px;color:var(--text)}
 .route b{min-width:42px}
 pre,code,dt{font:12px/1.5 var(--mono);color:var(--text)}
 pre{white-space:pre-wrap;padding:10px 12px;border:1px solid var(--border);border-radius:var(--control);background:var(--well);margin:0}
 .hint{font-size:12px;color:var(--muted);align-items:flex-start}
 .preview{justify-content:space-between;flex-wrap:wrap}
 .btn{justify-self:start}
 summary{cursor:pointer;color:var(--cyan);font-weight:600}
 details p,dl,.result p{margin:9px 0}
 dd{margin:0 0 6px}
 .result{border-top:1px solid var(--border);padding-top:12px}
 .result p{white-space:pre-wrap;color:var(--text)}
 @media(max-width:1020px){.integrations{grid-template-columns:minmax(0,1fr)}}
</style>
