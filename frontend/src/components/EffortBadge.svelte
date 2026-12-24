<script>
  let {level} = $props();
  let tone = $derived(level === 'xhigh' || level === 'max' ? ' effort-max' : level === 'high' || level === 'medium' ? ' effort-high' : '');
</script>

{#if level}<span class={`effort${tone}`} title={`思考强度: ${level}`}>{level}</span>{/if}
