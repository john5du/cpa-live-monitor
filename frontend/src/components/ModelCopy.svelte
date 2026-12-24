<script>
  import {copyText} from '../lib/clipboard.js';
  import {showToast} from '../lib/toast.svelte.js';

  let {model} = $props();
  let copied = $state(false);
  let timer;

  async function copy(event) {
    event.stopPropagation();
    const ok = await copyText(model);
    copied = ok;
    showToast(ok ? `已复制模型名：${model}` : '复制失败，请手动选择模型名');
    if (ok) {
      clearTimeout(timer);
      timer = setTimeout(() => { copied = false; }, 1200);
    }
  }
</script>

<button type="button" class={['model-copy mono', copied && 'is-copied']} title="点击复制模型名" aria-label={`复制模型名 ${model}`} onclick={copy}>{model}</button>
