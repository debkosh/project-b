//go:build extensions

package chromeapi

import (
	"net/url"
	"strings"
)

// matchURL says whether an address matches one of Chrome's match patterns:
// "<all_urls>", or scheme://host/path, where the scheme may be * (http or https), the host
// * or *.domain, with an optional :port or :*, and the path a glob over path and query.
// https://developer.chrome.com/docs/extensions/develop/concepts/match-patterns
func matchURL(pattern, address string) bool {
	u, err := url.Parse(address)
	if err != nil || u.Scheme == "" {
		return false
	}
	if pattern == "<all_urls>" {
		return allURLsSchemes[u.Scheme]
	}
	scheme, rest, ok := strings.Cut(pattern, "://")
	if !ok {
		return false
	}
	switch {
	case scheme == "*":
		if u.Scheme != "http" && u.Scheme != "https" {
			return false
		}
	case scheme != u.Scheme:
		return false
	}
	host, path, ok := strings.Cut(rest, "/")
	if !ok {
		return false
	}
	if scheme != "file" && !matchHost(host, u) {
		return false
	}
	p := u.EscapedPath()
	if p == "" {
		p = "/"
	}
	if u.RawQuery != "" {
		p += "?" + u.RawQuery
	}
	return glob("/"+path, p, false)
}

// validPattern says whether a match pattern is one: a scheme, a host whose only * is all of it
// or its first part, and a path.
func validPattern(pattern string) bool {
	if pattern == "<all_urls>" {
		return true
	}
	scheme, rest, ok := strings.Cut(pattern, "://")
	host, _, path := strings.Cut(rest, "/")
	if !ok || !path || scheme != "*" && strings.Trim(scheme, "abcdefghijklmnopqrstuvwxyz-") != "" || scheme == "" {
		return false
	}
	if scheme == "file" {
		return true
	}
	name, port, hasPort := strings.Cut(host, ":")
	if name != "*" {
		name = strings.TrimPrefix(name, "*.")
	} else {
		name = "any"
	}
	return name != "" && !strings.Contains(name, "*") && (!hasPort || port == "*" || port != "" && strings.Trim(port, "0123456789") == "")
}

// matchSite says whether an address is on the site a match pattern names: a permission for a
// site is for all of it, whatever path its pattern has.
func matchSite(pattern, address string) bool {
	if scheme, rest, ok := strings.Cut(pattern, "://"); ok {
		host, _, _ := strings.Cut(rest, "/")
		pattern = scheme + "://" + host + "/*"
	}
	return matchURL(pattern, address)
}

var allURLsSchemes = map[string]bool{"http": true, "https": true, "ws": true, "wss": true, "file": true, "ftp": true}

func matchHost(pattern string, u *url.URL) bool {
	host, port, hasPort := strings.Cut(pattern, ":")
	if hasPort && port != "*" && port != u.Port() {
		return false
	}
	name := strings.ToLower(u.Hostname())
	host = strings.ToLower(host)
	switch {
	case host == "*":
		return name != ""
	case strings.HasPrefix(host, "*."):
		domain := host[2:]
		return name == domain || strings.HasSuffix(name, "."+domain)
	}
	return name == host
}

// matchTitle says whether a title matches a pattern of * and ?, as Chrome's
// base::MatchPattern does: case matters, and \ makes the next character plain.
func matchTitle(pattern, title string) bool {
	return glob(pattern, title, true)
}

// glob matches s against a pattern where * is any run of characters, and, when
// question is set, ? any one and \ escapes.
func glob(pattern, s string, question bool) bool {
	p, t := []rune(pattern), []rune(s)
	star, mark := -1, 0
	i, j := 0, 0
	for j < len(t) {
		switch {
		case i < len(p) && p[i] == '*':
			star, mark = i, j
			i++
			continue
		case i < len(p) && question && p[i] == '\\' && i+1 < len(p) && p[i+1] == t[j]:
			i += 2
			j++
			continue
		case i < len(p) && (p[i] == t[j] && !(question && p[i] == '\\') || question && p[i] == '?'):
			i++
			j++
			continue
		case star >= 0:
			i = star + 1
			mark++
			j = mark
			continue
		}
		return false
	}
	for i < len(p) && p[i] == '*' {
		i++
	}
	return i == len(p)
}
