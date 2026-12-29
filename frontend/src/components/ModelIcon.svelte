<script>
  import {modelIconId} from '../lib/model-icon.js';

  let {model = '', provider = ''} = $props();
  let id = $derived(modelIconId(model, provider));
</script>

<svg class="model-icon" data-icon={id} aria-hidden="true" focusable="false"><use href={`#model-icon-${id}`} /></svg>
