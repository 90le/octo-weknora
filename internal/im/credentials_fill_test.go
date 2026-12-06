package im

import "testing"

func TestFillUnsetCredentials(t *testing.T) {
	full := `{"allowed":["u1"],"app_id":"cli_1","app_secret":"s3cret","nested":{"a":"b"}}`
	cases := []struct {
		name     string
		stored   string
		incoming string
		want     string
	}{
		{
			name:     "one field re-entered keeps the rest",
			stored:   full,
			incoming: `{"app_secret":"rotated"}`,
			want:     `{"allowed":["u1"],"app_id":"cli_1","app_secret":"rotated","nested":{"a":"b"}}`,
		},
		{
			name:     "empty members mean unchanged",
			stored:   full,
			incoming: `{"app_id":"","app_secret":null,"allowed":[],"nested":{}}`,
			want:     full,
		},
		{
			name:     "a new key is added",
			stored:   full,
			incoming: `{"token":"t"}`,
			want:     `{"allowed":["u1"],"app_id":"cli_1","app_secret":"s3cret","nested":{"a":"b"},"token":"t"}`,
		},
		{
			name:     "a stored empty value can be filled",
			stored:   `{"app_secret":""}`,
			incoming: `{"app_secret":"x"}`,
			want:     `{"app_secret":"x"}`,
		},
		{
			name:     "nothing stored yet",
			stored:   ``,
			incoming: `{"app_secret":"x"}`,
			want:     `{"app_secret":"x"}`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := FillUnsetCredentials([]byte(tc.stored), []byte(tc.incoming))
			if err != nil {
				t.Fatalf("FillUnsetCredentials: %v", err)
			}
			if string(got) != tc.want {
				t.Fatalf("FillUnsetCredentials = %s, want %s", got, tc.want)
			}
		})
	}

	for _, incoming := range []string{`"text"`, `[1]`, `null`, ``} {
		if _, err := FillUnsetCredentials([]byte(full), []byte(incoming)); err == nil {
			t.Errorf("FillUnsetCredentials(%s) accepted a non-object", incoming)
		}
	}
}
