<script>
  import {statusText, t} from '../lib/i18n.svelte.js';

  let {item, codePrefix = ''} = $props();
  let status = $derived(item.status || 'unknown');
</script>

<span class={`status-pill ${status}`}><svg class="status-icon" viewBox="0 0 12 12" aria-hidden="true">{#if status === 'succeeded'}<path d="M2.2 6.2 4.8 8.8 9.8 3.2" />{:else if status === 'failed'}<path d="M3 3l6 6M9 3 3 9" />{:else if status === 'rejected'}<circle cx="6" cy="6" r="4" /><path d="M3.2 8.8 8.8 3.2" />{:else if status === 'active'}<rect x="3" y="3" width="6" height="6" transform="rotate(45 6 6)" />{:else}<path d="M3 6h6" />{/if}</svg><span class="status-main">{statusText(status)}</span>{#if item.stream}<span class="status-stream">{t('stream')}</span>{/if}{#if item.code != null}<span class="status-code">{codePrefix}{item.code}</span>{/if}</span>
