<script>
  let {item} = $props();
  let outbound = $derived(item.metrics?.effective_service_tier);
</script>

{#if (outbound || item.service_tier) === 'priority'}
  <span class="fast-badge" title={outbound ? 'CPA 发往上游的请求指定了 Fast' : '客户端请求了 Fast'}>Fast</span>
{/if}
