<script>
  import { tick } from 'svelte';
  import { certificateFields, certificateText, copyText, namesShown, pairs } from '@/sdk/certificate.js';
  import { pushEscape } from '@/ui/escape.js';

  // A certificate notice's View certificate in the Svelte desktop shells, Curve and Minimal
  // (docs/cert-error-page.md), as CertificateView.vue is for the Vue ones: a card over the
  // notice, whether the certificate is valid, the chain to choose from, the site's own first,
  // the chosen one's fields with Copy on the serial and fingerprint, and Copy all. Go words
  // it all. Back and Escape close it (onback); the shell puts the keyboard back on its link.
  // The card takes the shell's own tokens: --text, --muted, --line, --accent, --danger,
  // --surface.
  let { cert, host = '', onback } = $props();

  let card = $state();
  let chosen = $state(0);
  let allNames = $state(false);
  const c = $derived(cert.chain[Math.min(chosen, cert.chain.length - 1)]);
  const fields = $derived(certificateFields(c));
  const names = $derived(allNames ? c.names || [] : (c.names || []).slice(0, namesShown));
  const more = $derived((c.names?.length || 0) - names.length);

  $effect(() => pushEscape(() => onback()));
  $effect(() => {
    tick().then(() => card?.querySelector('button')?.focus());
  });

  // The copied row says so for a moment, in place.
  let copied = $state('');
  let timer = 0;
  function copy(label, text) {
    copyText(text);
    copied = label;
    clearTimeout(timer);
    timer = setTimeout(() => (copied = ''), 1500);
  }
  function choose(i) {
    chosen = i;
    allNames = false;
  }
</script>

