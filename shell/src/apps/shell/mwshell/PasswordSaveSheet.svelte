<script>
  import { send, state as go } from '@/sdk/svelte.svelte.js';
  import Sheet from './Sheet.svelte';

  // The offer to save a password on a phone (docs/password-autofill.md), after a sign-in
  // went through: the shell's sheet, as the bookmark's is, with the username, in a field the
  // person may correct, the password as dots, which Show shows as the person typed it a
  // moment ago, Save or Update, Not now, and Never for this site. The field doesn't take the
  // focus, so no keyboard comes up unasked; Done in it saves. A name the site already has a
  // login for (offer.usernames) is Update. A tap outside it, or a swipe down, is Not now.
  let { offer } = $props();
  let showing = $state(false);
  const shown = $derived(go.passwordSaveShown?.offer === offer.id ? go.passwordSaveShown.password : '');
  let username = $state(offer.username);
  const update = $derived((offer.usernames || []).includes(username.trim()));
  const title = $derived(update ? 'Update password?' : 'Save password?');

  // The answer carries the name in the field, which Save saves under, changed or not.
  const answer = (choice) => send({ t: 'passwordSaveAnswer', offer: offer.id, choice, username });
  function show() {
    showing = !showing;
    if (showing && !shown) send({ t: 'passwordSaveShow', offer: offer.id });
  }
</script>

<Sheet label={title} asks={offer.id} onclose={() => answer('dismiss')}>
  <form
    onsubmit={(e) => {
      e.preventDefault();
      answer('save');
    }}
  >
    <h2>{title}</h2>
    <p class="site">For <b>{offer.site}</b></p>
    <label class="field">
      <span>Username</span>
      <input bind:value={username} type="text" spellcheck="false" autocapitalize="off" autocorrect="off" autocomplete="off" enterkeyhint="done" />
    </label>
    <p class="label">Password</p>
    <div class="row">
      <svg width="20" height="20" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <path d="M5 7V5a3 3 0 0 1 6 0v2M3.75 7h8.5v6.5h-8.5z" />
      </svg>
      <span class="value" class:secret={showing && shown}>{showing && shown ? shown : '••••••••'}</span>
      <button type="button" class="show" aria-label={showing ? 'Hide the password' : 'Show the password'} onclick={show}>{showing ? 'Hide' : 'Show'}</button>
    </div>
    <div class="buttons">
      <button type="button" class="never" onclick={() => answer('never')}>Never for this site</button>
      <button type="button" class="outlined" onclick={() => answer('dismiss')}>Not now</button>
      <button type="submit" class="primary">{update ? 'Update' : 'Save'}</button>
    </div>
  </form>
</Sheet>

<style>
  /* Laid out as the bookmark's sheet is: 20px sides, 48px rows and buttons. */
  h2 {
    margin: 0;
    padding: 4px 20px 2px;
    font-size: calc(16rem / 16);
    font-weight: 600;
  }

  .site {
    margin: 0;
    padding: 0 20px 8px;
    color: var(--muted);
    font-size: calc(13rem / 16);
  }

  .site b {
    color: var(--text);
    font-weight: 600;
  }

  /* The username's field, as the bookmark sheet's Name. */
  .field {
    display: flex;
    flex-direction: column;
    gap: 6px;
    padding: 0 20px 4px;
  }

  .field span {
    font-size: calc(13rem / 16);
    color: var(--muted);
  }

  .field input {
    height: 48px;
    box-sizing: border-box;
    padding: 0 12px;
    border: 1px solid var(--line);
    border-radius: 10px;
    background: var(--surface);
    color: var(--text);
    font: inherit;
    font-size: calc(15rem / 16);
  }

  /* The password's label, as the username's field has its own. */
  .label {
    margin: 0;
    padding: 8px 20px 0;
    font-size: calc(13rem / 16);
    color: var(--muted);
  }

  .row {
    display: flex;
    align-items: center;
    gap: 12px;
    min-height: 48px;
    padding: 0 8px 0 20px;
    font-size: calc(15rem / 16);
  }

  .row > svg {
    flex: none;
    color: var(--icon);
  }

  .value {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .secret {
    font:
      calc(14rem / 16)/20px ui-monospace,
      SFMono-Regular,
      Menlo,
      monospace;
    user-select: text;
  }

  .buttons {
    display: flex;
    flex-wrap: wrap;
    justify-content: flex-end;
    gap: 8px;
    padding: 12px 20px 4px;
  }

  button {
    min-height: 48px;
    min-width: 48px;
    padding: 0 18px;
    border: 0;
    border-radius: 10px;
    background: none;
    color: var(--text);
    font: inherit;
    font-size: calc(15rem / 16);
  }

  .show {
    padding: 0 12px;
    color: var(--accent);
  }

  /* Never for this site keeps to the left, away from the two answers at the thumb. */
  .never {
    margin-right: auto;
    margin-left: -18px;
    color: var(--muted);
  }

  /* Not now, outlined, between Save and the bare Never for this site, as the desktop's is. */
  .outlined {
    border: 1px solid var(--line);
  }

  .primary {
    background: var(--accent-fill);
    color: var(--on-accent);
    font-weight: 600;
  }
</style>
