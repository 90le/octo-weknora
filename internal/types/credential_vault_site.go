package types

import (
	"errors"
	"fmt"
	"net"
	"regexp"
	"strings"

	"golang.org/x/net/publicsuffix"
)

// Only a display label and its associated sites are kept. There is no
// browser sign-in prompt or password form.
const (
	CredentialVaultMaxDomains  = 5
	CredentialVaultMaxLabelLen = 256
)

var (
	errInvalidHost   = errors.New("expected a host such as accounts.example.com without a scheme, path or wildcard")
	hostLabelPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
)

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// NormalizeHost lowercases a host name or IP and drops a port and a trailing
// dot. URLs, paths and wildcards are rejected.
func NormalizeHost(raw string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return "", errors.New("host is required")
	}
	if strings.ContainsAny(s, "/*@ \t") {
		return "", errInvalidHost
	}
	if h, _, err := net.SplitHostPort(s); err == nil {
		s = h
	}
	s = strings.TrimSuffix(strings.TrimSuffix(strings.TrimPrefix(s, "["), "]"), ".")
	if ip := net.ParseIP(s); ip != nil {
		return ip.String(), nil
	}
	if len(s) > 253 {
		return "", errInvalidHost
	}
	labels := strings.Split(s, ".")
	last := labels[len(labels)-1]
	if isAllDigits(last) || strings.HasPrefix(last, "0x") {
		return "", errInvalidHost
	}
	for _, label := range labels {
		if !hostLabelPattern.MatchString(label) {
			return "", errInvalidHost
		}
	}
	return s, nil
}

// NormalizeDomains returns site followed by the other distinct hosts.
func NormalizeDomains(site string, domains []string) ([]string, error) {
	out := []string{site}
	seen := map[string]bool{site: true}
	for _, d := range domains {
		h, err := NormalizeHost(d)
		if err != nil {
			return nil, err
		}
		if !seen[h] {
			seen[h] = true
			out = append(out, h)
		}
	}
	if len(out) > CredentialVaultMaxDomains {
		return nil, fmt.Errorf("at most %d domains", CredentialVaultMaxDomains)
	}
	return out, nil
}

// CheckSameSite requires every domain to share the registrable domain
// (eTLD+1, private suffixes included) of site. An IP or a name without one,
// such as an intranet host, only admits itself.
func CheckSameSite(site string, domains []string) error {
	base, err := publicsuffix.EffectiveTLDPlusOne(site)
	if err != nil || net.ParseIP(site) != nil {
		base = ""
	}
	for _, d := range domains {
		if d == site {
			continue
		}
		if base == "" || (d != base && !strings.HasSuffix(d, "."+base)) {
			return fmt.Errorf("domain %s is not part of %s", d, site)
		}
	}
	return nil
}
