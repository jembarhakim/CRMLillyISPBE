package network

import "context"

// IsolateTarget describes the subscriber endpoint attributes to isolate or restore.
type IsolateTarget struct {
	CustomerID        string `json:"customer_id"`
	IPAddress         string `json:"ip_address,omitempty"`
	MACAddress        string `json:"mac_address,omitempty"`
	PPPoEUsername     string `json:"pppoe_username,omitempty"`
	AddressList       string `json:"address_list,omitempty"`
	PPPProfile        string `json:"ppp_profile,omitempty"`
	RestorePPPProfile string `json:"restore_ppp_profile,omitempty"`
	Comment           string `json:"comment,omitempty"`
}

// ActiveSession represents an active Hotspot or PPPoE subscriber session.
type ActiveSession struct {
	Username   string `json:"username"`
	Address    string `json:"address"`
	MACAddress string `json:"mac_address,omitempty"`
	Uptime     string `json:"uptime,omitempty"`
	Source     string `json:"source"`
}

// DHCPLeaseBinding defines a static DHCP lease to upsert on the router.
type DHCPLeaseBinding struct {
	Address    string `json:"address"`
	MACAddress string `json:"mac_address"`
	Server     string `json:"server,omitempty"`
	Comment    string `json:"comment,omitempty"`
}

// RouterController abstracts router/AAA enforcement operations across MikroTik & RADIUS (NET-01).
type RouterController interface {
	Vendor() string
	Isolate(ctx context.Context, target IsolateTarget) error
	Unisolate(ctx context.Context, target IsolateTarget) error
	GetActiveSessions(ctx context.Context) ([]ActiveSession, error)
	BindDHCPLease(ctx context.Context, binding DHCPLeaseBinding) error
	Ping(ctx context.Context, address string) (bool, error)
	Close() error
}
