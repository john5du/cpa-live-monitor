<script>
  import {t} from '../lib/i18n.svelte.js';

  let {item} = $props();
  let outbound = $derived(item.metrics?.effective_service_tier);
</script>

{#if (outbound || item.service_tier) === 'priority'}
  <span class="fast-badge" title={t(outbound ? 'fastUpstream' : 'fastClient')}>Fast</span>
{/if}
