<script lang="ts">
import { page } from '$app/state';
import OwnerDetails from '../../../lib/OwnerDetails.svelte';
const parcel=$derived(page.url.searchParams.get('parcel') ?? '');
const valid=$derived(/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(parcel));
</script>
{#if valid}
 {#key parcel}<OwnerDetails {parcel}/>{/key}
{:else}
 <main class="invalid"><a href="/leads">← Back to Leads</a><h1>Owner details unavailable</h1><p>Open a saved parcel from Leads to view owner details.</p></main>
{/if}
<style>.invalid{max-width:900px;margin:0 auto;padding:24px 20px;color:#f1f3f5}.invalid a{color:#85c5ff;text-decoration:underline}.invalid :global(:focus-visible){outline:2px solid #70b9ff;outline-offset:2px}</style>
