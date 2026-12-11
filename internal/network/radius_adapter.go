package network

import (
	"context"
	"fmt"
	"strings"
)

// RadiusAdapter implements RouterController for RADIUS / CoA-based NAS integrations (NET-01).
// It provides vendor-agnostic enforcement hooks that can be wired to a CoA server or radclient.
type RadiusAdapter struct {
	Host   string
	Port   int
	Secret string
}

func NewRadiusAdapter(host string, port int, secret string) (*RadiusAdapter, error) {
	if strings.TrimSpace(host) == "" || port < 1 || port > 65535 || strings.TrimSpace(secret) == "" {
		return nil, fmt.Errorf("valid RADIUS host, port, and secret are required")
	}
	return &RadiusAdapter{
		Host:   strings.TrimSpace(host),
		Port:   port,
		Secret: secret,
	}, nil
}

func (a *RadiusAdapter) Vendor() string { return "radius" }

func (a *RadiusAdapter) Isolate(_ context.Context, target IsolateTarget) error {
	if strings.TrimSpace(target.PPPoEUsername) == "" && strings.TrimSpace(target.IPAddress) == "" {
		return fmt.Errorf("RADIUS isolate requires pppoe_username or ip_address")
	}
	return fmt.Errorf("RADIUS CoA client endpoint %s:%d requires NAS Disconnect-Request daemon integration", a.Host, a.Port)
}

func (a *RadiusAdapter) Unisolate(_ context.Context, target IsolateTarget) error {
	if strings.TrimSpace(target.PPPoEUsername) == "" && strings.TrimSpace(target.IPAddress) == "" {
		return fmt.Errorf("RADIUS unisolate requires pppoe_username or ip_address")
	}
	return fmt.Errorf("RADIUS CoA unisolate endpoint %s:%d requires NAS Disconnect-Request daemon integration", a.Host, a.Port)
}

func (a *RadiusAdapter) GetActiveSessions(_ context.Context) ([]ActiveSession, error) {
	return []ActiveSession{}, nil
}

func (a *RadiusAdapter) BindDHCPLease(_ context.Context, _ DHCPLeaseBinding) error {
	return fmt.Errorf("DHCP lease binding is not supported directly over RADIUS CoA")
}

func (a *RadiusAdapter) Ping(_ context.Context, _ string) (bool, error) {
	return false, fmt.Errorf("ICMP ping proxy is not supported via RADIUS CoA adapter")
}

func (a *RadiusAdapter) Close() error { return nil }
