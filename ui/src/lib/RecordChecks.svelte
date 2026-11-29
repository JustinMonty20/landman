<script lang="ts">
import { onMount } from 'svelte';
import ParcelRecords from './ParcelRecords.svelte';
type Card={parcel_id:string;parcel_number:string;address:string;enabled:boolean;next_due:string|null;spatialest_paused:boolean;devnet_paused:boolean;latest_status:string;latest_at:string|null;unreviewed_changes:number};
let items=$state<Card[]>([]),next=$state(''),loading=$state(false),error=$state(''),expanded=$state('');
function date(value:string|null){return value?new Date(value).toLocaleString():'Not scheduled'}
async function load(more=false){if(loading)return;loading=true;error='';try{
const res=await fetch('/api/me/records/checks'+(more?`?after=${encodeURIComponent(next)}`:''));if(!res.ok)throw Error('Property record checks are unavailable.');
const page:{items:Card[];next:string}=await res.json();items=more?[...items,...page.items]:page.items;next=page.next;
}catch(e){error=String(e)}finally{loading=false}}
onMount(()=>{void load()});
</script>
<section aria-label="Property record checks" class="checks">
<h2>Property record checks</h2><p>Run a check now or set an optional interval for an active Union favorite. Checks stay off until enabled. They never send SMS or email. Personal follow-up tasks are separate.</p>
{#if error}<p role="alert">{error}</p>{/if}
{#if !loading && items.length===0 && !error}<p>No eligible Union County favorites yet. Favorite a parcel to manage a property record check here.</p>{/if}
<ul>{#each items as item (item.parcel_id)}<li>
<details ontoggle={(event)=>{if(event.currentTarget.open)expanded=item.parcel_id;else if(expanded===item.parcel_id)expanded=''}}>
<summary><strong>Parcel {item.parcel_number||'number unavailable'}</strong> · {item.address||'Address unavailable'} · {item.enabled?'Automatic checks on':'Automatic checks off'}{item.spatialest_paused||item.devnet_paused?' · Source paused':''}{item.latest_status?` · Latest ${item.latest_status}`:' · Not checked yet'}{item.unreviewed_changes?` · ${item.unreviewed_changes} new ${item.unreviewed_changes===1?'change':'changes'}`:''}</summary>
<p>Next check: {date(item.next_due)}. Latest request: {date(item.latest_at)}.</p>
<p><a href={`/?parcel=${encodeURIComponent(item.parcel_id)}&tab=tasks`}>Open parcel Tasks</a></p>
{#if expanded===item.parcel_id}{#if item.parcel_number}<ParcelRecords parcel={item.parcel_id} active={true} onchange={()=>load()}/>{:else}<p>A county parcel number is required before checking source records.</p>{/if}{/if}
</details></li>{/each}</ul>
{#if next}<button class="btn preset-outlined-surface-300-700" disabled={loading} onclick={()=>load(true)}>More property record checks</button>{/if}
</section>
<style>
.checks{margin:22px 0;border-top:1px solid var(--border);padding-top:14px}.checks h2{font-size:20px;font-weight:650}.checks>p{color:var(--muted);line-height:1.5}.checks ul{list-style:none;margin:12px 0;padding:0;max-width:960px}.checks li{border:1px solid var(--border);border-radius:8px;margin:8px 0;padding:8px 12px}.checks summary{cursor:pointer;min-height:42px;overflow-wrap:anywhere}.checks details>p{margin:8px 0}.checks a{color:var(--color-primary-300);text-decoration:underline}
</style>
