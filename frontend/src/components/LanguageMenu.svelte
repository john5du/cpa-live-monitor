<script>
  import {tick} from 'svelte';
  import {language, setLanguage, t} from '../lib/i18n.svelte.js';
  import {languages} from '../lib/language.js';

  let open = $state(false);
  let root;
  let trigger;
  let menu = $state(null);

  async function toggle() {
    open = !open;
    if (open) {
      await tick();
      menu?.querySelector('[aria-checked="true"]')?.focus();
    }
  }

  function close() {
    open = false;
    trigger.focus();
  }

  function dismiss(event) {
    if (open && !root.contains(event.target)) open = false;
  }

  function choose(code) {
    setLanguage(code);
    close();
  }

  function openWithArrow(event) {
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
      case 'ArrowDown': next = (index + 1) % items.length; break;
      case 'ArrowUp': next = (index + items.length - 1) % items.length; break;
      case 'Home': next = 0; break;
      case 'End': next = items.length - 1; break;
      default: return;
    }
    event.preventDefault();
    items[next].focus();
  }
</script>

<svelte:window onpointerdown={dismiss} onfocusin={dismiss} />

<div class="language-menu" bind:this={root}>
  <button id="language" class="icon-btn" type="button" bind:this={trigger} title={t('language')} aria-label={t('language')}
    aria-haspopup="menu" aria-expanded={open} onclick={toggle} onkeydown={openWithArrow}>
    <svg viewBox="0 0 24 24" aria-hidden="true">
      <circle cx="12" cy="12" r="10" /><path d="M2 12h20M12 2a16 16 0 0 1 0 20 16 16 0 0 1 0-20Z" />
    </svg>
  </button>
  {#if open}
    <div class="language-options" role="menu" tabindex="-1" aria-label={t('language')} bind:this={menu} onkeydown={navigate}>
      {#each Object.entries(languages) as [code, label]}
        <button type="button" role="menuitemradio" lang={code} aria-checked={language.code === code} tabindex="-1" onclick={() => choose(code)}>
          {label}
          {#if language.code === code}<svg viewBox="0 0 16 16" aria-hidden="true"><path d="m3 8 3 3 7-7" /></svg>{/if}
        </button>
      {/each}
      {#if language.preference}
        <button type="button" role="menuitem" tabindex="-1" onclick={() => choose('')}>{t(language.hasPanel ? 'followPanel' : 'followBrowser')}</button>
      {/if}
    </div>
  {/if}
</div>
