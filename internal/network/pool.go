package network

import (
	"fmt"
	"strings"
	"sync"

	"skripsi-be/internal/models/entities"
	"skripsi-be/internal/services"

	"gorm.io/gorm"
)

// ControllerPool caches connected RouterController instances keyed by credential ID (NET-01).
type ControllerPool struct {
	mu          sync.RWMutex
	controllers map[string]RouterController
}

var defaultPool = &ControllerPool{
	controllers: make(map[string]RouterController),
}

func DefaultPool() *ControllerPool {
	return defaultPool
}

func (p *ControllerPool) Evict(credentialID string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if ctrl, ok := p.controllers[credentialID]; ok {
		_ = ctrl.Close()
		delete(p.controllers, credentialID)
	}
}

func (p *ControllerPool) GetOrConnect(cred entities.RouterCredential) (RouterController, error) {
	p.mu.RLock()
	if existing, ok := p.controllers[cred.ID]; ok {
		p.mu.RUnlock()
		return existing, nil
	}
	p.mu.RUnlock()

	password, err := DecryptSecret(cred.EncryptedPassword)
	if err != nil {
		return nil, fmt.Errorf("decrypt credential %s: %w", cred.Name, err)
	}

	vendor := strings.ToLower(strings.TrimSpace(cred.Vendor))
	var ctrl RouterController
	switch vendor {
	case "", "mikrotik":
		client, err := services.ConnectRouterOSAPI(services.RouterOSAPIConfig{
			Host:     cred.Host,
			Port:     cred.Port,
			Username: cred.Username,
			Password: password,
			UseTLS:   cred.UseTLS,
		})
		if err != nil {
			return nil, err
		}
		ctrl = NewMikroTikAdapter(client)
	case "radius":
		ctrl, err = NewRadiusAdapter(cred.Host, cred.Port, password)
		if err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("unsupported router controller vendor %q", cred.Vendor)
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	p.controllers[cred.ID] = ctrl
	return ctrl, nil
}

// ResolveDefaultController connects via the active default encrypted router_credentials row,
// falling back to the shared RouterOS API connection initialized from env or manual connect.
func ResolveDefaultController(db *gorm.DB) (RouterController, error) {
	if db != nil {
		var cred entities.RouterCredential
		if err := db.Where("is_active = ? AND is_default = ?", true, true).First(&cred).Error; err == nil {
			if ctrl, connErr := defaultPool.GetOrConnect(cred); connErr == nil {
				return ctrl, nil
			}
		}
	}
	shared := services.GetSharedRouterOSAPI()
	if shared != nil && shared.IsConnected() {
		return NewMikroTikAdapter(shared), nil
	}
	return nil, fmt.Errorf("no connected router controller available (configure router_credentials or connect RouterOS API)")
}
