// A site's name under its tile on a new tab (docs/design-system.md, On a phone): its host,
// without www. as siteHost gives it, less its last part, bank for bank.example; where two
// would read alike, as example.com and example.org, both keep the whole host. hosts is the
// tiles' hosts in their order; the names come back in that order.
export function siteNames(hosts) {
  const short = hosts.map((h) => (h.includes('.') ? h.slice(0, h.lastIndexOf('.')) : h));
  return hosts.map((h, i) => (short.filter((n) => n === short[i]).length > 1 ? h : short[i]));
}
