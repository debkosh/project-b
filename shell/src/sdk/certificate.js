// A tab's certificate, tab.certificate (docs/cert-error-page.md): {valid, problem, chain},
// the chain the site's own first, each {name, org, issuerName, issuerOrg, validFrom,
// validUntil, expired, notYetValid, names, key, serial, sha256}, worded by Go. A shell lays
// it out; these are the parts every shell's view shares.

import { send } from './channel.js';

// certificateRow is the site panel's row for it: its title, and the line under it when the
// certificate isn't valid.
export function certificateRow(cert) {
  if (!cert) return null;
  return cert.valid ? { title: 'Certificate', note: '' } : { title: 'Certificate not valid', note: cert.problem || '' };
}

// certificateFields are one certificate's rows, in the order a viewer shows them: each
// {label, value, sub, danger, mono, copy}. sub is a second line, as the organisation under a
// name; copy says the row has Copy.
export function certificateFields(c) {
  const rows = [
    { label: 'Issued to', value: c.name, sub: c.org || '' },
    { label: 'Issued by', value: c.issuerName, sub: c.issuerOrg || '' },
    { label: 'Valid from', value: c.validFrom, danger: !!c.notYetValid, sub: c.notYetValid ? 'Not valid yet' : '' },
    { label: 'Valid until', value: c.expired ? `${c.validUntil} (expired)` : c.validUntil, danger: !!c.expired },
  ];
  if (c.key) rows.push({ label: 'Key', value: c.key });
  rows.push({ label: 'Serial number', value: c.serial, mono: true, copy: true });
  rows.push({ label: 'SHA-256 fingerprint', value: c.sha256, mono: true, copy: true });
  return rows;
}

// pairs splits hex in colon pairs into its pairs, each with its colon, so a shell can let a
// line break only between pairs (<wbr> after each), never inside one.
export function pairs(hex) {
  return hex.split(':').map((p, i, a) => (i < a.length - 1 ? `${p}:` : p));
}

// namesShown is how many of a certificate's names show before "and N more".
export const namesShown = 4;

// certificateText is the whole certificate as text, for Copy all: each certificate of the
// chain, its rows and names, as a person would paste it into a message.
export function certificateText(cert, host) {
  const out = [];
  if (host) out.push(`Certificate of ${host}${cert.valid ? '' : `: not valid, ${cert.problem}`}`, '');
  cert.chain.forEach((c, i) => {
    out.push(i === 0 ? c.name : `${i === cert.chain.length - 1 && c.name === c.issuerName ? 'Root' : 'Issuer'}: ${c.name}`);
    for (const f of certificateFields(c)) out.push(`  ${f.label}: ${f.value}${f.sub ? `, ${f.sub}` : ''}`);
    if (c.names?.length) out.push(`  Names: ${c.names.join(', ')}`);
    out.push('');
  });
  return out.join('\n').trim();
}

// copyText puts text on the clipboard, through Go (a shell page's own write needs a click).
export function copyText(text) {
  send({ t: 'copyText', text });
}
