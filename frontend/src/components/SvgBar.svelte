<script>
  let {segments, total, css = 'ratio-bar', viewWidth = 100, viewHeight = 6} = $props();
  let rects = $derived.by(() => {
    const out = [];
    if (!(total > 0)) return out;
    let x = 0;
    for (const seg of segments) {
      if (!seg || !(seg.value > 0)) continue;
      const w = Math.min(viewWidth - x, (seg.value / total) * viewWidth);
      if (w <= 0) continue;
      out.push({x: x.toFixed(2), width: w.toFixed(2), cls: seg.cls});
      x += w;
    }
    return out;
  });
</script>

<svg viewBox={`0 0 ${viewWidth} ${viewHeight}`} preserveAspectRatio="none" class={css} aria-hidden="true">
  <rect x="0" y="0" width={viewWidth} height={viewHeight} rx={viewHeight / 2} class="bar-track" />
  {#each rects as rect}
    <rect x={rect.x} y="0" width={rect.width} height={viewHeight} class={rect.cls} />
  {/each}
</svg>
