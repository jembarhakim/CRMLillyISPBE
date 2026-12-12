package faq

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"skripsi-be/internal/models/entities"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Service struct {
	db *gorm.DB
}

func NewService(db *gorm.DB) *Service {
	return &Service{db: db}
}

type FAQInput struct {
	Category             string   `json:"category"`
	Title                string   `json:"title"`
	Content              string   `json:"content"`
	Keywords             string   `json:"keywords"`
	TroubleshootingSteps []string `json:"troubleshooting_steps"`
	SortOrder            int      `json:"sort_order"`
	IsActive             *bool    `json:"is_active"`
}

type FAQDTO struct {
	entities.FAQArticle
	Steps []string `json:"steps"`
}

type DiagnosticAlert struct {
	Type     string `json:"type"` // outage, invoice, optical
	Severity string `json:"severity"`
	Title    string `json:"title"`
	Detail   string `json:"detail"`
}

type ChatbotResponse struct {
	Reply              string            `json:"reply"`
	DiagnosticAlerts   []DiagnosticAlert `json:"diagnostic_alerts"`
	MatchedArticles    []FAQDTO          `json:"matched_articles"`
	SuggestedSteps     []string          `json:"suggested_steps"`
	ShouldCreateTicket bool              `json:"should_create_ticket"`
	PrefillTicket      map[string]string `json:"prefill_ticket"`
}

func toDTO(a entities.FAQArticle) FAQDTO {
	var steps []string
	if strings.TrimSpace(a.TroubleshootingSteps) != "" {
		_ = json.Unmarshal([]byte(a.TroubleshootingSteps), &steps)
	}
	if steps == nil {
		steps = []string{}
	}
	return FAQDTO{FAQArticle: a, Steps: steps}
}

func (s *Service) ListArticles(category, search string, activeOnly bool) ([]FAQDTO, error) {
	q := s.db.Model(&entities.FAQArticle{})
	if activeOnly {
		q = q.Where("is_active = ?", true)
	}
	if cat := strings.TrimSpace(category); cat != "" && !strings.EqualFold(cat, "all") {
		q = q.Where("category = ?", cat)
	}
	if sq := strings.TrimSpace(search); sq != "" {
		like := "%" + sq + "%"
		q = q.Where("(title LIKE ? OR content LIKE ? OR keywords LIKE ?)", like, like, like)
	}
	var rows []entities.FAQArticle
	if err := q.Order("sort_order ASC, created_at ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]FAQDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, toDTO(r))
	}
	return out, nil
}

func (s *Service) CreateArticle(in FAQInput) (*FAQDTO, error) {
	if strings.TrimSpace(in.Title) == "" || strings.TrimSpace(in.Content) == "" {
		return nil, errors.New("title dan content FAQ wajib diisi")
	}
	cat := strings.TrimSpace(in.Category)
	if cat == "" {
		cat = "Umum"
	}
	stepsJSON := "[]"
	if len(in.TroubleshootingSteps) > 0 {
		b, _ := json.Marshal(in.TroubleshootingSteps)
		stepsJSON = string(b)
	}
	active := true
	if in.IsActive != nil {
		active = *in.IsActive
	}
	art := entities.FAQArticle{
		ID:                   uuid.New().String(),
		Category:             cat,
		Title:                strings.TrimSpace(in.Title),
		Content:              strings.TrimSpace(in.Content),
		Keywords:             strings.TrimSpace(in.Keywords),
		TroubleshootingSteps: stepsJSON,
		SortOrder:            in.SortOrder,
		IsActive:             active,
	}
	if err := s.db.Create(&art).Error; err != nil {
		return nil, err
	}
	dto := toDTO(art)
	return &dto, nil
}

func (s *Service) UpdateArticle(id string, in FAQInput) (*FAQDTO, error) {
	var art entities.FAQArticle
	if err := s.db.Where("id = ?", id).First(&art).Error; err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Category) != "" {
		art.Category = strings.TrimSpace(in.Category)
	}
	if strings.TrimSpace(in.Title) != "" {
		art.Title = strings.TrimSpace(in.Title)
	}
	if strings.TrimSpace(in.Content) != "" {
		art.Content = strings.TrimSpace(in.Content)
	}
	art.Keywords = strings.TrimSpace(in.Keywords)
	if in.TroubleshootingSteps != nil {
		b, _ := json.Marshal(in.TroubleshootingSteps)
		art.TroubleshootingSteps = string(b)
	}
	art.SortOrder = in.SortOrder
	if in.IsActive != nil {
		art.IsActive = *in.IsActive
	}
	if err := s.db.Save(&art).Error; err != nil {
		return nil, err
	}
	dto := toDTO(art)
	return &dto, nil
}

