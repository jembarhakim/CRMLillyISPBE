package topology

import (
	"encoding/json"
	"errors"
	"math"
	"sort"
	"strings"

	"skripsi-be/internal/models/entities"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ValidNodeTypes = map[string]bool{
	"server": true,
	"router": true,
	"olt":    true,
	"odc":    true,
	"odp":    true,
}

var ValidLinkTypes = map[string]bool{
	"backbone":     true,
	"distribution": true,
	"dropcore":     true,
}

type NodeDTO struct {
	entities.TopologyNode
	AvailablePorts int        `json:"available_ports"`
	OccupancyPct   float64    `json:"occupancy_pct"`
	CapacityColor  string     `json:"capacity_color"`
	SalesAlert     bool       `json:"sales_alert"`
	CustomerCount  int64      `json:"customer_count"`
	Children       []*NodeDTO `json:"children,omitempty"`
}

type NodeCreateInput struct {
	ParentID     *string  `json:"parent_id"`
	NodeType     string   `json:"node_type"`
	Name         string   `json:"name"`
	Code         string   `json:"code"`
	AreaID       *string  `json:"area_id"`
	Latitude     *float64 `json:"latitude"`
	Longitude    *float64 `json:"longitude"`
	IPAddress    *string  `json:"ip_address"`
	TotalPorts   int      `json:"total_ports"`
	UsedPorts    int      `json:"used_ports"`
	DamagedPorts int      `json:"damaged_ports"`
	Status       string   `json:"status"`
	Notes        *string  `json:"notes"`
}

type LinkCreateInput struct {
	Name            string      `json:"name"`
	LinkType        string      `json:"link_type"`
	FromNodeID      *string     `json:"from_node_id"`
	ToNodeID        *string     `json:"to_node_id"`
	CoreCount       int         `json:"core_count"`
	LengthMeters    float64     `json:"length_meters"`
	Color           string      `json:"color"`
	Coordinates     [][]float64 `json:"coordinates,omitempty"`
	CoordinatesJSON string      `json:"coordinates_json,omitempty"`
	Status          string      `json:"status"`
	Notes           *string     `json:"notes"`
}

type LinkDTO struct {
	entities.NetworkLink
	Coordinates [][]float64 `json:"coordinates"`
}

type ODPCapacitySummary struct {
	TotalODP      int        `json:"total_odp"`
	GreenCount    int        `json:"green_count"`
	YellowCount   int        `json:"yellow_count"`
	RedCount      int        `json:"red_count"`
	TotalPorts    int        `json:"total_ports"`
	UsedPorts     int        `json:"used_ports"`
	DamagedPorts  int        `json:"damaged_ports"`
	AvailablePort int        `json:"available_ports"`
	Alerts        []*NodeDTO `json:"sales_alerts"`
	Items         []*NodeDTO `json:"items"`
}

type Service struct {
	db *gorm.DB
}

func NewService(db *gorm.DB) *Service {
	return &Service{db: db}
}

func EnrichNodeDTO(n entities.TopologyNode, customerCount int64) *NodeDTO {
	avail := n.AvailablePorts()
	occ := 0.0
	if n.TotalPorts > 0 {
		occ = math.Round((float64(n.UsedPorts+n.DamagedPorts)/float64(n.TotalPorts))*1000) / 10
	}
	color := n.CapacityState()
	salesAlert := strings.EqualFold(n.NodeType, "odp") && (color == "red" || color == "yellow")
	return &NodeDTO{
		TopologyNode:   n,
		AvailablePorts: avail,
		OccupancyPct:   occ,
		CapacityColor:  color,
		SalesAlert:     salesAlert,
		CustomerCount:  customerCount,
	}
}

func BuildTree(nodes []entities.TopologyNode, custCounts map[string]int64) []*NodeDTO {
	byID := make(map[string]*NodeDTO, len(nodes))
	order := make([]string, 0, len(nodes))
	for _, n := range nodes {
		dto := EnrichNodeDTO(n, custCounts[n.ID])
		dto.Children = make([]*NodeDTO, 0)
		byID[n.ID] = dto
		order = append(order, n.ID)
	}
	roots := make([]*NodeDTO, 0)
	for _, id := range order {
		dto := byID[id]
		if dto.ParentID != nil && *dto.ParentID != "" {
			if parent, ok := byID[*dto.ParentID]; ok {
				parent.Children = append(parent.Children, dto)
				continue
			}
		}
		roots = append(roots, dto)
	}
	return roots
}

func (s *Service) customerCountsByNode() map[string]int64 {
	counts := make(map[string]int64)
	if s.db == nil {
		return counts
	}
	type row struct {
		ODPNodeID string
		Cnt       int64
	}
	var rows []row
	_ = s.db.Model(&entities.CustomerService{}).
		Select("odp_node_id AS odp_node_id, COUNT(*) AS cnt").
		Where("odp_node_id IS NOT NULL AND odp_node_id <> ''").
		Group("odp_node_id").
		Scan(&rows).Error
	for _, r := range rows {
		counts[r.ODPNodeID] = r.Cnt
	}
	return counts
}

func (s *Service) ListNodes(nodeType, areaID, parentID, search string) ([]*NodeDTO, error) {
	q := s.db.Model(&entities.TopologyNode{})
	if t := strings.ToLower(strings.TrimSpace(nodeType)); t != "" {
		q = q.Where("node_type = ?", t)
	}
	if strings.TrimSpace(areaID) != "" {
		q = q.Where("area_id = ?", strings.TrimSpace(areaID))
	}
	if strings.TrimSpace(parentID) != "" {
		q = q.Where("parent_id = ?", strings.TrimSpace(parentID))
	}
	if sq := strings.TrimSpace(search); sq != "" {
		like := "%" + sq + "%"
		q = q.Where("(name LIKE ? OR code LIKE ? OR ip_address LIKE ?)", like, like, like)
	}
	var nodes []entities.TopologyNode
	if err := q.Order("FIELD(node_type, 'server', 'router', 'olt', 'odc', 'odp'), name ASC").Find(&nodes).Error; err != nil {
		return nil, err
	}
	counts := s.customerCountsByNode()
	out := make([]*NodeDTO, 0, len(nodes))
	for _, n := range nodes {
		out = append(out, EnrichNodeDTO(n, counts[n.ID]))
	}
	return out, nil
}

func (s *Service) GetTree() ([]*NodeDTO, error) {
	var nodes []entities.TopologyNode
	if err := s.db.Order("FIELD(node_type, 'server', 'router', 'olt', 'odc', 'odp'), name ASC").Find(&nodes).Error; err != nil {
		return nil, err
	}
	return BuildTree(nodes, s.customerCountsByNode()), nil
}

func (s *Service) CreateNode(in NodeCreateInput) (*NodeDTO, error) {
	nt := strings.ToLower(strings.TrimSpace(in.NodeType))
	if !ValidNodeTypes[nt] {
		return nil, errors.New("node_type harus salah satu dari server, router, olt, odc, odp")
	}
	name := strings.TrimSpace(in.Name)
	code := strings.TrimSpace(in.Code)
	if name == "" || code == "" {
		return nil, errors.New("name dan code wajib diisi")
	}
	if in.TotalPorts < 0 || in.UsedPorts < 0 || in.DamagedPorts < 0 {
		return nil, errors.New("jumlah port tidak boleh negatif")
	}
	status := strings.ToLower(strings.TrimSpace(in.Status))
	if status == "" {
		status = "active"
	}
	node := entities.TopologyNode{
		ID:           uuid.New().String(),
		ParentID:     trimPtr(in.ParentID),
		NodeType:     nt,
		Name:         name,
		Code:         code,
		AreaID:       trimPtr(in.AreaID),
		Latitude:     in.Latitude,
		Longitude:    in.Longitude,
		IPAddress:    trimPtr(in.IPAddress),
		TotalPorts:   in.TotalPorts,
		UsedPorts:    in.UsedPorts,
		DamagedPorts: in.DamagedPorts,
		Status:       status,
		Notes:        in.Notes,
	}
	if node.NodeType == "odp" && node.TotalPorts > 0 && node.AvailablePorts() == 0 && node.Status == "active" {
		node.Status = "full"
	}
	if err := s.db.Create(&node).Error; err != nil {
		return nil, err
	}
	return EnrichNodeDTO(node, 0), nil
}

func (s *Service) UpdateNode(id string, in NodeCreateInput) (*NodeDTO, error) {
	var node entities.TopologyNode
	if err := s.db.Where("id = ?", id).First(&node).Error; err != nil {
		return nil, err
	}
	if nt := strings.ToLower(strings.TrimSpace(in.NodeType)); nt != "" {
		if !ValidNodeTypes[nt] {
			return nil, errors.New("node_type tidak valid")
		}
		node.NodeType = nt
	}
	if strings.TrimSpace(in.Name) != "" {
		node.Name = strings.TrimSpace(in.Name)
	}
	if strings.TrimSpace(in.Code) != "" {
		node.Code = strings.TrimSpace(in.Code)
	}
	if in.ParentID != nil {
		pid := strings.TrimSpace(*in.ParentID)
		if pid == id {
			return nil, errors.New("node tidak boleh menjadi parent bagi dirinya sendiri")
		}
		if pid == "" {
			node.ParentID = nil
		} else {
			node.ParentID = &pid
		}
	}
	if in.AreaID != nil {
		node.AreaID = trimPtr(in.AreaID)
	}
	if in.Latitude != nil {
		node.Latitude = in.Latitude
	}
	if in.Longitude != nil {
		node.Longitude = in.Longitude
	}
	if in.IPAddress != nil {
		node.IPAddress = trimPtr(in.IPAddress)
	}
	if in.TotalPorts >= 0 {
		node.TotalPorts = in.TotalPorts
	}
	if in.UsedPorts >= 0 {
		node.UsedPorts = in.UsedPorts
	}
	if in.DamagedPorts >= 0 {
		node.DamagedPorts = in.DamagedPorts
	}
	if strings.TrimSpace(in.Status) != "" {
		node.Status = strings.ToLower(strings.TrimSpace(in.Status))
	}
	if in.Notes != nil {
		node.Notes = in.Notes
	}
	if err := s.db.Save(&node).Error; err != nil {
		return nil, err
	}
	return EnrichNodeDTO(node, s.customerCountsByNode()[node.ID]), nil
}

func (s *Service) DeleteNode(id string) error {
	var childCount int64
	if err := s.db.Model(&entities.TopologyNode{}).Where("parent_id = ?", id).Count(&childCount).Error; err != nil {
		return err
	}
	if childCount > 0 {
		return errors.New("node masih memiliki child node, hapus atau pindahkan child terlebih dahulu")
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		_ = tx.Model(&entities.CustomerService{}).Where("odp_node_id = ?", id).Update("odp_node_id", nil).Error
		_ = tx.Where("from_node_id = ? OR to_node_id = ?", id, id).Delete(&entities.NetworkLink{}).Error
		res := tx.Where("id = ?", id).Delete(&entities.TopologyNode{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return nil
	})
}

func (s *Service) GetODPCapacitySummary(areaID string) (*ODPCapacitySummary, error) {
	items, err := s.ListNodes("odp", areaID, "", "")
	if err != nil {
		return nil, err
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i].OccupancyPct > items[j].OccupancyPct
	})
	sum := &ODPCapacitySummary{
		Alerts: make([]*NodeDTO, 0),
		Items:  items,
	}
	for _, it := range items {
		sum.TotalODP++
		sum.TotalPorts += it.TotalPorts
		sum.UsedPorts += it.UsedPorts
		sum.DamagedPorts += it.DamagedPorts
		sum.AvailablePort += it.AvailablePorts
		switch it.CapacityColor {
		case "red":
			sum.RedCount++
		case "yellow":
			sum.YellowCount++
		default:
			sum.GreenCount++
		}
		if it.SalesAlert {
			sum.Alerts = append(sum.Alerts, it)
		}
	}
	return sum, nil
}

