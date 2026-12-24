// What the Downloads page says of a download, in either layout (docs/daily-driver.md).

import { hostName } from '@/names.js';

// A size as a phone or Finder gives it: 1000 to a kilobyte, one decimal place under ten.
export function size(n) {
  if (n < 1000) return `${n} B`;
  for (const [unit, by] of [['KB', 1e3], ['MB', 1e6], ['GB', 1e9], ['TB', 1e12]]) {
    const v = n / by;
    if (v < 1000 || unit === 'TB') return `${v < 10 ? +v.toFixed(1) : Math.round(v)} ${unit}`;
  }
}

// Why one failed, in plain words, from the engine's reason.
const failedWords = {
  connection: 'Failed: the connection stopped',
  server: 'Failed: the server refused it',
  disk: 'Failed: not enough disk space',
  // A streamed video that can't be saved (docs/video-streams.md).
  live: "Failed: live videos can't be saved yet",
  protected: 'Failed: this video is protected',
  format: "Failed: this video's format can't be saved yet",
  refused: "Failed: part of this video is at an address that can't be fetched",
  empty: 'Failed: this video has nothing in it to save',
  // Its server answered 403 or 410: the token in its address has run out.
  expired: 'Failed: link expired, reload the page',
};

export const hostOf = (u) => {
  try {
    return hostName(u).replace(/^www\./, '');
  } catch {
    return '';
  }
};

// A queued one's line, Waiting: it starts by itself once another from its site finishes.
export const queuedWords = (d) => `Waiting: starts when another from ${hostOf(d.url) || 'its site'} finishes`;

// What one whose network went waits for (Go's waitsFor), as the download bar and a phone's
// notification say it too (core/app/downloads.go).
const waitingFor = { wifi: 'Waiting for Wi-Fi', network: 'Waiting for network' };

// The time left at a speed, in Chrome's words, as a phone's notification has it: "5 secs
// left", "1 min left", "2 hours left".
export function left(secs) {
  secs = Math.max(1, Math.round(secs));
  if (secs < 60) return `${secs} ${secs === 1 ? 'sec' : 'secs'} left`;
  const mins = Math.round(secs / 60);
  if (mins < 60) return `${mins} ${mins === 1 ? 'min' : 'mins'} left`;
  const hours = Math.round(secs / 3600);
  if (hours < 24) return `${hours} ${hours === 1 ? 'hour' : 'hours'} left`;
  const days = Math.round(secs / 86400);
  return `${days} ${days === 1 ? 'day' : 'days'} left`;
}

// The line under a download's name: how far it has got, its size and where it came from,
// or why it stopped.
export function status(d) {
  // One waiting for its site's running downloads to make room (docs/daily-driver.md, "Queued").
  if (d.queued) return queuedWords(d);
  switch (d.state) {
    case 'progress': {
      const got = d.total > 0 ? `${size(d.received)} of ${size(d.total)}` : size(d.received);
      if (d.paused) return `Paused · ${got}`;
      if (d.waitsFor) return `${waitingFor[d.waitsFor]} · ${got}`;
      // Running, its speed first and its time left last, as Chrome's page says them, once
      // Go has measured a speed (core/downloads/speed.go).
      if (!(d.speed > 0)) return got;
      return [`${size(d.speed)}/s`, got, d.total > d.received ? left((d.total - d.received) / d.speed) : ''].filter(Boolean).join(' · ');
    }
    case 'done':
      return [d.total > 0 ? size(d.total) : 'Done', d.url ? hostOf(d.url) : d.from].filter(Boolean).join(' · ');
    case 'cancelled':
      return 'Cancelled';
    default:
      // A dangerous site's, which Go refused, says so in its words (docs/blocking.md).
      return d.stopped ? `Stopped: ${d.stopped}` : failedWords[d.reason] || 'Failed';
  }
}
