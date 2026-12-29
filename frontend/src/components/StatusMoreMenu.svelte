<script>
  import {tick} from 'svelte';
  import {app, moreStatuses, setStatus} from '../lib/app.svelte.js';
  import {statusText, t} from '../lib/i18n.svelte.js';

  let open = $state(false);
  let root;
  let trigger;
  let menu = $state(null);

  let selectedStatus = $derived(moreStatuses.has(app.currentStatus) ? app.currentStatus : '');

  async function toggle() {
    open = !open;
    if (open) {
      await tick();
      const target = menu?.querySelector('[aria-checked="true"]') ?? menu?.querySelector('button');
      target?.focus();
    }
  }

  function close() {
    open = false;
    trigger.focus();
  }

  function dismiss(event) {
    if (open && !root.contains(event.target)) open = false;
  }

  function choose(status) {
    setStatus(status, true);
    close();
  }

  function onTriggerKeydown(event) {
    if (event.key === 'Escape' && open) {
      event.preventDefault();
      event.stopPropagation();
      close();
      return;
    }
    if (event.key !== 'ArrowDown' && event.key !== 'ArrowUp') return;
    event.preventDefault();
    event.stopPropagation();
    if (!open) toggle();
  }

  function navigate(event) {
    event.stopPropagation();
    if (event.key === 'Escape' || (event.key === 'Tab' && event.shiftKey)) {
      event.preventDefault();
      close();
      return;
    }
    const items = [...menu.querySelectorAll('button')];
    const index = items.indexOf(event.target);
    let next;
    switch (event.key) {
      case 'ArrowDown': next = index < 0 ? 0 : (index + 1) % items.length; break;
      case 'ArrowUp': next = index < 0 ? items.length - 1 : (index + items.length - 1) % items.length; break;
      case 'Home': next = 0; break;
      case 'End': next = items.length - 1; break;
      default: return;
    }
    event.preventDefault();
    items[next].focus();
  }
</script>

<svelte:window onpointerdown={dismiss} onfocusin={dismiss} />

<div class={['select-wrap status-more-wrap', selectedStatus !== '' && 'is-active', open && 'is-open']} bind:this={root}>
  <button
    id="status-more"
    type="button"
    aria-label={t('moreStatuses')}
    aria-haspopup="menu"
    aria-expanded={open}
    aria-controls="status-more-menu"
    bind:this={trigger}
    onclick={toggle}
    onkeydown={onTriggerKeydown}
  >
    <span class="status-more-label">{selectedStatus ? statusText(selectedStatus) : t('more')}</span>
    <svg class="select-arrow" aria-hidden="true"><use href="#chevron-down" /></svg>
  </button>
  {#if open}
    <div id="status-more-menu" class="status-more-options" role="menu" tabindex="-1" aria-label={t('moreStatuses')} bind:this={menu} onkeydown={navigate}>
      {#each moreStatuses as status}
        <button type="button" role="menuitemradio" data-status={status} aria-checked={String(app.currentStatus === status)} tabindex="-1" onclick={() => choose(status)}>
          {statusText(status)}
          {#if app.currentStatus === status}<svg viewBox="0 0 16 16" aria-hidden="true"><path d="m3 8 3 3 7-7" /></svg>{/if}
        </button>
      {/each}
    </div>
  {/if}
</div>