// ReserveODPPort locks 1 port atomically on an ODP node (used by PSB & assign-service).
func ReserveODPPort(tx *gorm.DB, odpNodeID string) error {
	if strings.TrimSpace(odpNodeID) == "" {
		return nil
	}
	var node entities.TopologyNode
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", odpNodeID).First(&node).Error; err != nil {
		return err
	}
	if node.TotalPorts > 0 && node.AvailablePorts() <= 0 {
		return errors.New("kapasitas port ODP sudah penuh (0 port tersedia)")
	}
	node.UsedPorts++
	if node.TotalPorts > 0 && node.AvailablePorts() == 0 {
		node.Status = "full"
	}
	return tx.Model(&entities.TopologyNode{}).Where("id = ?", node.ID).Updates(map[string]any{
		"used_ports": node.UsedPorts,
		"status":     node.Status,
	}).Error
}

// ReleaseODPPort frees 1 used port atomically on an ODP node (used by dismantle / unlink).
func ReleaseODPPort(tx *gorm.DB, odpNodeID string) error {
	if strings.TrimSpace(odpNodeID) == "" {
		return nil
	}
	var node entities.TopologyNode
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", odpNodeID).First(&node).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		return err
	}
	if node.UsedPorts > 0 {
		node.UsedPorts--
	}
	if node.Status == "full" && node.AvailablePorts() > 0 {
		node.Status = "active"
	}
	return tx.Model(&entities.TopologyNode{}).Where("id = ?", node.ID).Updates(map[string]any{
		"used_ports": node.UsedPorts,
		"status":     node.Status,
	}).Error
}

