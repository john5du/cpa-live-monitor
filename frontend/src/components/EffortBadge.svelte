<script>
  import {t} from '../lib/i18n.svelte.js';

  let {level} = $props();
  let tone = $derived(level === 'xhigh' || level === 'max' ? ' effort-max' : level === 'high' || level === 'medium' ? ' effort-high' : '');
</script>

{#if level}<span class={`effort${tone}`} title={t('effortHint', level)}>{level}</span>{/if}
