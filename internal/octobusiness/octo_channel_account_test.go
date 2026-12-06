package octobusiness

import (
	"testing"

	"github.com/Tencent/WeKnora/internal/utils"
)

func TestOctoChannelAccountIDReadsPlainAndEncryptedValues(t *testing.T) {
	t.Setenv("SYSTEM_AES_KEY", "0123456789abcdef0123456789abcdef")
	encrypted, err := utils.EncryptAESGCM("acct-1", utils.GetAESKey())
	if err != nil {
		t.Fatalf("EncryptAESGCM: %v", err)
	}
	cases := map[string]string{
		`{"account_id":"acct-1"}`:            "acct-1",
		`{"account_id":"` + encrypted + `"}`: "acct-1",
		`{"bot_uid":"b"}`:                    "",
		`not json`:                           "",
		``:                                   "",
	}
	for stored, want := range cases {
		if got := octoChannelAccountID(stored); got != want {
			t.Errorf("octoChannelAccountID(%s) = %q, want %q", stored, got, want)
		}
	}

	// A value this deployment's key cannot open reads as unconfigured rather
	// than as ciphertext that could be mistaken for an account.
	t.Setenv("SYSTEM_AES_KEY", "ffffffffffffffffffffffffffffffff")
	if got := octoChannelAccountID(`{"account_id":"` + encrypted + `"}`); got != "" {
		t.Errorf("undecryptable account read as %q", got)
	}
}
