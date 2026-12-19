package dude_status

type DeviceStatus struct {
	DeviceName string `json:"device_name"`
	IPAddress  string `json:"ip_address"`
	Status     string `json:"status"`
	MapName    string `json:"map_name,omitempty"`
}

type UpdateDeviceDetailsRequest struct {
	DisplayName    *string  `json:"display_name"`
	CustomerID     *string  `json:"customer_id"`
	AreaID         *string  `json:"area_id"`
	SyncToCustomer *bool    `json:"sync_to_customer"`
	UserName       string   `json:"user_name"`
	UserPhone      string   `json:"user_phone"`
	Address        string   `json:"address"`
	Notes          string   `json:"notes"`
	Latitude       *float64 `json:"latitude"`
	Longitude      *float64 `json:"longitude"`
}
