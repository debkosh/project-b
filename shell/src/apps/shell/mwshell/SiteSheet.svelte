<script>
  import { state as go } from '@/sdk/svelte.svelte.js';
  import { desktopChoices, forgetHttpAllowed, framesNote, httpAllowedUntil, linkChoices, openBlockedPopup, openMediaSettings, openPopupWord, openSite, openSiteSettings, osOffNote, popupChoices, popupsNote, permissionWord, reloadPage, setSiteSetting, siteOrigin, siteSetting, siteTranslate, sparkNames, translateChoices } from '@/sdk/sites.js';
  import { certificateRow } from '@/sdk/certificate.js';
  import Icon from './Icon.svelte';
  import Sheet from './Sheet.svelte';

  // The site panel as a sheet (docs/site-features.md): the active tab's site and its
  // connection; the ad blocker, with what it kept from this page; whether sparks run on the
  // site; links to other sites; pop-ups, with those blocked on this page and Open it;
  // Translate, Offer or Never; Desktop site, Off or On, on Android;
  // the permissions the site has set; an http site allowed without HTTPS, with Remove;
  // HTTP/3; and Details, to settings. A choice is a small
  // switch on its row's right, and a permission's state a status word in --muted
  // (docs/design-system.md). Every change goes to Go,
  // which answers with the site's settings. Under its name, while the site has saved
  // passwords, a Passwords row with how many, which opens them (onpasswords). Right under the
  // connection, a Certificate row, which opens the certificate's sheet (oncertificate,
  // docs/cert-error-page.md).
  let { tab, onclose, onpasswords, oncertificate } = $props();
  const cert = $derived(certificateRow(tab.certificate));
  const saved = $derived(go.sitePasswords?.[tab.id] || 0);

  const origin = $derived(siteOrigin(tab));
  const host = $derived(origin.replace(/^https?:\/\//, ''));
  const site = $derived(openSite(go, tab));
  const ads = $derived(siteSetting(site, 'ads'));
  const links = $derived(siteSetting(site, 'links'));
  const popups = $derived(siteSetting(site, 'popups'));
  // Translate, Offer or Never, while the page isn't in a language the person reads or the
  // site has said Never (docs/translate.md).
  const translate = $derived(siteTranslate(tab, site));
  // Desktop site, which Go offers on Android alone, kept for the whole domain; the page
  // shown changes as it reloads (docs/desktop-site.md).
  const desktop = $derived(siteSetting(site, 'desktop-site'));
  const permissions = $derived((site?.settings || []).filter((s) => !s.choices && s.value));
  const sparksOn = $derived(siteSetting(site, 'sparks'));
  // HTTP/3, only for an https site, the one kind HTTP/3 reaches (docs/http3.md).
  const http3 = $derived(origin.startsWith('https://') ? siteSetting(site, 'http3') : null);
  // The sparks that run here while the site's sparks are on, by name.
  const sparks = $derived(site?.sparks || []);
  // A site the dangerous sites' lists name says first which list named it.
  const secure = $derived(tab.connection === 'secure' && !tab.danger);
  const said = $derived(
    tab.danger
      ? `Dangerous: ${tab.danger.list} lists it as a ${tab.danger.kind} site`
      : secure
        ? 'Connection is secure'
        : tab.connectionNote
          ? `Not secure: ${tab.connectionNote}`
          : 'Not secure',
  );
  // The blocker and a spark change what a page gets as it loads.
  let reload = $state(false);

  function setAds(on) {
    setSiteSetting(origin, 'ads', on ? 'on' : 'off');
    reload = true;
  }
  function setSparks(on) {
    setSiteSetting(origin, 'sparks', on ? 'on' : 'off');
    reload = true;
  }
  function setHttp3(on) {
    setSiteSetting(origin, 'http3', on ? 'on' : 'off');
    reload = true;
  }
  function setDesktop(value) {
    setSiteSetting(origin, 'desktop-site', value);
    reload = true;
  }
  function reloadNow() {
    reloadPage();
    reload = false;
  }
  function details() {
    onclose();
    openSiteSettings();
  }
  function openPopup() {
    onclose();
    openBlockedPopup();
  }

</script>

<Sheet label="Site settings for {host}" {onclose}>
  <div class="head">
    <h2>{host}</h2>
    <p>{said}</p>
  </div>
  {#if cert}
    <button type="button" class="row link" data-site-certificate onclick={oncertificate}>
      <span class="text"><span class:danger={!tab.certificate.valid}>{cert.title}</span>{#if cert.note}<small>{cert.note}</small>{/if}</span>
      <Icon name="chevron" size={16} />
    </button>
  {/if}
  {#if saved}
    <button type="button" class="row passwords" onclick={onpasswords}>
      <Icon name="key" />
      <span class="text">Passwords</span>
      <span class="count">{saved}</span>
      <Icon name="chevron" size={16} />
    </button>
  {/if}
  {#if ads}
    <label class="row">
      <span class="text"><span>Ad blocker</span>{#if ads.value === 'on'}<small id="site-ads-note">{tab.adsBlocked || 0} blocked on this page</small>{/if}</span>
      <input
        type="checkbox"
        role="switch"
        class="switch"
        aria-label="Ad blocker"
        aria-describedby={ads.value === 'on' ? 'site-ads-note' : undefined}
        checked={ads.value === 'on'}
        aria-checked={String(ads.value === 'on')}
        onchange={(e) => setAds(e.currentTarget.checked)}
      />
    </label>
  {/if}
  {#if tab.framesStopped}
    <div class="row" data-site-frames>
      <span class="text"><span>{framesNote(tab).words}</span>{#if framesNote(tab).sites}<span class="hidden">, </span><small>{framesNote(tab).sites}</small>{/if}</span>
    </div>
  {/if}
  {#if sparksOn && sparks.length}
    <label class="row">
      <span class="text"><span>Sparks</span><small id="site-sparks-note">{sparkNames(sparks)}</small></span>
      <input
        type="checkbox"
        role="switch"
        class="switch"
        aria-label="Sparks"
        aria-describedby="site-sparks-note"
        checked={sparksOn.value === 'on'}
        aria-checked={String(sparksOn.value === 'on')}
        onchange={(e) => setSparks(e.currentTarget.checked)}
      />
    </label>
  {/if}
  {#if links}
    <div class="row">
      <span class="text">Links to other sites</span>
      <div class="choices" role="radiogroup" aria-label="Links to other sites">
        {#each linkChoices as c (c.value)}
          <button type="button" role="radio" aria-checked={links.value === c.value} onclick={() => setSiteSetting(origin, 'links', c.value)}>{c.label}</button>
        {/each}
      </div>
    </div>
  {/if}
  {#if popups}
    <div class="row">
      <span class="text"><span>Pop-ups</span>{#if tab.popupsBlocked}<small id="site-popups-note">{popupsNote(tab)}</small>{#if tab.blockedPopup}<button type="button" class="inline" onclick={openPopup}>{openPopupWord(tab.popupsBlocked)}</button>{/if}{/if}</span>
      <div class="choices" role="radiogroup" aria-label="Pop-ups">
        {#each popupChoices as c (c.value)}
          <button type="button" role="radio" aria-checked={popups.value === c.value} onclick={() => setSiteSetting(origin, 'popups', c.value)}>{c.label}</button>
        {/each}
      </div>
    </div>
  {/if}
  {#if translate}
    <div class="row" data-site-translate>
      <span class="text">Translate</span>
      <div class="choices" role="radiogroup" aria-label="Translate">
        {#each translateChoices as c (c.value)}
          <button type="button" role="radio" aria-checked={translate.value === c.value} onclick={() => setSiteSetting(origin, 'translate', c.value)}>{c.label}</button>
        {/each}
      </div>
    </div>
  {/if}
  {#if desktop}
    <div class="row" data-site-desktop>
      <span class="text">Desktop site</span>
      <div class="choices" role="radiogroup" aria-label="Desktop site">
        {#each desktopChoices as c (c.value)}
          <button type="button" role="radio" aria-checked={desktop.value === c.value} onclick={() => setDesktop(c.value)}>{c.label}</button>
        {/each}
      </div>
    </div>
  {/if}
  {#if permissions.length}
    <div class="permissions" role="group" aria-label="Permissions">
      {#each permissions as p (p.kind)}
        <div class="row">
          <!-- Android reads a row it can't focus as one line of its words: the hidden commas
               keep "Camera, Allowed" from reading as "CameraAllowed". -->
          <span class="text"><span>{p.title}</span>{#if osOffNote(p)}<span class="hidden">, </span><small>{osOffNote(p)}</small>{/if}</span>
          {#if osOffNote(p)}<button type="button" class="settings" onclick={() => openMediaSettings(p.kind)}>Open settings</button>{/if}
          <span class="hidden">, </span><span class="value">{permissionWord(p.value)}</span>
        </div>
      {/each}
    </div>
  {/if}
  <!-- A site allowed without HTTPS (docs/https-first.md), and HTTP/3, are about the
       connection, not permissions: a rule sets each apart, as the desktop's panel does. -->
  {#if httpAllowedUntil(tab)}
    <div class="row connection" data-site-http-allowed>
      <span class="text"><span>Allowed without HTTPS</span><span class="hidden">, </span><small>{httpAllowedUntil(tab)}</small></span>
      <button type="button" class="settings" onclick={() => forgetHttpAllowed(tab)}>Remove</button>
    </div>
  {/if}
  {#if http3}
    <label class="row connection">
      <span class="text"><span>Use HTTP/3</span>{#if http3.value === 'off'}<small id="site-http3-note">This site loads without HTTP/3</small>{/if}</span>
      <input
        type="checkbox"
        role="switch"
        class="switch"
        aria-label="Use HTTP/3"
        aria-describedby={http3.value === 'off' ? 'site-http3-note' : undefined}
        checked={http3.value === 'on'}
        aria-checked={String(http3.value === 'on')}
        onchange={(e) => setHttp3(e.currentTarget.checked)}
      />
    </label>
  {/if}
  {#snippet foot()}
    <div class="foot">
      <span>{reload ? 'Changes apply when the page reloads' : ''}</span>
      {#if reload}<button type="button" class="details" onclick={reloadNow}>Reload</button>{/if}
      <button type="button" class="details" onclick={details}>Details</button>
    </div>
  {/snippet}
</Sheet>

<style>
  .head {
    padding: 4px 20px 12px;
    border-bottom: 1px solid var(--line);
  }
  h2 {
    margin: 0;
    font-size: calc(16rem / 16);
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  .head p {
    margin: 2px 0 0;
    font-size: calc(13rem / 16);
    color: var(--muted);
  }
  .row {
    display: flex;
    align-items: center;
    gap: 12px;
    min-height: 52px;
    padding: 4px 20px;
    font-size: calc(15rem / 16);
  }
  /* Certificate: a row that opens a sheet, a chevron at its end, a rule under it. */
  .link {
    width: 100%;
    border: 0;
    border-bottom: 1px solid var(--line);
    background: none;
    color: var(--icon);
    font: inherit;
    font-size: calc(15rem / 16);
    text-align: left;
  }
  .link .text {
    color: var(--text);
  }
  .danger {
    color: var(--danger);
  }
  /* Passwords: a row that opens a sheet, its count and a chevron at its end. */
  .passwords {
    width: 100%;
    border: 0;
    background: none;
    color: var(--icon);
    font: inherit;
    font-size: calc(15rem / 16);
    text-align: left;
  }
  .passwords .text {
    color: var(--text);
  }
  .count {
    font-size: calc(14rem / 16);
    color: var(--muted);
  }
  .text {
    flex: 1;
    min-width: 0;
    overflow-wrap: anywhere;
    display: flex;
    flex-direction: column;
  }
  .text small {
    font-size: calc(13rem / 16);
    color: var(--muted);
  }
  /* Open settings, beside a permission the OS refuses the app: a thumb's size. */
  /* An action on a line of its own under a note, in the note's size: its padding makes a
     48px target, and the margin takes it back so the line keeps the note's height. */
  .inline {
    align-self: flex-start;
    padding: 16px 4px;
    margin: -16px -4px;
    border: 0;
    background: none;
    color: var(--accent);
    font: inherit;
    font-size: calc(12rem / 16);
  }

  .settings {
    min-height: 48px;
    padding: 0 12px;
    border: 0;
    background: none;
    color: var(--accent);
    font: inherit;
    font-size: calc(14rem / 16);
  }
  .permissions,
  .connection {
    border-top: 1px solid var(--line);
  }
  /* A small switch at the row's end, 36px high; each part's touch area reaches 44px. */
  .choices {
    flex: none;
    display: flex;
    border: 1px solid var(--line);
    border-radius: 10px;
  }
  .choices button {
    position: relative;
    height: 34px;
    min-width: 64px;
    padding: 0 14px;
    border: 0;
    border-radius: 9px;
    background: none;
    color: var(--text);
    font: inherit;
    font-size: calc(14rem / 16);
  }
  .choices button::after {
    content: '';
    position: absolute;
    inset: -5px 0;
  }
  .choices button + button {
    border-left: 1px solid var(--line);
    border-radius: 0 9px 9px 0;
  }
  .choices button:first-child {
    border-radius: 9px 0 0 9px;
  }
  /* The choice that is on takes the accent's tint, never its fill. */
  .choices button[aria-checked='true'] {
    background: var(--accent-tint);
    color: var(--accent);
    font-weight: 600;
  }
  /* Words for a screen reader only. */
  .hidden {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip-path: inset(50%);
    white-space: nowrap;
  }

  .value {
    font-size: calc(14rem / 16);
    color: var(--muted);
  }
  .foot {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    padding: 8px 8px 8px 20px;
    border-top: 1px solid var(--line);
    font-size: calc(13rem / 16);
    color: var(--muted);
  }

  .foot > span {
    flex: 1;
  }
  .details {
    min-height: 48px;
    padding: 0 16px;
    border: 0;
    background: none;
    color: var(--accent);
    font: inherit;
    font-weight: 600;
  }
</style>
