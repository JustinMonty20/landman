// Package enformion sends explicit searches to Enformion. It does not normalize provider data.
package enformion

import (
	"errors"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	defaultBaseURL                = "https://devapi.enformion.com"
	defaultTimeout                = 10 * time.Second
	defaultMaxResponseBytes int64 = 1 << 20
)

var ErrDisabled = errors.New("enformion is disabled")

// Config is server-only. Empty credentials leave searches disabled.
type Config struct {
	BaseURL          string
	APName           string
	APPassword       string
	ClientSessionID  string
	Timeout          time.Duration
	MaxResponseBytes int64
}

// LoadConfig reads server settings without contacting Enformion.
func LoadConfig(getenv func(string) string) (Config, error) {
	c := Config{
		BaseURL:          strings.TrimSpace(getenv("ENFORMION_BASE_URL")),
		APName:           getenv("ENFORMION_AP_NAME"),
		APPassword:       getenv("ENFORMION_AP_PASSWORD"),
		ClientSessionID:  getenv("ENFORMION_CLIENT_SESSION_ID"),
		Timeout:          defaultTimeout,
		MaxResponseBytes: defaultMaxResponseBytes,
	}
	if c.BaseURL == "" {
		c.BaseURL = defaultBaseURL
	}
	if v := strings.TrimSpace(getenv("ENFORMION_TIMEOUT")); v != "" {
		var err error
		c.Timeout, err = time.ParseDuration(v)
		if err != nil {
			return Config{}, errors.New("invalid ENFORMION_TIMEOUT")
		}
	}
	if v := strings.TrimSpace(getenv("ENFORMION_MAX_RESPONSE_BYTES")); v != "" {
		var err error
		c.MaxResponseBytes, err = strconv.ParseInt(v, 10, 64)
		if err != nil {
			return Config{}, errors.New("invalid ENFORMION_MAX_RESPONSE_BYTES")
		}
	}
	return c, c.validate()
}

func (c Config) validate() error {
	if c.Timeout < 0 || c.Timeout > time.Minute || c.MaxResponseBytes < 0 || c.MaxResponseBytes > 4<<20 {
		return errors.New("invalid Enformion timeout or response limit")
	}
	for _, v := range []string{c.APName, c.APPassword, c.ClientSessionID} {
		if strings.IndexFunc(v, func(r rune) bool { return r < 0x20 || r == 0x7f }) >= 0 {
			return errors.New("invalid Enformion header value")
		}
	}
	if (c.APName == "") != (c.APPassword == "") || (c.APName != "" && (placeholder(c.APName) || placeholder(c.APPassword))) {
		return errors.New("enformion credentials are incomplete or placeholders")
	}
	u, err := url.Parse(c.BaseURL)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.Path != "" || u.Opaque != "" || u.RawFragment != "" {
		return errors.New("invalid ENFORMION_BASE_URL")
	}
	ip := net.ParseIP(u.Hostname())
	loopback := (ip != nil && ip.IsLoopback()) || strings.EqualFold(u.Hostname(), "localhost")
	if u.Scheme != "https" && !(u.Scheme == "http" && loopback) {
		return errors.New("enformion requires HTTPS except on loopback")
	}
	return nil
}

func placeholder(v string) bool {
	s := strings.ToLower(strings.TrimSpace(v))
	return s == "" || s == "dummy" || s == "placeholder" || s == "changeme" || s == "your-ap-name" || s == "your-ap-password" || (strings.HasPrefix(s, "<") && strings.HasSuffix(s, ">"))
}
