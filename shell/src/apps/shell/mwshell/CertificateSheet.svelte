<script>
  import { certificateFields, certificateText, copyText, namesShown, pairs } from '@/sdk/certificate.js';
  import Icon from './Icon.svelte';
  import Sheet from './Sheet.svelte';

  // A certificate as a sheet (docs/cert-error-page.md), from the site sheet's Certificate row
  // or a certificate notice's View certificate: whether it is valid, the chain to choose
  // from, the site's own first, and the chosen one's fields, Issued to to fingerprint, with
  // Copy on the serial and fingerprint and Copy all at the foot. Go words it all. Back goes
  // to where it was opened from (onback), the sheet's own close shuts it.
  let { tab, onclose, onback } = $props();
  const cert = $derived(tab.certificate);
  const host = $derived((tab.url || '').replace(/^https?:\/\//, '').replace(/[/?#].*$/, ''));

  let chosen = $state(0);
  let allNames = $state(false);
  const c = $derived(cert.chain[Math.min(chosen, cert.chain.length - 1)]);
  const fields = $derived(certificateFields(c));
  const names = $derived(allNames ? c.names || [] : (c.names || []).slice(0, namesShown));
  const more = $derived((c.names?.length || 0) - names.length);

  // The copied row says so for a moment.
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

<Sheet label="Certificate" {onclose}>
  <div class="head">
    <button type="button" class="back" aria-label="Back" onclick={onback}><Icon name="back" /></button>
    <h2>Certificate</h2>
  </div>
  <p class="status" class:bad={!cert.valid}>
    <Icon name={cert.valid ? 'lock' : 'warn'} size={18} />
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
          {#if f.mono}<span>{#each pairs(f.value) as p, i (i)}{p}<wbr />{/each}</span>{:else}<span>{f.value}</span>{/if}
          {#if f.sub}<small>{f.sub}</small>{/if}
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
          {#each names as n (n)}<span>{n}</span>{/each}
          {#if more > 0}<button type="button" class="more" onclick={() => (allNames = true)}>and {more} more</button>{/if}
        </dd>
      </div>
    {/if}
  </dl>
  {#snippet foot()}
    <div class="foot">
      <button type="button" class="copy" onclick={() => copy('all', certificateText(cert, host))}>{copied === 'all' ? 'Copied' : 'Copy all'}</button>
    </div>
  {/snippet}
</Sheet>

<style>
  .head {
    display: flex;
    align-items: center;
    gap: 4px;
    padding: 0 20px 4px 8px;
  }
  .back {
    display: grid;
    place-items: center;
    width: 48px;
    height: 48px;
    border: 0;
    background: none;
    color: var(--icon);
  }
  h2 {
    margin: 0;
    font-size: calc(16rem / 16);
    font-weight: 600;
  }
  .status {
    display: flex;
    align-items: flex-start;
    gap: 8px;
    margin: 0;
    padding: 0 20px 12px;
    font-size: calc(13rem / 16);
    color: var(--muted);
  }
  .status :global(svg) {
    flex: none;
    color: var(--icon);
  }
  .status.bad,
  .status.bad :global(svg) {
    color: var(--danger);
  }
  /* The chain as a path from the root down to the site, each a step in from the one above. */
  .chain {
    display: flex;
    flex-direction: column-reverse;
    margin: 0;
    padding: 4px 8px;
    list-style: none;
    border-top: 1px solid var(--line);
  }
  .chain button {
    display: flex;
    align-items: center;
    gap: 8px;
    width: 100%;
    min-height: 48px;
    padding: 4px 12px 4px calc(12px + var(--depth) * 16px);
    border: 0;
    border-radius: 8px;
    background: none;
    color: var(--text);
    font: inherit;
    font-size: calc(15rem / 16);
    text-align: left;
  }
  .chain button[aria-current='true'] {
    background: var(--accent-soft);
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
    font-size: calc(13rem / 16);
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
    padding: 6px 8px 6px 20px;
  }
  dt {
    grid-column: 1 / -1;
    font-size: calc(13rem / 16);
    color: var(--muted);
  }
  dd {
    display: flex;
    flex-direction: column;
    min-width: 0;
    margin: 1px 0 0;
    font-size: calc(15rem / 16);
    overflow-wrap: anywhere;
  }
  dd.danger {
    color: var(--danger);
  }
  /* Hex in colon pairs reads in columns, so two fingerprints can be checked side by side. */
  dd.mono {
    overflow-wrap: normal;
    font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
    font-size: calc(13rem / 16);
    line-height: 1.5;
  }
  dd small {
    font-size: calc(13rem / 16);
    color: var(--muted);
  }
  .copy {
    min-width: 48px;
    min-height: 48px;
    padding: 0 12px;
    border: 0;
    background: none;
    color: var(--accent);
    font: inherit;
    font-size: calc(14rem / 16);
    font-weight: 600;
  }
  /* A field's Copy has its words on the value's first line, and its 48px for a finger
     reaches past them unseen, into the line above and below: so the value sits right under
     its label, as every other field's does. */
  .field .copy {
    margin-block: calc((1.5 * 13rem / 16 - 48px) / 2);
  }
  .more {
    align-self: flex-start;
    padding: 16px 4px;
    margin: -12px -4px;
    border: 0;
    background: none;
    color: var(--accent);
    font: inherit;
    font-size: calc(13rem / 16);
  }
  .foot {
    display: flex;
    justify-content: flex-end;
    padding: 0 8px;
    border-top: 1px solid var(--line);
  }
</style>
