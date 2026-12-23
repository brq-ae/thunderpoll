// Package config reads the few settings the app needs from the environment.
package config

import (
	"errors"
	"fmt"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
)

// Port is where the app listens when a proxy or tunnel handles HTTPS.
const Port = "12103"

type Config struct {
	Domain      string
	BehindProxy bool
	Dev         bool
	DataDir     string
	Listen      string
	// Proxies are the addresses the app answers behind a proxy, and whose note
	// about a visitor's own address it believes. Behind a proxy it defaults
	// to private networks.
	Proxies []netip.Prefix
}

// cloudflare is where Cloudflare's servers connect from, as it publishes at
// https://www.cloudflare.com/ips/.
var cloudflare = []string{
	"173.245.48.0/20", "103.21.244.0/22", "103.22.200.0/22", "103.31.4.0/22", "141.101.64.0/18",
	"108.162.192.0/18", "190.93.240.0/20", "188.114.96.0/20", "197.234.240.0/22", "198.41.128.0/17",
	"162.158.0.0/15", "104.16.0.0/13", "104.24.0.0/14", "172.64.0.0/13", "131.0.72.0/22",
	"2400:cb00::/32", "2606:4700::/32", "2803:f800::/32", "2405:b500::/32", "2405:8100::/32",
	"2a06:98c0::/29", "2c0f:f248::/32",
}

// private covers a proxy on the same machine or network, such as Caddy, Nginx,
// a Docker network or a Cloudflare Tunnel.
var private = []string{"127.0.0.0/8", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "::1/128", "fc00::/7"}

// proxies reads TRUSTED_PROXIES: "private", "cloudflare", addresses and
// ranges, separated by commas.
func proxies(text string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, part := range strings.Split(text, ",") {
		part = strings.ToLower(strings.TrimSpace(part))
		list := []string{part}
		switch part {
		case "":
			continue
		case "cloudflare":
			list = cloudflare
		case "private":
			list = private
		}
		for _, item := range list {
			p, err := netip.ParsePrefix(item)
			if err != nil {
				a, err2 := netip.ParseAddr(item)
				if err2 != nil {
					return nil, fmt.Errorf("TRUSTED_PROXIES: %q is not an address, a range, private or cloudflare", item)
				}
				p = netip.PrefixFrom(a, a.BitLen())
			}
			out = append(out, p.Masked())
		}
	}
	return out, nil
}

var domainPattern = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z0-9-]{2,63}$`)

func Load(get func(string) string) (Config, error) {
	c := Config{DataDir: get("DATA_DIR")}
	if c.DataDir == "" {
		c.DataDir = "data"
	}
	var err error
	if c.Dev, err = flag(get, "DEV"); err != nil {
		return c, err
	}
	if c.BehindProxy, err = flag(get, "BEHIND_PROXY"); err != nil {
		return c, err
	}
	if c.Proxies, err = proxies(get("TRUSTED_PROXIES")); err != nil {
		return c, err
	}
	// Behind a proxy the app answers only its proxy. Without a list, that is
	// one on the same machine or network: never the open internet.
	if c.BehindProxy && len(c.Proxies) == 0 {
		c.Proxies, _ = proxies("private")
	}
	if c.Dev {
		// Local machine only, so plain HTTP never reaches a network.
		c.Domain, c.Listen = "localhost", "127.0.0.1:"+Port
		return c, nil
	}
	// People often paste the whole address, so accept it.
	d := strings.ToLower(strings.TrimSpace(get("DOMAIN")))
	d = strings.TrimSuffix(strings.TrimPrefix(d, "https://"), "/")
	if d == "" {
		return c, errors.New("set DOMAIN to your web address, for example quiz.example.com")
	}
	if len(d) > 253 || !domainPattern.MatchString(d) {
		return c, fmt.Errorf("DOMAIN %q is not a web address like quiz.example.com", d)
	}
	c.Domain = d
	if !c.BehindProxy {
		return c, errors.New("automatic HTTPS is not ready yet; run behind a proxy or tunnel with BEHIND_PROXY=true")
	}
	c.Listen = ":" + Port
	return c, nil
}

func (c Config) URL() string {
	if c.Dev {
		return "http://localhost:" + Port
	}
	return "https://" + c.Domain
}

func flag(get func(string) string, name string) (bool, error) {
	v := strings.TrimSpace(get(name))
	if v == "" {
		return false, nil
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return false, fmt.Errorf("%s must be true or false, not %q", name, v)
	}
	return b, nil
}
