// Package config reads the few settings the app needs from the environment.
package config

import (
	"errors"
	"fmt"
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
