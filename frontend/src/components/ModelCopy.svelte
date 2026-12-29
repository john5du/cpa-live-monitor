<script>
  import {t} from '../lib/i18n.svelte.js';
  import {copyText} from '../lib/clipboard.js';
  import {showToast} from '../lib/toast.svelte.js';

  let {model} = $props();
  let copied = $state(false);
  let timer;

  async function copy(event) {
    event.stopPropagation();
    const ok = await copyText(model);
    copied = ok;
    showToast(ok ? 'modelCopied' : 'copyFailed', model);
    if (ok) {
      clearTimeout(timer);
      timer = setTimeout(() => { copied = false; }, 1200);
    }
  }
</script>

<button type="button" class={['model-copy mono', copied && 'is-copied']} title={t('copyModel')} aria-label={t('copyModelLabel', model)} onclick={copy}>{model}</button>
