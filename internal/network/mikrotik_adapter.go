package network

import (
	"context"
	"fmt"
	"strings"

	"skripsi-be/internal/services"
)

const (
	defaultIsolirAddressList = "ISOLIR"
	defaultIsolirPPPProfile  = "ISOLIR"
)

// MikroTikAdapter implements RouterController over RouterOS API with auto-reconnect.
type MikroTikAdapter struct {
	client *services.RouterOSAPI
}

func NewMikroTikAdapter(client *services.RouterOSAPI) *MikroTikAdapter {
	return &MikroTikAdapter{client: client}
}

func (a *MikroTikAdapter) Vendor() string { return "mikrotik" }

func (a *MikroTikAdapter) ensureClient() (*services.RouterOSAPI, error) {
	if a == nil || a.client == nil {
		return nil, fmt.Errorf("MikroTik RouterOS API client is not connected")
	}
	if err := a.client.EnsureConnected(); err != nil {
		return nil, fmt.Errorf("MikroTik reconnect failed: %w", err)
	}
	return a.client, nil
}

// Isolate puts a subscriber into Walled Garden via Firewall Address-List ISOLIR,
// PPPoE secret profile switch + active disconnect, and/or Hotspot binding isolation.
func (a *MikroTikAdapter) Isolate(_ context.Context, target IsolateTarget) error {
	client, err := a.ensureClient()
	if err != nil {
		return err
	}

	applied := 0
	var errs []string

	listName := strings.TrimSpace(target.AddressList)
	if listName == "" {
		listName = defaultIsolirAddressList
	}
	if ip := strings.TrimSpace(target.IPAddress); ip != "" {
		if err := ensureAddressListEntry(client, listName, ip, target.Comment); err != nil {
			errs = append(errs, fmt.Sprintf("address-list(%s): %v", ip, err))
		} else {
			applied++
		}
	}

	if pppUser := strings.TrimSpace(target.PPPoEUsername); pppUser != "" {
		profile := strings.TrimSpace(target.PPPProfile)
		if profile == "" {
			profile = defaultIsolirPPPProfile
		}
		if err := setPPPSecretProfile(client, pppUser, profile); err != nil {
			errs = append(errs, fmt.Sprintf("ppp(%s): %v", pppUser, err))
		} else {
			applied++
			_ = kickPPPActive(client, pppUser)
		}
	}

	if mac := strings.ToUpper(strings.TrimSpace(target.MACAddress)); mac != "" {
		if err := client.SetHotspotIPBindingType(mac, "regular"); err != nil {
			errs = append(errs, fmt.Sprintf("hotspot-binding(%s): %v", mac, err))
		} else {
			applied++
		}
	}

	if len(errs) > 0 && applied == 0 {
		return fmt.Errorf("isolate failed: %s", strings.Join(errs, "; "))
	}
	if applied == 0 {
		return fmt.Errorf("no IP, MAC, or PPPoE username provided for isolation")
	}
	if len(errs) > 0 {
		return fmt.Errorf("partial isolate warnings: %s", strings.Join(errs, "; "))
	}
	return nil
}

// Unisolate removes Walled Garden address-list entries and restores PPP/Hotspot access.
func (a *MikroTikAdapter) Unisolate(_ context.Context, target IsolateTarget) error {
	client, err := a.ensureClient()
	if err != nil {
		return err
	}

	applied := 0
	var errs []string

	listName := strings.TrimSpace(target.AddressList)
	if listName == "" {
		listName = defaultIsolirAddressList
	}
	if ip := strings.TrimSpace(target.IPAddress); ip != "" {
		if err := removeAddressListEntry(client, listName, ip); err != nil {
			errs = append(errs, fmt.Sprintf("address-list(%s): %v", ip, err))
		} else {
			applied++
		}
	}

	if pppUser := strings.TrimSpace(target.PPPoEUsername); pppUser != "" && strings.TrimSpace(target.RestorePPPProfile) != "" {
		if err := setPPPSecretProfile(client, pppUser, strings.TrimSpace(target.RestorePPPProfile)); err != nil {
			errs = append(errs, fmt.Sprintf("ppp(%s): %v", pppUser, err))
		} else {
			applied++
			_ = kickPPPActive(client, pppUser)
		}
	}

	if mac := strings.ToUpper(strings.TrimSpace(target.MACAddress)); mac != "" {
		if err := client.SetHotspotIPBindingType(mac, "bypassed"); err != nil {
			errs = append(errs, fmt.Sprintf("hotspot-binding(%s): %v", mac, err))
		} else {
			applied++
		}
	}

	if len(errs) > 0 {
		return fmt.Errorf("unisolate errors: %s", strings.Join(errs, "; "))
	}
	if applied == 0 {
		return fmt.Errorf("no IP, MAC, or PPPoE username provided for unisolation")
	}
	return nil
}