func (s *Service) DeleteArticle(id string) error {
	res := s.db.Where("id = ?", id).Delete(&entities.FAQArticle{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (s *Service) MarkHelpful(id string) (int, error) {
	res := s.db.Model(&entities.FAQArticle{}).Where("id = ?", id).
		Update("helpful_count", gorm.Expr("helpful_count + 1"))
	if res.Error != nil {
		return 0, res.Error
	}
	if res.RowsAffected == 0 {
		return 0, gorm.ErrRecordNotFound
	}
	var art entities.FAQArticle
	_ = s.db.Where("id = ?", id).First(&art).Error
	return art.HelpfulCount, nil
}

// MatchArticles ranks FAQ articles against a customer query cleanly using keyword + title tokens.
func MatchArticles(query string, articles []FAQDTO) []FAQDTO {
	qLower := strings.ToLower(strings.TrimSpace(query))
	if qLower == "" {
		return nil
	}
	tokens := strings.Fields(strings.NewReplacer(",", " ", ".", " ", "?", " ", "!", " ", "/", " ").Replace(qLower))
	type scored struct {
		dto   FAQDTO
		score int
	}
	var list []scored
	for _, a := range articles {
		score := 0
		titleL := strings.ToLower(a.Title)
		kwL := strings.ToLower(a.Keywords)
		catL := strings.ToLower(a.Category)
		contentL := strings.ToLower(a.Content)
		for _, tok := range tokens {
			if len(tok) < 2 {
				continue
			}
			if strings.Contains(kwL, tok) {
				score += 5
			}
			if strings.Contains(titleL, tok) {
				score += 4
			}
			if strings.Contains(catL, tok) {
				score += 2
			}
			if strings.Contains(contentL, tok) {
				score += 1
			}
		}
		if score > 0 {
			list = append(list, scored{dto: a, score: score})
		}
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].score != list[j].score {
			return list[i].score > list[j].score
		}
		return list[i].dto.SortOrder < list[j].dto.SortOrder
	})
	limit := 3
	if len(list) < limit {
		limit = len(list)
	}
	out := make([]FAQDTO, 0, limit)
	for i := 0; i < limit; i++ {
		out = append(out, list[i].dto)
	}
	return out
}

func (s *Service) HandleChatbot(customerID, message string) (*ChatbotResponse, error) {
	msg := strings.TrimSpace(message)
	if msg == "" {
		return nil, errors.New("pesan pertanyaan wajib diisi")
	}

	alerts := make([]DiagnosticAlert, 0)

	// 1. Live diagnostic: unpaid/suspended check
	if customerID != "" {
		var unpaidCount int64
		_ = s.db.Table("invoices").Where("customer_id = ? AND LOWER(status) IN ('unpaid','pending','partial')", customerID).Count(&unpaidCount).Error
		if unpaidCount > 0 {
			alerts = append(alerts, DiagnosticAlert{
				Type:     "invoice",
				Severity: "warning",
				Title:    fmt.Sprintf("Terdapat %d tagihan belum lunas", unpaidCount),
				Detail:   "Pastikan layanan tidak sedang terisolir akibat tagihan jatuh tempo. Periksa tab Tagihan.",
			})
		}

		// 2. Live diagnostic: optical power check
		var latestONU entities.ONUReading
		if err := s.db.Where("customer_id = ?", customerID).Order("recorded_at DESC").First(&latestONU).Error; err == nil {
			if latestONU.Status == "critical" || latestONU.Status == "warning" {
				alerts = append(alerts, DiagnosticAlert{
					Type:     "optical",
					Severity: latestONU.Status,
					Title:    fmt.Sprintf("Redaman optik terukur %.2f dBm (%s)", latestONU.RxPowerDBm, latestONU.Status),
					Detail:   "Sinyal fiber ke modem terdeteksi melemah. Bila langkah mandiri tidak berhasil, lanjutkan buat tiket gangguan.",
				})
			}
		}

		// 3. Live diagnostic: active area outage check
		var cust entities.Customer
		if err := s.db.Where("id = ?", customerID).First(&cust).Error; err == nil {
			var inc entities.MassIncident
			if err := s.db.Where("status IN ('active','investigating') AND (area_id = ? OR (area_id IS NULL AND root_node_id IS NULL))", cust.AreaID).
				Order("detected_at DESC").First(&inc).Error; err == nil {
				etaTxt := "sedang diperkirakan"
				if inc.ETAAt != nil {
					etaTxt = inc.ETAAt.Format("02 Jan 15:04 WIB")
				}
				alerts = append(alerts, DiagnosticAlert{
					Type:     "outage",
					Severity: "critical",
					Title:    "Gangguan Massal Aktif: " + inc.Title,
					Detail:   fmt.Sprintf("Tim sedang menangani gangguan di area Anda. Estimasi pulih (ETA): %s.", etaTxt),
				})
			}
		}
	}

	articles, _ := s.ListArticles("", "", true)
	matched := MatchArticles(msg, articles)

	steps := make([]string, 0)
	var reply string
	shouldEscalate := false

	if len(matched) > 0 {
		top := matched[0]
		reply = fmt.Sprintf("Berdasarkan kendala \"%s\", berikut panduan penanganan mandiri **%s**:\n%s", msg, top.Title, top.Content)
		steps = append(steps, top.Steps...)
		shouldEscalate = strings.Contains(strings.ToLower(msg), "los") || strings.Contains(strings.ToLower(msg), "putus") || len(alerts) > 0
	} else {
		reply = "Maaf, panduan otomatis belum menemukan solusi spesifik untuk keluhan Anda. Silakan ikuti pengecekan dasar atau langsung buat tiket agar ditangani tim NOC/Teknisi."
		steps = []string{
			"Periksa adaptor listrik dan kabel fiber optik pada modem ONT.",
			"Restart modem selama 30 detik lalu periksa lampu indikator PON/LOS.",
			"Jika lampu LOS merah berkedip atau masih kendala, klik Buat Tiket Sekarang.",
		}
		shouldEscalate = true
	}

	return &ChatbotResponse{
		Reply:              reply,
		DiagnosticAlerts:   alerts,
		MatchedArticles:    matched,
		SuggestedSteps:     steps,
		ShouldCreateTicket: shouldEscalate,
		PrefillTicket: map[string]string{
			"title":       msg,
			"description": fmt.Sprintf("Kendala dilaporkan melalui Asisten Mandiri: %s", msg),
		},
	}, nil
}
