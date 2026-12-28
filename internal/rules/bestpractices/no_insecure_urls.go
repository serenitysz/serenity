package bestpractices

import (
	"go/ast"
	"net/netip"
	"slices"
	"strings"

	"github.com/serenitysz/serenity/internal/rules"
)

// NoInsecureURLs returns the check for the address of a server that is asked without encryption. allow has
// patterns for the addresses that can be.
func NoInsecureURLs(allow []string) rules.Check {
	allowed := rules.CompilePatterns(allow)

	return func(runner *rules.Runner, node ast.Node) {
		text := node.(*ast.BasicLit).Value

		scheme, rest, ok := strings.Cut(text[1:], "://")
		if !ok || scheme != "http" && scheme != "ws" || runner.IsTest() {
			return
		}

		if url := text[1 : len(text)-1]; isRemote(host(rest)) && !allowed.Match(url) {
			runner.Report(node.Pos(), rules.Issue{ArgStr1: rules.PackContext2(url, scheme)})
		}
	}
}

// host returns that of a URL without its scheme.
func host(url string) string {
	if i := strings.IndexAny(url, "/?#\\\"` \n"); i >= 0 {
		url = url[:i]
	}

	url = url[strings.LastIndexByte(url, '@')+1:]

	if inside, ok := strings.CutPrefix(url, "["); ok { // an address of IPv6
		url, _, _ = strings.Cut(inside, "]")
		return url
	}

	url, _, _ = strings.Cut(url, ":")

	return strings.ToLower(url)
}

// isRemote reports whether a host is a server somewhere else: not this machine, one of its network, one of an
// example, nor the start of the name of a format.
func isRemote(host string) bool {
	if ip, err := netip.ParseAddr(host); err == nil {
		return ip.IsGlobalUnicast() && !ip.IsPrivate()
	}

	first, rest, hasDot := strings.Cut(host, ".")

	switch {
	case !hasDot, first == "ns", first == "schemas", first == "xmlns":
		return false
	case slices.Contains(localDomains, rest[strings.LastIndexByte(rest, '.')+1:]):
		return false
	}

	return !slices.ContainsFunc(names, func(name string) bool { return host == name || rest == name })
}

// localDomains are the ends of the names that no public server has.
var localDomains = []string{"example", "home", "internal", "invalid", "lan", "local", "localhost", "test"}

// names are the hosts of examples, and those in the names of formats, such as XML namespaces, which nobody asks.
var names = []string{
	"docs.oasis-open.org", "example.com", "example.net", "example.org", "json-schema.org", "purl.org",
	"sitemaps.org", "www.w3.org",
}