<div class="cert" role="dialog" aria-label="Certificate" bind:this={card}>
  <div class="head">
    <button type="button" class="back" aria-label="Back" title="Back" onclick={onback}>
      <svg width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <path d="M10 3.5 5.5 8l4.5 4.5" />
      </svg>
    </button>
    <h2>Certificate</h2>
  </div>

  <p class="status" class:bad={!cert.valid}>
    {#if cert.valid}
      <svg width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" aria-hidden="true">
        <rect x="3.25" y="7" width="9.5" height="6.5" rx="1.5" />
        <path d="M5.5 7V5a2.5 2.5 0 0 1 5 0v2" />
      </svg>
    {:else}
      <svg width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <path d="M8 2.5 14 13H2zM8 6.5v3M8 11.2v.1" />
      </svg>
    {/if}
    <span>{cert.valid ? 'Valid, and from an authority this device trusts' : `Not valid: ${cert.problem}`}</span>
  </p>

  {#if cert.chain.length > 1}
    <ol class="chain" aria-label="Certificate chain">
      {#each cert.chain as e, i (i)}
        <li style="--depth: {cert.chain.length - 1 - i}">
          <button type="button" aria-current={i === chosen ? 'true' : undefined} onclick={() => choose(i)}>
            <span class="name">{e.name}</span>
            <span class="role">{i === 0 ? 'This site' : i === cert.chain.length - 1 ? 'Root' : 'Issuer'}</span>
          </button>
        </li>
      {/each}
    </ol>
  {/if}

  <dl>
    {#each fields as f (f.label)}
      <div class="field">
        <dt>{f.label}</dt>
        <dd class:danger={f.danger} class:mono={f.mono}>
          {#if f.mono}<span class="value">{#each pairs(f.value) as p, i (i)}{p}<wbr />{/each}</span>{:else}<span class="value">{f.value}</span>{/if}
          {#if f.sub}<span class="sub">{f.sub}</span>{/if}
        </dd>
        {#if f.copy}
          <button type="button" class="copy" aria-label="Copy {f.label}" onclick={() => copy(f.label, f.value)}>{copied === f.label ? 'Copied' : 'Copy'}</button>
        {/if}
      </div>
    {/each}
    {#if c.names?.length}
      <div class="field">
        <dt>Names it covers</dt>
        <dd>
          {#each names as n (n)}<span class="value">{n}</span>{/each}
          {#if more > 0}<button type="button" class="more" onclick={() => (allNames = true)}>and {more} more</button>{/if}
        </dd>
      </div>
    {/if}
  </dl>

  <div class="foot">
    <button type="button" class="copy" onclick={() => copy('all', certificateText(cert, host))}>{copied === 'all' ? 'Copied' : 'Copy all'}</button>
  </div>
</div>

<style>
  /* Over the notice, at most its width, scrolling inside itself. */
  .cert {
    position: absolute;
    top: 50%;
    left: 50%;
    z-index: 1;
    transform: translate(-50%, -50%);
    width: 360px;
    max-width: calc(100% - 16px);
    max-height: calc(100% - 16px);
    overflow-y: auto;
    overscroll-behavior: contain;
    box-sizing: border-box;
    background: var(--surface);
    color: var(--text);
    border: 1px solid var(--line);
    border-radius: 8px;
    box-shadow: var(--shadow-float, 0 8px 24px rgb(0 0 0 / 0.18));
    text-align: left;
    font-size: calc(13rem / 16);
  }

  button {
    font: inherit;
    cursor: pointer;
  }

  button:focus-visible {
    outline: none;
    border-radius: 6px;
    box-shadow: var(--focus-ring);
  }

  .head {
    display: flex;
    align-items: center;
    gap: 4px;
    padding: 8px 12px 4px 8px;
  }

  .back {
    display: grid;
    place-items: center;
    width: 28px;
    height: 28px;
    padding: 0;
    border: 0;
    border-radius: 6px;
    background: none;
    color: var(--icon, var(--muted));
  }

  .back:hover {
    background: var(--accent-tint);
  }

  h2 {
    margin: 0;
    font-size: calc(14rem / 16);
    font-weight: 600;
  }

  .status {
    display: flex;
    align-items: flex-start;
    gap: 8px;
    margin: 0;
    padding: 4px 16px 10px;
    font-size: calc(12rem / 16);
    line-height: 1.4;
    color: var(--muted);
  }

  .status svg {
    flex: none;
  }

  .status.bad {
    color: var(--danger);
  }

  /* The chain as a path from the root down to the site, each a step in from the one above. */
  .chain {
    display: flex;
    flex-direction: column-reverse;
    margin: 0;
    padding: 6px 8px;
    list-style: none;
    border-top: 1px solid var(--line);
  }

  .chain button {
    display: flex;
    align-items: baseline;
    gap: 8px;
    width: 100%;
    min-height: 30px;
    padding: 4px 8px 4px calc(8px + var(--depth) * 14px);
    border: 0;
    border-radius: 6px;
    background: none;
    color: var(--text);
    text-align: left;
  }

  .chain button:hover {
    background: var(--accent-tint);
  }

  .chain button[aria-current='true'] {
    background: var(--accent-soft, var(--accent-tint));
    font-weight: 500;
  }

  .chain .name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .chain .role {
    flex: none;
    font-size: calc(12rem / 16);
    font-weight: 400;
    color: var(--muted);
  }

  dl {
    margin: 0;
    padding: 4px 0 8px;
    border-top: 1px solid var(--line);
  }

  .field {
    display: grid;
    grid-template-columns: 1fr auto;
    align-items: start;
    column-gap: 8px;
    padding: 6px 16px;
  }

  dt {
    grid-column: 1 / -1;
    font-size: calc(12rem / 16);
    color: var(--muted);
  }

  dd {
    display: flex;
    flex-direction: column;
    min-width: 0;
    margin: 1px 0 0;
    overflow-wrap: anywhere;
  }

  dd.danger {
    color: var(--danger);
  }

  /* Hex in colon pairs reads in columns, so two fingerprints can be checked side by side. */
  dd.mono {
    overflow-wrap: normal;
    font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
    font-size: calc(12rem / 16);
    line-height: 1.5;
  }

  .sub {
    font-size: calc(12rem / 16);
    color: var(--muted);
  }

  .copy {
    padding: 2px 6px;
    border: 0;
    background: none;
    color: var(--accent);
    font-size: calc(12rem / 16);
  }

  .more {
    align-self: flex-start;
    padding: 0;
    border: 0;
    background: none;
    color: var(--accent);
    font-size: calc(12rem / 16);
  }

  .foot {
    display: flex;
    justify-content: flex-end;
    padding: 8px;
    border-top: 1px solid var(--line);
  }

  .foot .copy {
    font-size: calc(13rem / 16);
  }
</style>
