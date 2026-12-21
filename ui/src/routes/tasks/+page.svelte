<script lang="ts">
import ParcelTasks from '../../lib/ParcelTasks.svelte';
import RecordChecks from '../../lib/RecordChecks.svelte';
import '../../style.css';
</script>
<svelte:head><title>Tasks | Landman</title></svelte:head>
<main class="task-page"><h1>Tasks</h1><ParcelTasks /><RecordChecks /></main>
<style>
.task-page{min-height:100dvh;padding:24px clamp(20px,4vw,64px) 48px;background:var(--color-surface-950);color:var(--color-surface-50)}
.task-page h1{font-size:clamp(28px,3vw,38px);font-weight:720}
@media(max-width:800px){.task-page{padding:64px 16px 24px}}
</style>
