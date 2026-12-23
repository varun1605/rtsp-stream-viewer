package stream

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
)

var (
	ErrInvalidRTSPURL       = errors.New("invalid RTSP URL")
	ErrRTSPSourceNotAllowed = errors.New("RTSP source is not allowed")
)

type URLPolicy struct {
	environment    string
	allowedSources map[string]struct{}
	allowedPaths   map[string]struct{}
}

func NewURLPolicy(environment string, allowedEndpoints []string) (URLPolicy, error) {
	return NewURLPolicyWithPaths(environment, allowedEndpoints, nil)
}

func NewURLPolicyWithPaths(environment string, allowedEndpoints, allowedPaths []string) (URLPolicy, error) {
	policy := URLPolicy{
		environment:    strings.ToLower(environment),
		allowedSources: make(map[string]struct{}, len(allowedEndpoints)),
		allowedPaths:   make(map[string]struct{}, len(allowedPaths)),
	}
	if policy.environment != "development" && policy.environment != "production" {
		return URLPolicy{}, fmt.Errorf("unsupported application environment")
	}
	for _, endpoint := range allowedEndpoints {
		normalized, err := normalizeEndpoint(endpoint)
		if err != nil {
			return URLPolicy{}, fmt.Errorf("invalid RTSP allowlist endpoint: %w", err)
		}
		policy.allowedSources[normalized] = struct{}{}
	}
	for _, path := range allowedPaths {
		if !strings.HasPrefix(path, "/") || path != strings.TrimSpace(path) ||
			path != strings.TrimRight(path, "/") || strings.ContainsAny(path, "?#\\") || path == "/" {
			return URLPolicy{}, fmt.Errorf("RTSP allowlist paths must be exact absolute paths")
		}
		policy.allowedPaths[path] = struct{}{}
	}
	return policy, nil
}

func (p URLPolicy) Validate(raw string) (string, error) {
	if raw == "" || strings.TrimSpace(raw) != raw || strings.ContainsAny(raw, "\r\n\\") {
		return "", ErrInvalidRTSPURL
	}

	parsed, err := url.Parse(raw)
	if err != nil || parsed.Opaque != "" || parsed.Host == "" || parsed.Hostname() == "" {
		return "", ErrInvalidRTSPURL
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "rtsp" && scheme != "rtsps" {
		return "", ErrInvalidRTSPURL
	}
	if parsed.Fragment != "" || parsed.RawFragment != "" {
		return "", ErrInvalidRTSPURL
	}
	if portText := parsed.Port(); portText != "" {
		port, err := strconv.Atoi(portText)
		if err != nil || port < 1 || port > 65535 {
			return "", ErrInvalidRTSPURL
		}
	}

	if p.environment == "development" {
		if scheme != "rtsp" || parsed.User != nil || parsed.RawQuery != "" ||
			parsed.Port() != "8554" || !isLoopbackHost(parsed.Hostname()) ||
			!isLocalCameraPath(parsed.Path) {
			return "", ErrRTSPSourceNotAllowed
		}
		return parsed.String(), nil
	}

	if parsed.Port() == "" {
		return "", ErrRTSPSourceNotAllowed
	}
	port, _ := strconv.Atoi(parsed.Port())
	ip := net.ParseIP(parsed.Hostname())
	if ip == nil {
		return "", ErrRTSPSourceNotAllowed
	}
	endpoint := net.JoinHostPort(ip.String(), strconv.Itoa(port))
	if _, ok := p.allowedSources[endpoint]; !ok {
		return "", ErrRTSPSourceNotAllowed
	}
	if len(p.allowedPaths) > 0 {
		if scheme != "rtsp" || parsed.User != nil || parsed.RawQuery != "" || parsed.ForceQuery {
			return "", ErrRTSPSourceNotAllowed
		}
		if _, ok := p.allowedPaths[parsed.Path]; !ok {
			return "", ErrRTSPSourceNotAllowed
		}
	}
	parsed.Scheme = scheme
	parsed.Host = endpoint
	parsed.RawPath = ""
	return parsed.String(), nil
}

func normalizeEndpoint(endpoint string) (string, error) {
	host, portText, err := net.SplitHostPort(endpoint)
	if err != nil {
		return "", err
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return "", errors.New("allowlist entries must use literal IP addresses")
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port < 1 || port > 65535 {
		return "", errors.New("allowlist port must be between 1 and 65535")
	}
	return net.JoinHostPort(ip.String(), strconv.Itoa(port)), nil
}

func isLoopbackHost(host string) bool {
	return strings.EqualFold(host, "localhost") || (net.ParseIP(host) != nil && net.ParseIP(host).IsLoopback())
}

func isLocalCameraPath(path string) bool {
	switch path {
	case "/camera1", "/camera2", "/camera3":
		return true
	default:
		return false
	}
}
