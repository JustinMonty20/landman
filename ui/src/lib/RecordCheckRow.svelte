<script lang="ts" module>
export type Check = {parcel_id:string;parcel_number:string;address:string;revision:number;interval_minutes:number|null;excluded:boolean;next_due:string|null;spatialest_paused:boolean;devnet_paused:boolean;latest_status:string;latest_at:string|null};
</script>
<script lang="ts">
let {check, ondisabled, onconflict}: {check:Check;ondisabled:()=>void;onconflict?:()=>void} = $props();
let busy=$state(false), error=$state('');
function date(value:string|null){return value?new Date(value).toLocaleString():'Not available'}
async function turnOff(){if(busy)return;busy=true;error='';try{
const response=await fetch(`/api/me/favorites/${check.parcel_id}/records/settings`,{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify({enabled:false,revision:check.revision})});
if(response.status===409){error='Schedule changed in another tab. Reload the schedule and try again.';onconflict?.();return}
if(!response.ok)throw Error();
ondisabled();
}catch{error='Could not turn off the schedule. Try again.'}finally{busy=false}}
</script>
<div class="schedule">
<p><strong>Parcel {check.parcel_number||'number unavailable'}</strong>{#if check.address} · {check.address}{/if} · Every {check.interval_minutes?check.interval_minutes/1440:'?'} days</p>
{#if check.excluded}<p>Favorite excluded; scheduled checks wait until restored.</p>{/if}
{#if check.spatialest_paused||check.devnet_paused}<p>Source paused; resume from Research.</p>{/if}
<p>Next check: {date(check.next_due)}. Last request: {date(check.latest_at)}{check.latest_status?` · ${check.latest_status}`:''}.</p>
<p><a href={`/?parcel=${encodeURIComponent(check.parcel_id)}&tab=research`}>Open parcel Research</a> to view saved observations, update the interval, resume sources or run a check now.</p>
<button class="btn preset-outlined-surface-300-700" disabled={busy} onclick={turnOff}>Turn off schedule</button>
{#if error}<p role="alert">{error}</p>{/if}
</div>
<style>
.schedule{padding:10px 12px;border:1px solid var(--border);border-radius:8px;overflow-wrap:anywhere}.schedule p{margin:8px 0}.schedule a{color:var(--color-primary-300);text-decoration:underline}.schedule button{min-height:40px}
</style>
