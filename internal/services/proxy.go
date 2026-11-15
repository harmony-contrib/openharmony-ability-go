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
type PACResolver interface {
	ResolveSystemProxy(target string) (string, error)
}

// SystemProxyForURL is the compatibility hook for http.Transport.Proxy.
// Use SystemProxyCandidates with ProxyTransport to retain ordered failover.
func SystemProxyForURL(native NetworkProxy, target *url.URL) (*url.URL, error) {
	candidates, err := SystemProxyCandidates(native, target)
	if err != nil {
		return nil, err
	}
	return candidates[0], nil
}

// SystemProxyCandidates preserves every PAC endpoint and explicit DIRECT entry.
// An invalid or unsupported directive rejects the policy rather than bypassing it.
func SystemProxyCandidates(native NetworkProxy, target *url.URL) ([]*url.URL, error) {
	config, err := native.SystemProxy()
	if err != nil {
		return nil, err
	}
	if config.PAC == "" {
		p, err := config.ForURL(target)
		return []*url.URL{p}, err
	}
	if target == nil || target.Hostname() == "" || (target.Scheme != "http" && target.Scheme != "https") {
		return nil, fmt.Errorf("ability: invalid proxy target")
	}
	resolver, ok := native.(PACResolver)
	if !ok {
		return nil, fmt.Errorf("%w: PAC proxy evaluation", host.ErrUnsupported)
	}
	directives, err := resolver.ResolveSystemProxy(target.String())
	if err != nil {
		return nil, err
	}
	return ParsePACCandidates(directives)
}

func ParsePACCandidates(directives string) ([]*url.URL, error) {
	var result []*url.URL
	parts := strings.Split(strings.TrimSpace(directives), ";")
	for i, part := range parts {
		if strings.TrimSpace(part) == "" && i == len(parts)-1 && len(result) > 0 {
			break
		}
		p, err := parsePACDirective(part)
		if err != nil {
			return nil, err
		}
		result = append(result, p)
	}
	return result, nil
}

func ParsePACResult(directives string) (*url.URL, error) {
	candidates, err := ParsePACCandidates(directives)
	if err != nil {
		return nil, err
	}
	return candidates[0], nil
}
func parsePACDirective(first string) (*url.URL, error) {
	fields := strings.Fields(first)
	if len(fields) == 1 && strings.EqualFold(fields[0], "DIRECT") {
		return nil, nil
	}
	if len(fields) != 2 {
		return nil, fmt.Errorf("ability: invalid PAC result")
	}
	var scheme string
	switch strings.ToUpper(fields[0]) {
	case "PROXY", "HTTP":
		scheme = "http"
	case "HTTPS":
		scheme = "https"
	case "SOCKS", "SOCKS5":
		scheme = "socks5"
	default:
		return nil, fmt.Errorf("%w: PAC directive %s", host.ErrUnsupported, fields[0])
	}
	hostname, port, err := net.SplitHostPort(fields[1])
	number, parseErr := strconv.Atoi(port)
	if err != nil || parseErr != nil || number < 1 || number > 65535 || hostname == "" || strings.ContainsAny(hostname, "/@?#\\ \t\r\n") {
		return nil, fmt.Errorf("ability: invalid PAC endpoint")
	}
	return &url.URL{Scheme: scheme, Host: net.JoinHostPort(hostname, port)}, nil
}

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