func (s *Service) AssignServiceToODP(odpID, serviceID string) (*NodeDTO, error) {
	var updated entities.TopologyNode
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var cs entities.CustomerService
		if err := tx.Where("id = ?", serviceID).First(&cs).Error; err != nil {
			return errors.New("customer service tidak ditemukan")
		}
		if cs.ODPNodeID != nil && *cs.ODPNodeID == odpID {
			return tx.Where("id = ?", odpID).First(&updated).Error
		}
		if cs.ODPNodeID != nil && *cs.ODPNodeID != "" && *cs.ODPNodeID != odpID {
			if err := ReleaseODPPort(tx, *cs.ODPNodeID); err != nil {
				return err
			}
		}
		if err := ReserveODPPort(tx, odpID); err != nil {
			return err
		}
		if err := tx.Where("id = ?", odpID).First(&updated).Error; err != nil {
			return err
		}
		return tx.Model(&entities.CustomerService{}).Where("id = ?", serviceID).Updates(map[string]any{
			"odp_node_id": odpID,
			"odp_code":    updated.Code,
		}).Error
	})
	if err != nil {
		return nil, err
	}
	return EnrichNodeDTO(updated, s.customerCountsByNode()[updated.ID]), nil
}

func (s *Service) ReleaseServiceFromODP(odpID, serviceID string) (*NodeDTO, error) {
	var updated entities.TopologyNode
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var cs entities.CustomerService
		if err := tx.Where("id = ?", serviceID).First(&cs).Error; err != nil {
			return errors.New("customer service tidak ditemukan")
		}
		if cs.ODPNodeID == nil || *cs.ODPNodeID == "" {
			return tx.Where("id = ?", odpID).First(&updated).Error
		}
		targetODP := *cs.ODPNodeID
		if odpID != "" {
			targetODP = odpID
		}
		if err := ReleaseODPPort(tx, targetODP); err != nil {
			return err
		}
		if err := tx.Model(&entities.CustomerService{}).Where("id = ?", serviceID).Updates(map[string]any{
			"odp_node_id": nil,
		}).Error; err != nil {
			return err
		}
		return tx.Where("id = ?", targetODP).First(&updated).Error
	})
	if err != nil {
		return nil, err
	}
	return EnrichNodeDTO(updated, s.customerCountsByNode()[updated.ID]), nil
}

