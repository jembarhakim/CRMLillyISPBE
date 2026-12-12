package dashboard

import (
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"skripsi-be/internal/config/database"
	"skripsi-be/internal/helpers"
	"skripsi-be/internal/models/entities"

	"github.com/gofiber/fiber/v2"
)

type ExecMonthlyPoint struct {
	Month            string  `json:"month"`
	Revenue          int64   `json:"revenue"`
	NewCustomers     int64   `json:"new_customers"`
	ChurnedCustomers int64   `json:"churned_customers"`
	ChurnRatePct     float64 `json:"churn_rate_pct"`
}

type ExecAreaBreakdown struct {
	AreaID        string `json:"area_id"`
	AreaName      string `json:"area_name"`
	CustomerCount int64  `json:"customer_count"`
	MRR           int64  `json:"mrr"`
	RevenueTotal  int64  `json:"revenue_total"`
}

type ExecOLTBreakdown struct {
	OLTID         string `json:"olt_id"`
	OLTName       string `json:"olt_name"`
	CustomerCount int64  `json:"customer_count"`
	MRR           int64  `json:"mrr"`
}

func resolveNodeOLT(nodeID string, byID map[string]entities.TopologyNode) (string, string) {
	currID := nodeID
	for depth := 0; depth < 8 && currID != ""; depth++ {
		n, ok := byID[currID]
		if !ok {
			break
		}
		if strings.EqualFold(n.NodeType, "olt") {
			return n.ID, n.Name
		}
		if n.ParentID == nil {
			break
		}
		currID = *n.ParentID
	}
	return "unmapped", "Belum Terpetakan ke OLT"
}

