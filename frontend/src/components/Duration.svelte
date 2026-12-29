<script>
  import {duration} from '../lib/i18n.svelte.js';
  import {clock} from '../lib/clock.svelte.js';

  let {active = false, startedMs, durationMs} = $props();
  let text = $derived(active ? duration(Math.max(0, clock.now - startedMs)) : duration(durationMs));
</script>

{text}