func parseLinkCoords(raw string) [][]float64 {
	var coords [][]float64
	if strings.TrimSpace(raw) == "" {
		return coords
	}
	_ = json.Unmarshal([]byte(raw), &coords)
	return coords
}

func haversineMeters(lat1, lng1, lat2, lng2 float64) float64 {
	const r = 6371000.0
	dLat := (lat2 - lat1) * math.Pi / 180.0
	dLng := (lng2 - lng1) * math.Pi / 180.0
	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1*math.Pi/180.0)*math.Cos(lat2*math.Pi/180.0)*math.Sin(dLng/2)*math.Sin(dLng/2)
	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
	return r * c
}

func computePathLengthMeters(coords [][]float64) float64 {
	if len(coords) < 2 {
		return 0
	}
	total := 0.0
	for i := 1; i < len(coords); i++ {
		if len(coords[i-1]) >= 2 && len(coords[i]) >= 2 {
			total += haversineMeters(coords[i-1][0], coords[i-1][1], coords[i][0], coords[i][1])
		}
	}
	return math.Round(total*10) / 10
}

func defaultLinkColor(linkType string) string {
	switch linkType {
	case "backbone":
		return "#dc2626"
	case "dropcore":
		return "#16a34a"
	default:
		return "#2563eb"
	}
}

