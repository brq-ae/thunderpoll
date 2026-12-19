package config

import (
	"strings"
	"testing"
)

func TestLoad(t *testing.T) {
	cases := []struct {
		name, url, listen, err string
		env                    map[string]string
	}{
		{name: "proxy", env: map[string]string{"DOMAIN": "quiz.example.com", "BEHIND_PROXY": "true"}, url: "https://quiz.example.com", listen: ":12103"},
		{name: "pasted address", env: map[string]string{"DOMAIN": " https://Quiz.Example.com/ ", "BEHIND_PROXY": "true"}, url: "https://quiz.example.com", listen: ":12103"},
		{name: "dev stays on this machine", env: map[string]string{"DEV": "true"}, url: "http://localhost:12103", listen: "127.0.0.1:12103"},
		{name: "missing domain", env: map[string]string{"BEHIND_PROXY": "true"}, err: "set DOMAIN"},
		{name: "plain http address", env: map[string]string{"DOMAIN": "http://quiz.example.com", "BEHIND_PROXY": "true"}, err: "not a web address"},
		{name: "path in domain", env: map[string]string{"DOMAIN": "example.com/quiz", "BEHIND_PROXY": "true"}, err: "not a web address"},
		{name: "unclear flag", env: map[string]string{"DOMAIN": "quiz.example.com", "BEHIND_PROXY": "yes please"}, err: "must be true or false"},
		{name: "no proxy", env: map[string]string{"DOMAIN": "quiz.example.com"}, err: "BEHIND_PROXY=true"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := Load(func(k string) string { return c.env[k] })
			if c.err != "" {
				if err == nil || !strings.Contains(err.Error(), c.err) {
					t.Fatalf("error = %v, want it to mention %q", err, c.err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.URL() != c.url || got.Listen != c.listen {
				t.Fatalf("got %q on %q, want %q on %q", got.URL(), got.Listen, c.url, c.listen)
			}
		})
	}
}