// GetExecutiveKPI returns MRR, ARPU, Churn vs New trend, and Area/OLT revenue breakdowns (DSH-02).
func (h *AdminDashboardHandlerStruct) GetExecutiveKPI(c *fiber.Ctx) error {
	db := database.GetDB()
	months, _ := strconv.Atoi(c.Query("months", "6"))
	if months < 1 || months > 24 {
		months = 6
	}
	areaID := strings.TrimSpace(c.Query("area_id"))
	oltID := strings.TrimSpace(c.Query("olt_id"))

	// Load topology map for ODP -> ODC -> OLT resolution
	var topoNodes []entities.TopologyNode
	_ = db.Find(&topoNodes).Error
	nodeByID := make(map[string]entities.TopologyNode, len(topoNodes))
	oltOptions := make([]map[string]string, 0)
	for _, n := range topoNodes {
		nodeByID[n.ID] = n
		if strings.EqualFold(n.NodeType, "olt") {
			oltOptions = append(oltOptions, map[string]string{"id": n.ID, "name": n.Name, "code": n.Code})
		}
	}

	// Build customer -> OLT mapping via customer_services.odp_node_id
	type svcRow struct {
		CustomerID string
		ODPNodeID  *string
	}
	var svcRows []svcRow
	_ = db.Model(&entities.CustomerService{}).
		Select("customer_id, odp_node_id").
		Where("odp_node_id IS NOT NULL AND odp_node_id <> ''").
		Scan(&svcRows).Error
	custToOLT := make(map[string]struct{ ID, Name string })
	for _, sr := range svcRows {
		if sr.ODPNodeID != nil {
			oid, oname := resolveNodeOLT(*sr.ODPNodeID, nodeByID)
			custToOLT[sr.CustomerID] = struct{ ID, Name string }{oid, oname}
		}
	}

	// Load areas for filter dropdown and labels
	var areas []entities.Areas
	_ = db.Order("name_subdistrict ASC").Find(&areas).Error
	areaNames := make(map[string]string, len(areas))
	areaOptions := make([]map[string]string, 0, len(areas))
	for _, a := range areas {
		label := strings.TrimSpace(a.NameSubdistrict)
		if label == "" {
			label = a.NameCity
		} else if a.NameCity != "" {
			label += " (" + a.NameCity + ")"
		}
		areaNames[a.ID] = label
		areaOptions = append(areaOptions, map[string]string{"id": a.ID, "name": label})
	}

	// Load all customers (including soft-deleted for churn count)
	type custRow struct {
		ID        string
		AreaID    string
		CreatedAt time.Time
		DeletedAt *time.Time
		IsInternet string
	}
	var customers []custRow
	_ = db.Table("customer").Select("id, area_id, createdAt AS created_at, deleted_at, is_internet").Scan(&customers).Error

	matchedCustomers := make(map[string]custRow)
	var activeCount int64
	for _, cu := range customers {
		if areaID != "" && cu.AreaID != areaID {
			continue
		}
		if oltID != "" {
			mapped, ok := custToOLT[cu.ID]
			if !ok || mapped.ID != oltID {
				continue
			}
		}
		matchedCustomers[cu.ID] = cu
		if cu.DeletedAt == nil && strings.EqualFold(cu.IsInternet, "yes") {
			activeCount++
		}
	}

	// Calculate active recurring MRR
	type recRow struct {
		CustomerID string
		Amount     int64
		Frequency  string
	}
	var recs []recRow
	_ = db.Model(&entities.RecurringInvoice{}).
		Select("customer_id, amount, frequency").
		Where("status = ?", "active").
		Scan(&recs).Error

	custMRR := make(map[string]int64)
	var totalRecurringMRR int64
	for _, r := range recs {
		if _, ok := matchedCustomers[r.CustomerID]; !ok {
			continue
		}
		monthly := r.Amount
		switch strings.ToLower(r.Frequency) {
		case "quarterly":
			monthly = r.Amount / 3
		case "yearly":
			monthly = r.Amount / 12
		}
		totalRecurringMRR += monthly
		custMRR[r.CustomerID] += monthly
	}

	// Paid invoices over lookback months
	now := time.Now()
	firstMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location()).AddDate(0, -(months - 1), 0)
	type paidInvRow struct {
		CustomerID *string
		Amount     int64
		RefDate    time.Time
	}
	var paidInvs []paidInvRow
	_ = db.Table("invoices").
		Select("customer_id, amount, COALESCE(paid_at, updatedAt, createdAt) AS ref_date").
		Where("LOWER(status) = 'paid' AND COALESCE(paid_at, updatedAt, createdAt) >= ?", firstMonth).
		Scan(&paidInvs).Error

	revByMonth := make(map[string]int64)
	custPaidTotal := make(map[string]int64)
	curMonthKey := now.Format("2006-01")
	for _, pi := range paidInvs {
		if pi.CustomerID == nil {
			continue
		}
		if _, ok := matchedCustomers[*pi.CustomerID]; !ok {
			continue
		}
		mk := pi.RefDate.Format("2006-01")
		revByMonth[mk] += pi.Amount
		custPaidTotal[*pi.CustomerID] += pi.Amount
	}

	effectiveMRR := totalRecurringMRR
	if effectiveMRR == 0 {
		effectiveMRR = revByMonth[curMonthKey]
	}
	var arpu int64
	if activeCount > 0 {
		arpu = effectiveMRR / activeCount
	}

	// Monthly Churn vs New trend
	trend := make([]ExecMonthlyPoint, 0, months)
	for i := 0; i < months; i++ {
		mStart := firstMonth.AddDate(0, i, 0)
		mEnd := mStart.AddDate(0, 1, 0)
		mk := mStart.Format("2006-01")
		var newCnt, churnCnt, baseActive int64
		for _, cu := range matchedCustomers {
			if !cu.CreatedAt.Before(mStart) && cu.CreatedAt.Before(mEnd) {
				newCnt++
			}
			if cu.DeletedAt != nil && !cu.DeletedAt.Before(mStart) && cu.DeletedAt.Before(mEnd) {
				churnCnt++
			}
			if cu.CreatedAt.Before(mEnd) && (cu.DeletedAt == nil || !cu.DeletedAt.Before(mStart)) {
				baseActive++
			}
		}
		churnRate := 0.0
		if baseActive > 0 {
			churnRate = math.Round((float64(churnCnt)/float64(baseActive))*1000) / 10
		}
		trend = append(trend, ExecMonthlyPoint{
			Month:            mk,
			Revenue:          revByMonth[mk],
			NewCustomers:     newCnt,
			ChurnedCustomers: churnCnt,
			ChurnRatePct:     churnRate,
		})
	}

	currentChurnRate := 0.0
	if len(trend) > 0 {
		currentChurnRate = trend[len(trend)-1].ChurnRatePct
	}

	// Area breakdown
	areaMap := make(map[string]*ExecAreaBreakdown)
	oltMap := make(map[string]*ExecOLTBreakdown)
	for cid, cu := range matchedCustomers {
		if cu.DeletedAt != nil {
			continue
		}
		aid := cu.AreaID
		if aid == "" {
			aid = "unassigned"
		}
		aname := areaNames[aid]
		if aname == "" {
			aname = "Area Belum Diatur"
		}
		if areaMap[aid] == nil {
			areaMap[aid] = &ExecAreaBreakdown{AreaID: aid, AreaName: aname}
		}
		areaMap[aid].CustomerCount++
		areaMap[aid].MRR += custMRR[cid]
		areaMap[aid].RevenueTotal += custPaidTotal[cid]

		oltInfo, hasOLT := custToOLT[cid]
		if !hasOLT {
			oltInfo = struct{ ID, Name string }{"unmapped", "Belum Terpetakan ke OLT"}
		}
		if oltMap[oltInfo.ID] == nil {
			oltMap[oltInfo.ID] = &ExecOLTBreakdown{OLTID: oltInfo.ID, OLTName: oltInfo.Name}
		}
		oltMap[oltInfo.ID].CustomerCount++
		oltMap[oltInfo.ID].MRR += custMRR[cid]
	}

	areaList := make([]ExecAreaBreakdown, 0, len(areaMap))
	for _, v := range areaMap {
		areaList = append(areaList, *v)
	}
	sort.Slice(areaList, func(i, j int) bool {
		if areaList[i].MRR != areaList[j].MRR {
			return areaList[i].MRR > areaList[j].MRR
		}
		return areaList[i].CustomerCount > areaList[j].CustomerCount
	})

	oltList := make([]ExecOLTBreakdown, 0, len(oltMap))
	for _, v := range oltMap {
		oltList = append(oltList, *v)
	}
	sort.Slice(oltList, func(i, j int) bool {
		return oltList[i].CustomerCount > oltList[j].CustomerCount
	})

	return helpers.ResponseUtils(c, http.StatusOK, true, "KPI Eksekutif berhasil dimuat", fiber.Map{
		"mrr":               effectiveMRR,
		"mrr_recurring":     totalRecurringMRR,
		"arpu":              arpu,
		"active_customers":  activeCount,
		"churn_rate_pct":    currentChurnRate,
		"monthly_trend":     trend,
		"revenue_by_area":   areaList,
		"revenue_by_olt":    oltList,
		"filter_options": fiber.Map{
			"areas": areaOptions,
			"olts":  oltOptions,
		},
	})
}