func (s *Service) ListLinks(linkType string) ([]LinkDTO, error) {
	q := s.db.Model(&entities.NetworkLink{})
	if lt := strings.ToLower(strings.TrimSpace(linkType)); lt != "" {
		q = q.Where("link_type = ?", lt)
	}
	var links []entities.NetworkLink
	if err := q.Order("created_at DESC").Find(&links).Error; err != nil {
		return nil, err
	}
	out := make([]LinkDTO, 0, len(links))
	for _, l := range links {
		out = append(out, LinkDTO{
			NetworkLink: l,
			Coordinates: parseLinkCoords(l.CoordinatesJSON),
		})
	}
	return out, nil
}

func (s *Service) CreateLink(in LinkCreateInput) (*LinkDTO, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, errors.New("nama jalur kabel FO wajib diisi")
	}
	lt := strings.ToLower(strings.TrimSpace(in.LinkType))
	if lt == "" {
		lt = "distribution"
	}
	if !ValidLinkTypes[lt] {
		return nil, errors.New("link_type harus backbone, distribution, atau dropcore")
	}
	coords := in.Coordinates
	coordsJSON := strings.TrimSpace(in.CoordinatesJSON)
	if len(coords) == 0 && coordsJSON != "" {
		coords = parseLinkCoords(coordsJSON)
	}
	if len(coords) < 2 {
		return nil, errors.New("jalur kabel FO minimal memiliki 2 titik koordinat")
	}
	b, _ := json.Marshal(coords)
	coordsJSON = string(b)

	lengthM := in.LengthMeters
	if lengthM <= 0 {
		lengthM = computePathLengthMeters(coords)
	}
	color := strings.TrimSpace(in.Color)
	if color == "" {
		color = defaultLinkColor(lt)
	}
	core := in.CoreCount
	if core <= 0 {
		core = 12
	}
	status := strings.ToLower(strings.TrimSpace(in.Status))
	if status == "" {
		status = "active"
	}
	link := entities.NetworkLink{
		ID:              uuid.New().String(),
		Name:            name,
		LinkType:        lt,
		FromNodeID:      trimPtr(in.FromNodeID),
		ToNodeID:        trimPtr(in.ToNodeID),
		CoreCount:       core,
		LengthMeters:    lengthM,
		Color:           color,
		CoordinatesJSON: coordsJSON,
		Status:          status,
		Notes:           in.Notes,
	}
	if err := s.db.Create(&link).Error; err != nil {
		return nil, err
	}
	return &LinkDTO{NetworkLink: link, Coordinates: coords}, nil
}

