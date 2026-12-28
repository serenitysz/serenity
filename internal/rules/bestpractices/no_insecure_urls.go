package bestpractices

import (
	"go/ast"
	"net/netip"
	"slices"
	"strings"
	"unicode"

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

		if url := text[1 : len(text)-1]; isRemote(host(rest)) && !isPublic(rest) && !allowed.Match(url) {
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

// isRemote reports whether a host is a server somewhere else: not this machine, one of its network, nor one of
// an example.
func isRemote(host string) bool {
	if ip, err := netip.ParseAddr(host); err == nil {
		return ip.IsGlobalUnicast() && !ip.IsPrivate()
	}

	_, rest, hasDot := strings.Cut(host, ".")

	return hasDot && !slices.Contains(localDomains, rest[strings.LastIndexByte(rest, '.')+1:]) &&
		!slices.ContainsFunc(names, func(name string) bool { return host == name || rest == name })
}

// isPublic reports whether a URL says that it is the name of a format, which nobody asks for, or where to get
// something that has a signature of its own, such as a certificate.
func isPublic(url string) bool {
	isSign := func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }

	for word := range strings.FieldsFuncSeq(url, isSign) {
		if slices.Contains(publicWords, strings.ToLower(strings.TrimRight(word, "0123456789"))) { // crl3
			return true
		}
	}

	return false
}

// localDomains are the ends of the names that no public server has.
var localDomains = []string{"example", "home", "internal", "invalid", "lan", "local", "localhost", "sock", "test"}

// names are the hosts of examples, and those in the names of formats, such as XML namespaces.
var names = []string{
	"docs.oasis-open.org", "example.com", "example.net", "example.org", "oauth.net", "openid.net", "purl.org",
	"sitemaps.org", "spdx.org", "www.w3.org",
}

// publicWords are in the names of formats, or in the addresses of what a certificate authority signs.
var publicWords = []string{
	"cer", "crl", "crt", "dtd", "dtds", "namespace", "namespaces", "ns", "ocsp", "p7b", "p7c", "schema", "schemas",
	"timestamp", "wsdl", "xmlns", "xsd",
}