func (a *MikroTikAdapter) GetActiveSessions(_ context.Context) ([]ActiveSession, error) {
	client, err := a.ensureClient()
	if err != nil {
		return nil, err
	}

	var out []ActiveSession
	if hotspotSessions, err := client.ListHotspotActiveSessions(); err == nil {
		for _, s := range hotspotSessions {
			out = append(out, ActiveSession{
				Username:   s.User,
				Address:    s.Address,
				MACAddress: s.MAC,
				Uptime:     s.Uptime,
				Source:     "hotspot",
			})
		}
	}
	if pppSessions, err := client.Command("/ppp/active/print"); err == nil {
		for _, r := range pppSessions {
			out = append(out, ActiveSession{
				Username:   r["name"],
				Address:    r["address"],
				MACAddress: r["caller-id"],
				Uptime:     r["uptime"],
				Source:     "pppoe",
			})
		}
	}
	return out, nil
}

func (a *MikroTikAdapter) BindDHCPLease(_ context.Context, binding DHCPLeaseBinding) error {
	client, err := a.ensureClient()
	if err != nil {
		return err
	}
	addr := strings.TrimSpace(binding.Address)
	mac := strings.ToUpper(strings.TrimSpace(binding.MACAddress))
	if addr == "" || mac == "" {
		return fmt.Errorf("address and mac_address are required for DHCP lease binding")
	}
	records, err := client.Command("/ip/dhcp-server/lease/print", "?mac-address="+mac)
	if err != nil {
		return err
	}
	for _, rec := range records {
		if rec[".id"] != "" {
			attrs := []string{"=.id=" + rec[".id"], "=address=" + addr}
			if binding.Comment != "" {
				attrs = append(attrs, "=comment="+binding.Comment)
			}
			_, err = client.Command("/ip/dhcp-server/lease/set", attrs...)
			return err
		}
	}
	attrs := []string{"=address=" + addr, "=mac-address=" + mac}
	if binding.Server != "" {
		attrs = append(attrs, "=server="+binding.Server)
	}
	if binding.Comment != "" {
		attrs = append(attrs, "=comment="+binding.Comment)
	}
	_, err = client.Command("/ip/dhcp-server/lease/add", attrs...)
	return err
}

func (a *MikroTikAdapter) Ping(_ context.Context, address string) (bool, error) {
	client, err := a.ensureClient()
	if err != nil {
		return false, err
	}
	return client.Ping(address)
}

func (a *MikroTikAdapter) Close() error {
	if a == nil || a.client == nil {
		return nil
	}
	return a.client.Close()
}

func ensureAddressListEntry(client *services.RouterOSAPI, listName, ip, comment string) error {
	existing, err := client.Command("/ip/firewall/address-list/print", "?list="+listName, "?address="+ip)
	if err != nil {
		return err
	}
	if len(existing) > 0 {
		return nil
	}
	attrs := []string{"=list=" + listName, "=address=" + ip}
	if strings.TrimSpace(comment) != "" {
		attrs = append(attrs, "=comment="+strings.TrimSpace(comment))
	}
	_, err = client.Command("/ip/firewall/address-list/add", attrs...)
	return err
}

func removeAddressListEntry(client *services.RouterOSAPI, listName, ip string) error {
	existing, err := client.Command("/ip/firewall/address-list/print", "?list="+listName, "?address="+ip)
	if err != nil {
		return err
	}
	for _, rec := range existing {
		if id := rec[".id"]; id != "" {
			if _, err := client.Command("/ip/firewall/address-list/remove", "=.id="+id); err != nil {
				return err
			}
		}
	}
	return nil
}

func setPPPSecretProfile(client *services.RouterOSAPI, username, profile string) error {
	records, err := client.Command("/ppp/secret/print", "?name="+username)
	if err != nil {
		return err
	}
	if len(records) == 0 {
		return fmt.Errorf("PPP secret %q not found", username)
	}
	for _, rec := range records {
		if id := rec[".id"]; id != "" {
			if _, err := client.Command("/ppp/secret/set", "=.id="+id, "=profile="+profile); err != nil {
				return err
			}
		}
	}
	return nil
}

func kickPPPActive(client *services.RouterOSAPI, username string) error {
	records, err := client.Command("/ppp/active/print", "?name="+username)
	if err != nil {
		return err
	}
	for _, rec := range records {
		if id := rec[".id"]; id != "" {
			_, _ = client.Command("/ppp/active/remove", "=.id="+id)
		}
	}
	return nil
}
