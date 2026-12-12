package types

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNormalizeHost(t *testing.T) {
	cases := map[string]string{
		"Accounts.Google.com":   "accounts.google.com",
		"github.com:443":        "github.com",
		"example.com.":          "example.com",
		"[::1]:8080":            "::1",
		"192.0.2.1":             "192.0.2.1",
		" login.example.co.uk ": "login.example.co.uk",
	}
	for in, want := range cases {
		got, err := NormalizeHost(in)
		require.NoError(t, err, in)
		assert.Equal(t, want, got, in)
	}
	for _, bad := range []string{
		"", "https://github.com", "*.github.com", "git hub.com", "a/b", "-bad.com",
		"127.1", "192.0.2.01", "0177.0.0.1", "2130706433", "0x7f000001",
	} {
		_, err := NormalizeHost(bad)
		assert.Error(t, err, bad)
	}
	_, err := NormalizeHost("https://user:s3cret@github.com/a")
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "s3cret")
}

func TestNormalizeDomainsKeepsSiteFirstAndCaps(t *testing.T) {
	got, err := NormalizeDomains("github.com", []string{"GitHub.com", "api.github.com"})
	require.NoError(t, err)
	assert.Equal(t, []string{"github.com", "api.github.com"}, got)
	_, err = NormalizeDomains("a.com", []string{"b.com", "c.com", "d.com", "e.com", "f.com"})
	assert.Error(t, err, "six hosts exceed the cap")
}

func TestCheckSameSite(t *testing.T) {
	for site, domains := range map[string][]string{
		"accounts.google.com": {"accounts.google.com", "google.com", "mail.google.com"},
		"login.example.co.uk": {"example.co.uk", "sso.example.co.uk"},
		"me.github.io":        {"me.github.io", "api.me.github.io"},
		"192.0.2.1":           {"192.0.2.1"},
		"intranet":            {"intranet"},
	} {
		assert.NoError(t, CheckSameSite(site, domains), site)
	}
	for _, c := range [][2]string{
		{"github.com", "evil.com"},
		{"github.com", "github.com.evil.com"},
		{"login.example.co.uk", "evil.co.uk"},
		{"me.github.io", "attacker.github.io"},
		{"192.0.2.1", "192.0.2.2"},
		{"intranet", "other"},
	} {
		assert.Error(t, CheckSameSite(c[0], []string{c[0], c[1]}), "%s + %s", c[0], c[1])
	}
}
