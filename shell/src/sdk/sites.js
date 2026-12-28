// A site's settings, as a shell meets them. What Go sends is state.permissionPrompts
// (shell.js): each prompt open in the profile, {id, tab, origin, kinds, once}, one per tab
// at most. A shell draws those of its own tabs; how is its own (docs/daily-driver.md).

import { send } from './channel.js';

// promptFor is the prompt open for tab, or null.
export function promptFor(state, tab) {
  return state.permissionPrompts.find((p) => p.tab === tab) || null;
}

// promptKey tells one question from the next drawn in its place, for question.js: a request
// that waited behind another, or the OS's refusal after the site's own question.
export const promptKey = (prompt) => `${prompt.again ? 'again' : prompt.os ? 'os' : 'site'} ${prompt.id}`;

// answerPermission answers a prompt: 'allow', 'once' (offered when prompt.once), 'block',
// or 'dismiss' when it was closed without an answer. A download asked about again
// (prompt.again) answers 'open', 'show', 'again' or 'dismiss'.
export function answerPermission(prompt, choice) {
  if (prompt.again) send({ t: 'downloadAgain', id: prompt.id, choice });
  else send({ t: 'permissionAnswer', id: prompt.id, choice });
}

// A prompt with again set is not a site's: a page's download of a file the Downloads list
// has already, held while the person is asked (docs/daily-driver.md, "Downloaded
// already"). again.name is that file's name, and again.running says it is still
// downloading. Its buttons are againButtons, the last the primary; Escape dismisses it, which
// saves nothing.
export function againTitle(prompt) {
  return prompt.again.running ? `${prompt.again.name} is already downloading` : `${prompt.again.name} is already downloaded`;
}

export function againButtons(prompt) {
  return [
    { choice: 'again', label: 'Download again' },
    prompt.again.running ? { choice: 'show', label: 'Show' } : { choice: 'open', label: 'Open' },
  ];
}

// promptQuestion is a prompt's name as a dialog: what the site asks, or the title.
export function promptQuestion(prompt) {
  if (prompt.again) return againTitle(prompt);
  if (prompt.os) return osTitle(prompt);
  return `${permissionHost(prompt)} wants to ${permissionAsk(prompt)}`;
}

