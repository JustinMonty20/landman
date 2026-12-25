<script lang="ts" module>
export type Check = {parcel_id:string;parcel_number:string;address:string;revision:number;interval_minutes:number|null;excluded:boolean;next_due:string|null;spatialest_paused:boolean;devnet_paused:boolean;latest_status:string;latest_at:string|null};
</script>
<script lang="ts">
import type { SourceState } from './ParcelRecords.svelte';
let {check, sourceState, ondisabled, onconflict}: {check:Check;sourceState?:SourceState;ondisabled:()=>void;onconflict?:()=>void} = $props();
let busy=$state(false), error=$state('');
const intervalDays = $derived(check.interval_minutes == null ? null : check.interval_minutes / 1440);
const parcelStatus = $derived(!check.parcel_number && (sourceState === 'loading' || sourceState === 'unavailable'));
const parcelLabel = $derived(check.parcel_number ? `Parcel ${check.parcel_number}` : sourceState === 'loading' ? 'Loading parcel details…' : sourceState === 'unavailable' ? 'Parcel details unavailable' : 'Parcel number unavailable');
function date(value:string|null){return value?new Date(value).toLocaleString():'Not available'}
async function turnOff(){if(busy)return;busy=true;error='';try{
const response=await fetch(`/api/me/favorites/${check.parcel_id}/records/settings`,{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify({enabled:false,revision:check.revision})});
if(response.status===409){error='Schedule changed in another tab. Reload the schedule and try again.';onconflict?.();return}
if(!response.ok)throw Error();
ondisabled();
}catch{error='Could not turn off the schedule. Try again.'}finally{busy=false}}
</script>
<div class="schedule">
<p><strong>{#if parcelStatus}<span role="status">{parcelLabel}</span>{:else}{parcelLabel}{/if}</strong>{#if check.address} · {check.address}{/if}{#if intervalDays != null} · {intervalDays === 1 ? 'Every day' : `Every ${intervalDays} days`}{/if}</p>
{#if check.excluded}<p>Checks paused until you restore this lead.</p>{/if}
{#if check.spatialest_paused||check.devnet_paused}<p>Source paused. Resume it in Research.</p>{/if}
<p>Next check: {date(check.next_due)}. Last request: {date(check.latest_at)}{check.latest_status?` · ${check.latest_status}`:''}.</p>
<p><a href={`/?parcel=${encodeURIComponent(check.parcel_id)}&tab=research`}>Open Research</a></p>
<button class="btn preset-outlined-surface-300-700" disabled={busy} onclick={turnOff}>Turn off schedule</button>
{#if error}<p role="alert">{error}</p>{/if}
</div>
<style>
.schedule{padding:10px 12px;border:1px solid var(--border);border-radius:8px;overflow-wrap:anywhere}.schedule p{margin:8px 0}.schedule a{color:var(--color-primary-300);text-decoration:underline}.schedule button{min-height:40px}
</style>
