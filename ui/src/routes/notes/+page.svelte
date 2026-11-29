<script lang="ts">
import { page } from '$app/state';
import ParcelNotes from '../../lib/ParcelNotes.svelte';
import { readMapData } from '../../lib/flood';
import { noteDrafts, noteEdits, noteRetries } from '../../lib/notesState.svelte';
const parcel = $derived(page.url.searchParams.get('parcel') ?? '');
const valid = $derived(/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(parcel));
type SiteAddress = { line_1: string | null; line_2: string | null; city: string | null; state: string | null; postal_code: string | null };
type Identity = { parcel_number: string | null; address: string | null };
let siteAddress = $state<SiteAddress | null>(null);
let identity = $state<Identity | null>(null);
const fullAddress = $derived([siteAddress?.line_1 ?? identity?.address, siteAddress?.line_2, siteAddress?.city, [siteAddress?.state, siteAddress?.postal_code].filter(Boolean).join(' ')].filter(Boolean).join(', '));
let identityStatus = $state<'loading' | 'ready' | 'unavailable'>('loading');
$effect(() => {
 identity = null;
 siteAddress = null;
 identityStatus = 'loading';
 if (!valid) return;
 const controller = new AbortController();
 readMapData<{ parcel: Identity; site_address: SiteAddress }>(`/api/v1/parcels/${encodeURIComponent(parcel)}`, controller.signal)
  .then(data => {
   if (controller.signal.aborted) return;
   identity = data.parcel;
   siteAddress = data.site_address;
   identityStatus = 'ready';
  })
  .catch(() => { if (!controller.signal.aborted) identityStatus = 'unavailable'; });
 return () => controller.abort();
});
</script>
<svelte:head><title>Landman · Parcel notes</title></svelte:head>
<main class="timeline-page">
 <a class="return-link" href={valid?`/?parcel=${encodeURIComponent(parcel)}`:'/'}>← Return to parcel</a>
 {#if valid}
 <section class="parcel-identity" aria-label="Parcel identity">
  {#if identityStatus === 'loading'}<p role="status">Loading parcel details…</p>
  {:else if identityStatus === 'unavailable'}<p role="status">Parcel details unavailable.</p>
  {:else}<p>Parcel {identity?.parcel_number || 'ID not recorded'}</p><p>Site address: {fullAddress || 'Not recorded'}</p>{/if}
 </section>
 {#key parcel}<ParcelNotes {parcel} mode="timeline" drafts={noteDrafts} edits={noteEdits} retries={noteRetries}/>{/key}
 {:else}<h1>Parcel notes unavailable</h1><p>Open a parcel to view its notes.</p>{/if}
</main>
<style>
.timeline-page{max-width:840px;margin:0 auto;padding:24px 20px 72px}.return-link{display:inline-block;margin-bottom:18px;color:var(--color-primary-300)}.parcel-identity{font-size:12px;color:var(--muted);overflow-wrap:anywhere}.timeline-page :global(.notes){padding:16px 0}
</style>
