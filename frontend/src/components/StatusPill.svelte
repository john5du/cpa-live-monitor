<script>
  import {statuses} from '../lib/format.js';

  let {item, codePrefix = ''} = $props();
  let status = $derived(item.status || 'unknown');
</script>

<span class={`status-pill ${status}`}><span class="status-main">{statuses[status] || '未知'}{item.stream ? ' · 流式' : ''}</span>{#if item.code != null}<span class="status-code">{codePrefix}{item.code}</span>{/if}</span>