func (s *Service) UpdateLink(id string, in LinkCreateInput) (*LinkDTO, error) {
	var link entities.NetworkLink
	if err := s.db.Where("id = ?", id).First(&link).Error; err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Name) != "" {
		link.Name = strings.TrimSpace(in.Name)
	}
	if lt := strings.ToLower(strings.TrimSpace(in.LinkType)); lt != "" {
		if !ValidLinkTypes[lt] {
			return nil, errors.New("link_type tidak valid")
		}
		link.LinkType = lt
	}
	if in.CoreCount > 0 {
		link.CoreCount = in.CoreCount
	}
	if strings.TrimSpace(in.Color) != "" {
		link.Color = strings.TrimSpace(in.Color)
	}
	if strings.TrimSpace(in.Status) != "" {
		link.Status = strings.ToLower(strings.TrimSpace(in.Status))
	}
	if len(in.Coordinates) >= 2 {
		b, _ := json.Marshal(in.Coordinates)
		link.CoordinatesJSON = string(b)
		if in.LengthMeters <= 0 {
			link.LengthMeters = computePathLengthMeters(in.Coordinates)
		}
	} else if strings.TrimSpace(in.CoordinatesJSON) != "" {
		coords := parseLinkCoords(in.CoordinatesJSON)
		if len(coords) >= 2 {
			link.CoordinatesJSON = strings.TrimSpace(in.CoordinatesJSON)
			if in.LengthMeters <= 0 {
				link.LengthMeters = computePathLengthMeters(coords)
			}
		}
	}
	if in.LengthMeters > 0 {
		link.LengthMeters = in.LengthMeters
	}
	if in.Notes != nil {
		link.Notes = in.Notes
	}
	if err := s.db.Save(&link).Error; err != nil {
		return nil, err
	}
	return &LinkDTO{NetworkLink: link, Coordinates: parseLinkCoords(link.CoordinatesJSON)}, nil
}

func (s *Service) DeleteLink(id string) error {
	res := s.db.Where("id = ?", id).Delete(&entities.NetworkLink{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

type MapOverlayResponse struct {
	Nodes     []*NodeDTO              `json:"nodes"`
	Links     []LinkDTO               `json:"links"`
	Outages   []entities.MassIncident `json:"outages"`
	SalesODPs []*NodeDTO              `json:"sales_odps"`
}

func (s *Service) GetMapOverlay() (*MapOverlayResponse, error) {
	nodes, err := s.ListNodes("", "", "", "")
	if err != nil {
		return nil, err
	}
	links, err := s.ListLinks("")
	if err != nil {
		return nil, err
	}
	var outages []entities.MassIncident
	_ = s.db.Where("status IN ?", []string{"active", "investigating"}).
		Order("detected_at DESC").Find(&outages).Error

	alerts := make([]*NodeDTO, 0)
	for _, n := range nodes {
		if n.SalesAlert {
			alerts = append(alerts, n)
		}
	}
	return &MapOverlayResponse{
		Nodes:     nodes,
		Links:     links,
		Outages:   outages,
		SalesODPs: alerts,
	}, nil
}

func trimPtr(p *string) *string {
	if p == nil {
		return nil
	}
	v := strings.TrimSpace(*p)
	if v == "" {
		return nil
	}
	return &v
}
