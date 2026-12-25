<script>
  import {emptyMark} from '../lib/format.js';

  let {label, value, mono = false, dot = ''} = $props();
  let hasValue = $derived(value != null && value !== '' && value !== emptyMark);
</script>

<div>
  <dt>{#if dot}<i class={`dot ${dot}`}></i>{/if}{label}</dt>
  <dd class={hasValue ? (mono ? 'mono' : undefined) : 'empty-val'}>{hasValue ? value : emptyMark}</dd>
</div>