// permissionHost is the site as a prompt names it: the origin, without https://.
export function permissionHost(prompt) {
  return prompt.origin.replace(/^https:\/\//, '');
}

// permissionAsk is what the site asks for, as the end of a sentence: "use your camera and
// microphone", "show notifications".
export function permissionAsk(prompt) {
  // A page starting downloads with no click, after its first (docs/video-streams.md).
  if (prompt.kinds.includes('automatic-downloads')) return 'download several files';
  const use = [];
  if (prompt.kinds.includes('camera')) use.push('camera');
  if (prompt.kinds.includes('microphone')) use.push('microphone');
  const parts = [];
  if (use.length) parts.push('use your ' + use.join(' and '));
  if (prompt.kinds.includes('geolocation')) parts.push('use your location');
  if (prompt.kinds.includes('notifications')) parts.push('show notifications');
  if (prompt.kinds.includes('clipboard-read')) parts.push('see the text and images you copy');
  // Chrome's words for local network access (docs/local-network.md).
  if (prompt.kinds.includes('local-network')) parts.push('access other devices on your local network');
  if (prompt.kinds.includes('loopback-network')) parts.push('access other apps and services on this device');
  return parts.join(' and ');
}

// permissionGlyph is the picture of what is asked: a camera, a microphone, a pin, a download,
// a clipboard, a network or a bell.
export function permissionGlyph(prompt) {
  const k = prompt.kinds;
  if (k.includes('download-again')) return 'download';
  if (k.includes('camera')) return 'camera';
  if (k.includes('microphone')) return 'microphone';
  if (k.includes('geolocation')) return 'location';
  if (k.includes('automatic-downloads')) return 'download';
  if (k.includes('clipboard-read')) return 'clipboard';
  if (k.includes('local-network') || k.includes('loopback-network')) return 'network';
  return 'bell';
}

// A prompt with os set is the OS refusing what the site is allowed, its camera, microphone,
// location or notifications
// (docs/media-permissions.md): osTitle and osLine are its words, ux's, for Android and macOS.
// Its answers are 'settings', which opens the OS's settings and keeps it, and 'dismiss',
// Not now.
function osName(prompt) {
  return prompt.os === 'macos' ? 'macOS' : 'Android';
}

function devices(prompt) {
  return ['camera', 'microphone', 'geolocation'].filter((k) => prompt.kinds.includes(k)).map((k) => (k === 'geolocation' ? 'location' : k));
}

export function osTitle(prompt) {
  if (prompt.kinds.includes('notifications')) return `${osName(prompt)} hasn't let Project B show notifications`;
  if (prompt.osOff) return `Location is off on this ${prompt.os === 'macos' ? 'Mac' : 'phone'}`;
  return `${osName(prompt)} hasn't let Project B use your ${devices(prompt).join(' and ')}`;
}

export function osLine(prompt) {
  if (prompt.kinds.includes('notifications')) {
    return `So ${permissionHost(prompt)} can't show them, though you've allowed it to. Turn them on in Project B's app settings.`;
  }
  const both = devices(prompt).length > 1;
  const so = `So ${permissionHost(prompt)} can't use ${both ? 'them' : 'it'}, though you've allowed ${both ? 'them' : 'it'}.`;
  if (prompt.osOff) return `${so} ${prompt.os === 'macos' ? 'Turn on Location Services in System Settings › Privacy & Security.' : "Turn it on in Android's settings."}`;
  if (prompt.os === 'macos') {
    const pane = devices(prompt).map((k) => (k === 'location' ? 'Location Services' : k[0].toUpperCase() + k.slice(1))).join(' and ');
    return `${so} Turn on Project B in System Settings › Privacy & Security › ${pane}.`;
  }
  return `${so} Turn ${both ? 'them' : 'it'} on in Project B's app settings.`;
}

// osOffNote is a site setting's line while the OS refuses the app what the site is allowed
// (setting.osOff, docs/media-permissions.md), or '' when it doesn't: ux's words.
export function osOffNote(setting) {
  if (!setting.osOff || setting.value !== 'allow') return '';
  if (setting.osOffForAll) return `Turned off in ${setting.osOff === 'macos' ? 'System Settings' : 'Android settings'}`;
  return `Turned off for Project B in ${setting.osOff === 'macos' ? 'System Settings' : 'Android settings'}`;
}

// openMediaSettings opens the OS's settings at kind, the camera, the microphone or location, where the
// person can let the app use it.
export function openMediaSettings(kind) {
  send({ t: 'openMediaSettings', kind });
}

// openSiteSettings opens settings on the site of the window's active tab.
export function openSiteSettings() {
  send({ t: 'openSiteSettings' });
}

// openBlockedPopup opens the latest pop-up the active tab's page opened that Go closed, in a
// tab beside it: Open it.
export function openBlockedPopup() {
  send({ t: 'openBlockedPopup' });
}

// framesNote is the site panel's line on the page's frames that went to a dangerous site and
// were stopped (docs/blocking.md): the site beside the words for one, unless its name is long,
// and under them, in sites, else; three are named, and how many more.
export function framesNote(tab) {
  const n = tab?.framesStopped || 0;
  const sites = tab?.stoppedSites || [];
  if (n === 1 && sites[0]?.length <= 22) return { words: `Stopped 1 dangerous frame: ${sites[0]}`, sites: '' };
  const more = sites.length > 3 ? ` and ${sites.length - 3} more` : '';
  return { words: `Stopped ${n} dangerous ${n === 1 ? 'frame' : 'frames'}`, sites: sites.slice(0, 3).join(', ') + more };
}

// popupsNote is the site panel's line under Pop-ups: how many were blocked on this page.
export function popupsNote(tab) {
  const n = tab?.popupsBlocked || 0;
  return `${n} blocked on this page`;
}

// hasSite says whether a tab's page is a site, which has settings of its own.
export function hasSite(tab) {
  return /^https?:\/\//.test(tab?.url || '');
}

// siteMark is the word the site control says before Site settings, in --danger with the
// warning mark: Dangerous for a site the dangerous sites' lists name, Go's tab.danger,
// refused or opened anyway (docs/blocking.md); Not secure for a page whose connection
// isn't, or whose certificate or http alone has it refused, a bad certificate or a wrong
// clock's; '' for neither. The control is then named "<word> · Site settings".
export function siteMark(tab) {
  if (tab?.danger) return 'Dangerous';
  if (certificateRefused(tab) || tab?.notice?.kind === 'http') return 'Not secure';
  return tab?.connection && tab.connection !== 'secure' ? 'Not secure' : '';
}

// refused is whether Go stopped a tab's page on purpose, for what its site is: a dangerous
// site, a bad certificate or a site with only http (docs/https-first.md), under its notice. Nothing failed, so a shell's word for it is
// siteMark's, never Failed, which would read as the network's fault and hide the reason.
export function refused(tab) {
  return tab?.notice?.kind === 'unsafe' || certificateRefused(tab) || tab?.notice?.kind === 'http';
}

// certificateRefused is whether a tab's page was refused for its certificate: a bad one, or
// one this device's wrong clock can't check (kind clock, docs/cert-error-page.md).
function certificateRefused(tab) {
  return tab?.notice?.kind === 'certificate' || tab?.notice?.kind === 'clock';
}

// The site panel (docs/site-features.md). Go sends state.openSites: by origin, each site a
// web tab is open on, {settings: [{kind, title, value, choices?}], sparks: [{id, name, on}]}.
// Settings with choices are ours (ads: on or off; links: allow or block; popups: block or
// allow); the rest
// are a page's permissions, "" (ask), "allow" or "block". A tab's adsBlocked counts what the
// ad blocker kept from its page, and its popupsBlocked the tabs its page opened that Go
// closed: pop-ups, where the site's Pop-ups is Block, and those Links to other sites refused;
// blockedPopup is the latest one's address, which Open it opens.

// siteOrigin is the origin of a tab's page, "" for one that isn't a site.
export function siteOrigin(tab) {
  if (!hasSite(tab)) return '';
  try {
    return new URL(tab.url).origin;
  } catch {
    return '';
  }
}

// openSite is the settings of the site a tab shows, or null.
export function openSite(state, tab) {
  return state.openSites?.[siteOrigin(tab)] || null;
}

// setSiteSetting changes one of a site's settings: a kind's value, or a spark's on the site,
// kind "spark:<id>" with "on" or "off".
export function setSiteSetting(origin, kind, value) {
  send({ t: 'setSiteSetting', origin, kind, value });
}

// httpAllowedUntil is the day the host of tab's http page stops being allowed without HTTPS,
// "Until 22 December", or '' while it isn't (docs/https-first.md).
export function httpAllowedUntil(tab) {
  if (!tab?.httpAllowedUntil) return '';
  return `Until ${new Date(tab.httpAllowedUntil).toLocaleDateString('en-GB', { day: 'numeric', month: 'long' })}`;
}

// forgetHttpAllowed is the site's Remove: the host of tab's page, allowed without HTTPS in
// its workspace, is tried over https again from its next visit.
export function forgetHttpAllowed(tab) {
  send({ t: 'forgetHttpAllowed', tab: tab.id });
}

// reloadPage reloads the active tab, for a change that applies when the page loads again.
export function reloadPage() {
  send({ t: 'reload' });
}

// siteSetting is the setting of kind in a site's list, or null.
export function siteSetting(site, kind) {
  return site?.settings.find((s) => s.kind === kind) || null;
}

// sparkNames is the sparks that run on a page, as the site panel says them: "A", "A and B",
// or "A, B and 2 more".
export function sparkNames(names) {
  if (names.length <= 2) return names.join(' and ');
  return `${names[0]}, ${names[1]} and ${names.length - 2} more`;
}

// The words for our own kinds' values, and a permission's.
// The site's Pop-ups, Block by default, in Links' order so the two rows' choices sit alike.
export const popupChoices = [
  { value: 'allow', label: 'Allow' },
  { value: 'block', label: 'Block' },
];

export const linkChoices = [
  { value: 'allow', label: 'Allow' },
  { value: 'block', label: 'Block' },
];

// The site's Translate (docs/translate.md): Offer, the default, or Never.
export const translateChoices = [
  { value: 'offer', label: 'Offer' },
  { value: 'never', label: 'Never' },
];

// The site's Desktop site, on Android (docs/desktop-site.md): Off, the default, or On.
export const desktopChoices = [
  { value: 'off', label: 'Off' },
  { value: 'on', label: 'On' },
];

// siteTranslate is the site's Translate setting while its row is drawn, else null: while the
// tab's page is in a language the person doesn't read (Go sends it a translate field), or
// the site has a saved choice, Never.
export function siteTranslate(tab, site) {
  const s = siteSetting(site, 'translate');
  return s && (tab?.translate || s.value === 'never') ? s : null;
}

// popupsWord says how many pop-ups Go closed on a tab's page: those opened with no tap, and
// those Links to other sites refused.
export function popupsWord(n) {
  return n === 1 ? '1 pop-up blocked' : `${n} pop-ups blocked`;
}

// openPopupWord is the panel's button that opens the latest pop-up blocked: "Open it", or
// "Open the last one" when there were more.
export function openPopupWord(n) {
  return n > 1 ? 'Open the last one' : 'Open it';
}

export function permissionWord(value) {
  return { allow: 'Allowed', block: 'Blocked' }[value] || 'Ask';
}
