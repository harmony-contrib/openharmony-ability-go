package services

import (
	"fmt"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"net"
	"net/url"
	"path"
	"strconv"
	"strings"
)

type ProxyConfig struct {
	Host       string
	Port       int
	Exclusions []string
	PAC        string
}
type NetworkProxy interface{ SystemProxy() (ProxyConfig, error) }

func (p ProxyConfig) ForURL(target *url.URL) (*url.URL, error) {
	if target == nil || target.Hostname() == "" || target.Scheme != "http" && target.Scheme != "https" {
		return nil, fmt.Errorf("ability: invalid proxy target")
	}
	if p.PAC != "" {
		return nil, fmt.Errorf("%w: PAC proxy evaluation", host.ErrUnsupported)
	}
	if p.Host == "" {
		return nil, nil
	}
	if p.Port <= 0 || p.Port > 65535 || strings.ContainsAny(p.Host, "/@?# \t\r\n") {
		return nil, fmt.Errorf("ability: invalid system proxy")
	}
	hostname := strings.ToLower(strings.TrimSuffix(target.Hostname(), "."))
	for _, exclusion := range p.Exclusions {
		exclusion = strings.ToLower(strings.TrimSpace(exclusion))
		if exclusion == "" {
			continue
		}
		if exclusion == "<local>" && !strings.Contains(hostname, ".") && net.ParseIP(hostname) == nil {
			return nil, nil
		}
		if _, network, err := net.ParseCIDR(exclusion); err == nil {
			if network.Contains(net.ParseIP(hostname)) {
				return nil, nil
			}
			continue
		}
		if strings.HasPrefix(exclusion, ".") {
			if hostname == exclusion[1:] || strings.HasSuffix(hostname, exclusion) {
				return nil, nil
			}
			continue
		}
		match, err := path.Match(exclusion, hostname)
		if err != nil {
			return nil, fmt.Errorf("ability: invalid proxy exclusion: %w", err)
		}
		if match {
			return nil, nil
		}
	}
	return &url.URL{Scheme: "http", Host: net.JoinHostPort(strings.Trim(p.Host, "[]"), strconv.Itoa(p.Port))}, nil
}
