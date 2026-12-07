// The frame colours to pick from, for Settings and the welcome. None is first: a grey frame
// with ink for the accent. Sky, the family's look, is where a profile starts: its frame is the
// family's grey, and sky its accent (core/tones, docs/onboarding.md). It took the place of
// Teal, the logo's before it, so the row still fits a phone; a teal kept shows as Custom.
// With the rest they are the frames of the design's modes: Personal, Work, Kids, Open Season and Incognito,
// with Work's blue the one the Work profile template sets, so a profile made from it shows
// a preset. Go derives every other tone from whichever is picked (core/tones).
export const framePresets = [
  { name: 'None', color: '' },
  { name: 'Sky', color: '#0ea5e9' },
  { name: 'Blue', color: '#5b7fd6' },
  { name: 'Amber', color: '#faa804' },
  { name: 'Red', color: '#d82b1f' },
  { name: 'Slate', color: '#384562' },
];
