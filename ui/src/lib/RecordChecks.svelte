<script lang="ts">
import { onMount } from 'svelte';
import RecordCheckRow, {type Check} from './RecordCheckRow.svelte';
type Card=Check & {enabled:boolean;unreviewed_changes:number};
let items=$state<Card[]>([]),next=$state(''),loading=$state(false),error=$state('');
async function load(more=false){if(loading)return;loading=true;error='';try{
const res=await fetch('/api/me/records/checks'+(more?`?after=${encodeURIComponent(next)}`:''));if(!res.ok)throw Error();
const page:{items:Card[];next:string}=await res.json();items=more?[...items,...page.items]:page.items;next=page.next;
}catch{error='Scheduled property record checks are unavailable.'}finally{loading=false}}
onMount(()=>{void load()});
</script>
<section aria-label="Property record checks" class="checks">
<h2>Scheduled property record checks</h2><p>Only enabled schedules appear here. Fetch records and manage optional checks beside the source links in a favorite parcel’s Research tab. Personal follow-ups are separate.</p>
{#if error}<p role="alert">{error}</p>{/if}
<button class="btn preset-outlined-surface-300-700" disabled={loading} onclick={()=>load()}>Reload scheduled checks</button>
{#if !loading && items.length===0 && !error}<p>No scheduled property checks. Open a favorite parcel’s Research tab to set an optional interval.</p>{/if}
<ul>{#each items as item (item.parcel_id)}<li><RecordCheckRow check={item} ondisabled={()=>items=items.filter(card=>card.parcel_id!==item.parcel_id)} /></li>{/each}</ul>
{#if next}<button class="btn preset-outlined-surface-300-700" disabled={loading} onclick={()=>load(true)}>More property record checks</button>{/if}
</section>
<style>
.checks{margin:22px 0;border-top:1px solid var(--border);padding-top:14px}.checks h2{font-size:20px;font-weight:650}.checks>p{color:var(--muted);line-height:1.5}.checks ul{list-style:none;margin:12px 0;padding:0;max-width:960px}.checks li{list-style:none;margin:8px 0}.checks button{min-height:40px}
</style>
