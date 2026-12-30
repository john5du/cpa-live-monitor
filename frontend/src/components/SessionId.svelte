<script>
  let {value, title} = $props();
</script>

<!-- 空间不足时只省略中间部分，保留前缀和末六位以区分相似 ID。 -->
<span class="session-id mono" title={title ?? value}><span>{value.slice(0, -6)}</span>{value.slice(-6)}</span>
