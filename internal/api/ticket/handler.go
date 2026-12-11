package ticketapi

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"skripsi-be/internal/audit"
	"skripsi-be/internal/helpers"
	"skripsi-be/internal/models/entities"
	"strconv"
	"time"

	"github.com/gofiber/fiber/v2"
)

type Handler struct{ svc *Service }

func NewHandler(s *Service) *Handler { return &Handler{s} }

func (h *Handler) List(c *fiber.Ctx) error {
	log.Printf("Ticket List handler called")

	// Debug: Check roles and assignments
	h.svc.repo.DebugRolesAndAssignments()

	// Get user role and ID from context (set by auth middleware)
	roleVal := c.Locals("role")
	role, _ := roleVal.(string)
	uidVal := c.Locals("user_id")
	userID, _ := uidVal.(string)

	// Check if history mode is requested (show all tickets regardless of assignment)
	historyMode := c.Query("history") == "true"
	mineOnly := c.Query("mine") == "true"
	scope := c.Query("scope")

	// Normalize role to handle different formats (e.g., "technician" vs "TECHNICIAN")
	normalizedRole := helpers.NormalizeRole(role)

	log.Printf("Ticket List: user role='%s' (normalized: '%s'), user_id='%s', history_mode=%v, mine=%v, scope=%s", role, normalizedRole, userID, historyMode, mineOnly, scope)

	var items []TicketWithAssignee
	var err error

	// For technicians: filter tickets UNLESS in history mode
	// In history mode, show all tickets from the table
	if normalizedRole == "TECHNICIAN" && userID != "" && !historyMode {
		if mineOnly {
			items, err = h.svc.repo.ListAssignedOrTeamForTechnician(userID)
		} else {
			items, err = h.svc.repo.ListForTechnician(userID)
		}
	} else {
		// For other roles (ADMIN, NOC, CUSTOMER_SERVICE) or technicians in history mode: show all tickets
		log.Printf("Ticket List: Returning all tickets (role=%s, history_mode=%v)", normalizedRole, historyMode)
		items, err = h.svc.repo.ListAll()
	}

	if err != nil {
		log.Printf("Ticket List error: %v", err)
		return helpers.ResponseUtils(c, 500, false, err.Error(), nil)
	}

	items = filterTicketsForScope(items, scope)

	log.Printf("Ticket List returned %d items", len(items))
	return helpers.ResponseUtils(c, 200, true, "ok", items)
}

func (h *Handler) Create(c *fiber.Ctx) error {
	var in struct {
		CustomerID       string  `json:"customer_id"`
		Title            string  `json:"title"`
		Description      *string `json:"description"`
		Type             *string `json:"type"`
		AutoClassify     bool    `json:"auto_classify"`     // New field for auto-classification
		Classification   string  `json:"classification"`    // Legacy field for backward compatibility
		ClassificationID string  `json:"classification_id"` // New field for classification system
		ImgCS            *string `json:"img_cs"`            // Optional: CS image filename from upload API
		Priority         string  `json:"priority"`
		ScheduledAt      string  `json:"scheduled_at"`
	}
	if err := c.BodyParser(&in); err != nil {
		return helpers.ResponseUtils(c, 400, false, err.Error(), nil)
	}
	// assigned_to must reference users.id → use authenticated user id from token
	uidVal := c.Locals("user_id")
	uid, _ := uidVal.(string)
	if uid == "" {
		return helpers.ResponseUtils(c, 401, false, "Tidak terotorisasi", nil)
	}

	schedAt, schedErr := parseFlexibleDateTime(in.ScheduledAt)
	if schedErr != nil {
		return helpers.ResponseUtils(c, 400, false, schedErr.Error(), nil)
	}

	t := entities.TroubleTicket{
		CustomerID:  in.CustomerID,
		Title:       in.Title,
		Description: in.Description,
		Type:        in.Type,
		AssignedTo:  &uid,
		Priority:    in.Priority,
		ScheduledAt: schedAt,
	}

	// Persist CS image filename if provided
	if in.ImgCS != nil && *in.ImgCS != "" {
		t.ImgCS = in.ImgCS
	}

	// Use new classification_id field, fallback to legacy classification field
	classification := in.ClassificationID
	if classification == "" {
		classification = in.Classification
	}
	// Default to "gangguan" if no classification provided
	if classification == "" {
		classification = "gangguan"
	}

	// Auto-classify using SVM ONLY for gangguan tickets
	// PSB, dismantle, and lainnya tickets should NOT have type field set
	if classification == "gangguan" && (in.AutoClassify || in.Type == nil) {
		log.Printf("Auto-classifying gangguan ticket: %s", in.Title)

		// Initialize ML service
		mlService := NewMLService()

		// Classify the ticket
		mlClassification, err := mlService.ClassifyTroubleTicket(in.Title)
		if err != nil {
			log.Printf("SVM classification failed: %v", err)
			// Continue without classification if ML fails
		} else {
			// Map ML classifier result to trouble type ID
			troubleTypeID, err := h.svc.repo.GetOrCreateTroubleTypeID(mlClassification.Type)
			if err != nil {
				log.Printf("Failed to get/create trouble type ID for '%s': %v", mlClassification.Type, err)
				// Continue without classification if mapping fails
			} else {
				t.Type = &troubleTypeID
				log.Printf("SVM classified ticket as: %s (confidence: %.2f) -> mapped to trouble type ID: %s",
					mlClassification.Type, mlClassification.Confidence, troubleTypeID)
			}
		}
	} else if classification != "gangguan" {
		// For PSB, dismantle, and lainnya: explicitly set Type to nil (leave empty)
		log.Printf("Non-gangguan ticket (%s) - type field will be left empty", classification)
		t.Type = nil
	}

	out, err := h.svc.CreateCS(t, classification)
	if err != nil {
		return helpers.ResponseUtils(c, 500, false, err.Error(), nil)
	}
	audit.RecordFromCtx(h.svc.repo.DB, c, audit.ActionCreate, audit.EntityWorkOrder, fmt.Sprintf("%d", out.ID), nil, out, map[string]any{"classification": classification})
	return helpers.ResponseUtils(c, 201, true, "created", out)
}

// ClassifyTicket classifies a trouble ticket using SVM
func (h *Handler) ClassifyTicket(c *fiber.Ctx) error {
	var in struct {
		Title string `json:"title"`
	}
	if err := c.BodyParser(&in); err != nil {
		return helpers.ResponseUtils(c, 400, false, err.Error(), nil)
	}

	if in.Title == "" {
		return helpers.ResponseUtils(c, 400, false, "Judul wajib diisi", nil)
	}

	// Initialize ML service
	mlService := NewMLService()

	// Classify the ticket
	classification, err := mlService.ClassifyTroubleTicket(in.Title)
	if err != nil {
		return helpers.ResponseUtils(c, 500, false, err.Error(), nil)
	}

	return helpers.ResponseUtils(c, 200, true, "Klasifikasi berhasil", classification)
}

// GetMLStats returns ML classifier statistics
func (h *Handler) GetMLStats(c *fiber.Ctx) error {
	mlService := NewMLService()
	stats := mlService.GetClassificationStats()

	return helpers.ResponseUtils(c, 200, true, "Statistik ML berhasil diambil", stats)
}

func idParam(c *fiber.Ctx) (uint64, error) { return strconv.ParseUint(c.Params("id"), 10, 64) }

func (h *Handler) SendToNOC(c *fiber.Ctx) error {
	id, err := idParam(c)
	if err != nil {
		return helpers.ResponseUtils(c, 400, false, "ID tidak valid", nil)
	}

	// Parse multipart form (note + optional image)
	log.Printf("SendToNOC Handler: Parsing multipart form for ticket %d", id)
	form, err := c.MultipartForm()
	if err != nil {
		log.Printf("SendToNOC Handler: Failed to parse multipart form: %v", err)
		return helpers.ResponseUtils(c, 400, false, "Gagal memparse formulir multipart", nil)
	}

	log.Printf("SendToNOC Handler: Form values: %v", form.Value)
	log.Printf("SendToNOC Handler: Form files: %v", form.File)

	notes := form.Value["note"]
	if len(notes) == 0 {
		log.Printf("SendToNOC Handler: No note provided in form")
		return helpers.ResponseUtils(c, 400, false, "Catatan wajib diisi", nil)
	}
	note := notes[0]
	log.Printf("SendToNOC Handler: Note received: %s", note)

	var imageFilename *string
	if files := form.File["image"]; len(files) > 0 {
		log.Printf("SendToNOC Handler: Processing image file")
		file := files[0]
		log.Printf("SendToNOC Handler: Image file name: %s, size: %d", file.Filename, file.Size)
		if file.Size > 20*1024*1024 {
			return helpers.ResponseUtils(c, 400, false, "Ukuran file gambar terlalu besar (maks 10MB)", nil)
		}
		uploadDir := "uploads/cs-images"
		if err := os.MkdirAll(uploadDir, 0755); err != nil {
			return helpers.ResponseUtils(c, 500, false, "Gagal membuat direktori upload", nil)
		}
		ext := filepath.Ext(file.Filename)
		filename := fmt.Sprintf("%d-cs%s", id, ext)
		fullPath := filepath.Join(uploadDir, filename)
		log.Printf("SendToNOC Handler: Saving image to: %s", fullPath)
		if err := c.SaveFile(file, fullPath); err != nil {
			log.Printf("SendToNOC Handler: Failed to save image: %v", err)
			return helpers.ResponseUtils(c, 500, false, "Gagal menyimpan file gambar", nil)
		}
		log.Printf("SendToNOC Handler: Image saved successfully")
		imageFilename = &filename
	} else {
		log.Printf("SendToNOC Handler: No image file provided")
	}

	out, err := h.svc.SendToNOC(id, note, imageFilename)
	if err != nil {
		return helpers.ResponseUtils(c, 500, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, 200, true, "ok", out)
}

func (h *Handler) NOCSolved(c *fiber.Ctx) error {
	id, err := idParam(c)
	if err != nil {
		return helpers.ResponseUtils(c, 400, false, "ID tidak valid", nil)
	}
	var body struct {
		Note string `json:"note"`
	}
	_ = c.BodyParser(&body)
	out, err := h.svc.NOCSolved(id, body.Note)
	if err != nil {
		return helpers.ResponseUtils(c, 500, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, 200, true, "ok", out)
}

// SendToCS allows NOC (or ADMIN) to send the ticket back to Customer Service with a note
func (h *Handler) SendToCS(c *fiber.Ctx) error {
	id, err := idParam(c)
	if err != nil {
		return helpers.ResponseUtils(c, 400, false, "ID tidak valid", nil)
	}

	// Parse multipart form
	form, err := c.MultipartForm()
	if err != nil {
		return helpers.ResponseUtils(c, 400, false, "Gagal memparse formulir multipart", nil)
	}

	// Get note from form
	notes := form.Value["note"]
	if len(notes) == 0 || notes[0] == "" {
		return helpers.ResponseUtils(c, 400, false, "Catatan wajib diisi", nil)
	}
	note := notes[0]

	// Get type from form
	var tType *string
	if types := form.Value["type"]; len(types) > 0 && types[0] != "" {
		tType = &types[0]
	}

	// Get uploaded image file
	var imageFilename *string

	// Handle image file
	if files := form.File["image"]; len(files) > 0 {
		file := files[0]
		if file.Size > 20*1024*1024 { // 10MB limit
			return helpers.ResponseUtils(c, 400, false, "Ukuran file gambar terlalu besar (maks 10MB)", nil)
		}

		// Create uploads directory if not exists
		uploadDir := "uploads/noc-images"
		if err := os.MkdirAll(uploadDir, 0755); err != nil {
			return helpers.ResponseUtils(c, 500, false, "Gagal membuat direktori upload", nil)
		}

		// Generate filename
		ext := filepath.Ext(file.Filename)
		filename := fmt.Sprintf("%d-noc%s", id, ext)
		filepath := filepath.Join(uploadDir, filename)

		// Save file
		if err := c.SaveFile(file, filepath); err != nil {
			return helpers.ResponseUtils(c, 500, false, "Gagal menyimpan file gambar", nil)
		}

		// Store filename for database
		imageFilename = &filename
	}

	out, err := h.svc.SendToCS(id, note, tType, imageFilename)
	if err != nil {
		return helpers.ResponseUtils(c, 500, false, err.Error(), nil)
	}

	return helpers.ResponseUtils(c, 200, true, "Tiket berhasil dikirim ke CS", fiber.Map{
		"ticket_id":        out.ID,
		"note":             out.NOCNote,
		"type":             out.Type,
		"img_noc":          out.ImgNOC,
		"current_assignee": out.CurrentAssignee,
	})
}

func (h *Handler) NOCPhysical(c *fiber.Ctx) error {
	id, err := idParam(c)
	if err != nil {
		return helpers.ResponseUtils(c, 400, false, "ID tidak valid", nil)
	}
	var body struct {
		Note string `json:"note"`
	}
	_ = c.BodyParser(&body)
	out, err := h.svc.NOCPhysical(id, body.Note)
	if err != nil {
		return helpers.ResponseUtils(c, 500, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, 200, true, "ok", out)
}

func (h *Handler) AssignTechnician(c *fiber.Ctx) error {
	id, err := idParam(c)
	if err != nil {
		return helpers.ResponseUtils(c, 400, false, "ID tidak valid", nil)
	}
	// No longer require technician_id - assign to TECHNICIAN role in general
	beforeTicket, _ := h.svc.repo.GetTicketByID(id)
	out, err := h.svc.AssignTechnician(id)
	if err != nil {
		return helpers.ResponseUtils(c, 500, false, err.Error(), nil)
	}
	audit.RecordFromCtx(h.svc.repo.DB, c, audit.ActionUpdate, audit.EntityWorkOrder, fmt.Sprintf("%d", id),
		map[string]any{"status": beforeTicket.Status, "assigned_to": beforeTicket.AssignedTo},
		map[string]any{"status": out.Status, "assigned_to": out.AssignedTo},
		map[string]any{"operation": "assign_technician"})
	return helpers.ResponseUtils(c, 200, true, "ok", out)
}

func (h *Handler) TechnicianResolve(c *fiber.Ctx) error {
	id, err := idParam(c)
	if err != nil {
		return helpers.ResponseUtils(c, 400, false, "ID tidak valid", nil)
	}
	var body struct {
		Note string `json:"note"`
	}
	_ = c.BodyParser(&body)
	beforeTicket, _ := h.svc.repo.GetTicketByID(id)
	out, err := h.svc.TechnicianResolve(id, body.Note)
	if err != nil {
		return helpers.ResponseUtils(c, 500, false, err.Error(), nil)
	}
	audit.RecordFromCtx(h.svc.repo.DB, c, audit.ActionUpdate, audit.EntityWorkOrder, fmt.Sprintf("%d", id),
		map[string]any{"status": beforeTicket.Status},
		map[string]any{"status": out.Status, "note": body.Note},
		map[string]any{"operation": "technician_resolve"})
	return helpers.ResponseUtils(c, 200, true, "ok", out)
}

func (h *Handler) CSResolve(c *fiber.Ctx) error {
	id, err := idParam(c)
	if err != nil {
		return helpers.ResponseUtils(c, 400, false, "ID tidak valid", nil)
	}
	var body struct {
		Note string `json:"note"`
	}
	if err := c.BodyParser(&body); err != nil {
		return helpers.ResponseUtils(c, 400, false, err.Error(), nil)
	}
	beforeTicket, _ := h.svc.repo.GetTicketByID(id)
	out, err := h.svc.CSResolve(id, body.Note)
	if err != nil {
		return helpers.ResponseUtils(c, 500, false, err.Error(), nil)
	}
	audit.RecordFromCtx(h.svc.repo.DB, c, audit.ActionUpdate, audit.EntityWorkOrder, fmt.Sprintf("%d", id),
		map[string]any{"status": beforeTicket.Status},
		map[string]any{"status": out.Status, "note": body.Note},
		map[string]any{"operation": "cs_resolve"})
	return helpers.ResponseUtils(c, 200, true, "ok", out)
}

// AddTechnicianNote allows technician to add a note to a ticket
func (h *Handler) AddTechnicianNote(c *fiber.Ctx) error {
	// Add panic recovery
	defer func() {
		if r := recover(); r != nil {
			log.Printf("AddTechnicianNote: PANIC recovered: %v", r)
		}
	}()

	log.Printf("AddTechnicianNote: Starting request for ticket ID: %s", c.Params("id"))

	id, err := idParam(c)
	if err != nil {
		log.Printf("AddTechnicianNote: Invalid ID parameter: %v", err)
		return helpers.ResponseUtils(c, 400, false, "ID tidak valid", nil)
	}

	log.Printf("AddTechnicianNote: Parsing multipart form for ticket ID: %d", id)
	log.Printf("AddTechnicianNote: Content-Type header: %s", c.Get("Content-Type"))

	// Parse multipart form
	form, err := c.MultipartForm()
	if err != nil {
		log.Printf("AddTechnicianNote: Failed to parse multipart form: %v", err)
		log.Printf("AddTechnicianNote: Request body size: %d", len(c.Body()))
		return helpers.ResponseUtils(c, 400, false, "Gagal memparse formulir multipart", nil)
	}

	log.Printf("AddTechnicianNote: Successfully parsed multipart form")

	// Get note from form
	notes := form.Value["note"]
	if len(notes) == 0 || notes[0] == "" {
		log.Printf("AddTechnicianNote: Note is required but not provided")
		return helpers.ResponseUtils(c, 400, false, "Catatan wajib diisi", nil)
	}
	note := notes[0]
	log.Printf("AddTechnicianNote: Note received: %s", note)

	// Get uploaded files
	var imgTechBfPath, imgTechAfPath *string

	log.Printf("AddTechnicianNote: Checking for uploaded files")
	log.Printf("AddTechnicianNote: Available form fields: %v", form.Value)
	log.Printf("AddTechnicianNote: Available file fields: %v", form.File)

	// Handle img_tech_bf file - using exact same logic as SendToCS
	if files := form.File["img_tech_bf"]; len(files) > 0 {
		log.Printf("AddTechnicianNote: Processing img_tech_bf file")
		file := files[0]
		log.Printf("AddTechnicianNote: img_tech_bf file size: %d bytes", file.Size)
		log.Printf("AddTechnicianNote: img_tech_bf filename: %s", file.Filename)

		if file.Size > 20*1024*1024 { // 10MB limit
			log.Printf("AddTechnicianNote: img_tech_bf file too large: %d bytes", file.Size)
			return helpers.ResponseUtils(c, 400, false, "File gambar sebelum terlalu besar (maks 10MB)", nil)
		}

		// Create uploads directory if not exists - using separate directory
		uploadDir := "uploads/technician-images"
		log.Printf("AddTechnicianNote: Creating upload directory: %s", uploadDir)
		if err := os.MkdirAll(uploadDir, 0755); err != nil {
			log.Printf("AddTechnicianNote: Failed to create upload directory: %v", err)
			return helpers.ResponseUtils(c, 500, false, "Gagal membuat direktori upload", nil)
		}

		// Generate filename - using same pattern as SendToCS
		ext := filepath.Ext(file.Filename)
		filename := fmt.Sprintf("%d-bf%s", id, ext)
		filepath := filepath.Join(uploadDir, filename)
		log.Printf("AddTechnicianNote: Saving img_tech_bf to: %s", filepath)

		// Save file - using exact same logic as SendToCS
		if err := c.SaveFile(file, filepath); err != nil {
			log.Printf("AddTechnicianNote: Failed to save img_tech_bf file: %v", err)
			return helpers.ResponseUtils(c, 500, false, "Gagal menyimpan file gambar sebelum", nil)
		}

		log.Printf("AddTechnicianNote: Successfully saved img_tech_bf file")

		// Store filename for database
		imgTechBfPath = &filename
	}

	// Handle img_tech_af file - using exact same logic as SendToCS
	if files := form.File["img_tech_af"]; len(files) > 0 {
		file := files[0]
		if file.Size > 20*1024*1024 { // 10MB limit
			return helpers.ResponseUtils(c, 400, false, "File gambar sesudah terlalu besar (maks 10MB)", nil)
		}

		// Create uploads directory if not exists - using separate directory
		uploadDir := "uploads/technician-images"
		if err := os.MkdirAll(uploadDir, 0755); err != nil {
			return helpers.ResponseUtils(c, 500, false, "Gagal membuat direktori upload", nil)
		}

		// Generate filename - using same pattern as SendToCS
		ext := filepath.Ext(file.Filename)
		filename := fmt.Sprintf("%d-af%s", id, ext)
		filepath := filepath.Join(uploadDir, filename)

		// Save file - using exact same logic as SendToCS
		if err := c.SaveFile(file, filepath); err != nil {
			return helpers.ResponseUtils(c, 500, false, "Gagal menyimpan file gambar sesudah", nil)
		}

		// Store filename for database
		imgTechAfPath = &filename
	}

	log.Printf("AddTechnicianNote: Calling service with note: %s, imgTechBfPath: %v, imgTechAfPath: %v", note, imgTechBfPath, imgTechAfPath)

	out, err := h.svc.AddTechnicianNote(id, note, imgTechBfPath, imgTechAfPath)
	if err != nil {
		log.Printf("AddTechnicianNote: Service error: %v", err)
		return helpers.ResponseUtils(c, 500, false, err.Error(), nil)
	}

	log.Printf("AddTechnicianNote: Service call successful, returning response")
	return helpers.ResponseUtils(c, 200, true, "Catatan teknisi dan gambar berhasil ditambahkan", fiber.Map{
		"ticket_id":       out.ID,
		"technician_note": out.TechnicianNote,
		"img_tech_bf":     out.ImgTechBF,
		"img_tech_af":     out.ImgTechAF,
		"img_cs":          out.ImgCS,
		"img_noc":         out.ImgNOC,
	})
}

// Accept ticket by technician
func (h *Handler) Accept(c *fiber.Ctx) error {
	id, err := idParam(c)
	if err != nil {
		return helpers.ResponseUtils(c, 400, false, "ID tidak valid", nil)
	}
	uidVal := c.Locals("user_id")
	uid, _ := uidVal.(string)
	beforeTicket, _ := h.svc.repo.GetTicketByID(id)
	out, err := h.svc.AcceptTicket(id, uid)
	if err != nil {
		return helpers.ResponseUtils(c, 400, false, err.Error(), nil)
	}
	audit.RecordFromCtx(h.svc.repo.DB, c, audit.ActionUpdate, audit.EntityWorkOrder, fmt.Sprintf("%d", id),
		map[string]any{"status": beforeTicket.Status, "assigned_to": beforeTicket.AssignedTo},
		map[string]any{"status": out.Status, "assigned_to": out.AssignedTo},
		map[string]any{"operation": "accept"})
	return helpers.ResponseUtils(c, 200, true, "ok", out)
}

// TechnicianOTW marks the technician as on the way and sends WA notification to customer.
func (h *Handler) TechnicianOTW(c *fiber.Ctx) error {
	id, err := idParam(c)
	if err != nil {
		return helpers.ResponseUtils(c, 400, false, "ID tidak valid", nil)
	}
	uid, _ := c.Locals("user_id").(string)
	beforeTicket, _ := h.svc.repo.GetTicketByID(id)
	out, err := h.svc.MarkTechnicianOTW(id, uid)
	if err != nil {
		return helpers.ResponseUtils(c, 400, false, err.Error(), nil)
	}
	audit.RecordFromCtx(h.svc.repo.DB, c, audit.ActionUpdate, audit.EntityWorkOrder, fmt.Sprintf("%d", id),
		map[string]any{"status": beforeTicket.Status},
		map[string]any{"status": out.Status},
		map[string]any{"operation": "technician_otw"})
	return helpers.ResponseUtils(c, 200, true, "Notifikasi teknisi OTW dikirim", out)
}

// Set technician team composition
func (h *Handler) SetTeam(c *fiber.Ctx) error {
	id, err := idParam(c)
	if err != nil {
		return helpers.ResponseUtils(c, 400, false, "ID tidak valid", nil)
	}
	var body struct {
		Members []struct {
			UserID string `json:"user_id"`
			Role   string `json:"role"`
		} `json:"members"`
	}
	if err := c.BodyParser(&body); err != nil {
		return helpers.ResponseUtils(c, 400, false, err.Error(), nil)
	}
	members := make([]entities.TechnicianTeamMember, 0, len(body.Members))
	for _, m := range body.Members {
		members = append(members, entities.TechnicianTeamMember{UserID: m.UserID, Role: m.Role})
	}
	if err := h.svc.SetTeam(id, members); err != nil {
		return helpers.ResponseUtils(c, 400, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, 200, true, "ok", nil)
}

// Add troubleshooting step (multipart for image)
func (h *Handler) AddStep(c *fiber.Ctx) error {
	id, err := idParam(c)
	if err != nil {
		return helpers.ResponseUtils(c, 400, false, "ID tidak valid", nil)
	}
	// Parse multipart form
	form, err := c.MultipartForm()
	if err != nil {
		return helpers.ResponseUtils(c, 400, false, "Gagal memparse formulir multipart", nil)
	}
	desc := ""
	if vals := form.Value["description"]; len(vals) > 0 {
		desc = vals[0]
	}
	// Save step first
	step := entities.TicketStep{Description: desc}
	if err := h.svc.AddStep(id, step); err != nil {
		return helpers.ResponseUtils(c, 400, false, err.Error(), nil)
	}
	// We need the created step id → fetch count and infer last? Better: create via repo directly and return with ID.
	// Simplify: re-add using repo to get ID
	// Create step explicitly to get ID
	s := entities.TicketStep{TicketID: id, Description: desc}
	if err := h.svc.repo.AddTicketStep(&s); err != nil {
		return helpers.ResponseUtils(c, 500, false, "Gagal membuat langkah", nil)
	}
	// Handle multiple files
	var saved []string
	if files := form.File["images"]; len(files) > 0 {
		uploadDir := "uploads/tickets"
		if err := os.MkdirAll(uploadDir, 0755); err != nil {
			return helpers.ResponseUtils(c, 500, false, "Gagal membuat direktori upload", nil)
		}
		for _, file := range files {
			if file.Size > 20*1024*1024 {
				continue
			}
			filename := fmt.Sprintf("%d-step-%d-%s", id, time.Now().UnixNano(), filepath.Ext(file.Filename))
			full := filepath.Join(uploadDir, filename)
			if err := c.SaveFile(file, full); err == nil {
				saved = append(saved, filename)
			}
		}
		if err := h.svc.AddStepImages(s.ID, saved); err != nil {
			return helpers.ResponseUtils(c, 500, false, "Gagal menyimpan gambar langkah", nil)
		}
	}
	return helpers.ResponseUtils(c, 200, true, "ok", fiber.Map{"step_id": s.ID, "images": saved})
}

// Verify and close by CS
func (h *Handler) VerifyAndClose(c *fiber.Ctx) error {
	id, err := idParam(c)
	if err != nil {
		return helpers.ResponseUtils(c, 400, false, "ID tidak valid", nil)
	}
	uidVal := c.Locals("user_id")
	uid, _ := uidVal.(string)
	beforeTicket, _ := h.svc.repo.GetTicketByID(id)
	out, err := h.svc.VerifyAndClose(id, uid)
	if err != nil {
		return helpers.ResponseUtils(c, 400, false, err.Error(), nil)
	}
	audit.RecordFromCtx(h.svc.repo.DB, c, audit.ActionUpdate, audit.EntityWorkOrder, fmt.Sprintf("%d", id),
		map[string]any{"status": beforeTicket.Status},
		map[string]any{"status": out.Status, "verified_by": uid},
		map[string]any{"operation": "verify_close"})
	return helpers.ResponseUtils(c, 200, true, "ok", out)
}

func (h *Handler) ReportByType(c *fiber.Ctx) error {
	startDate := c.Query("start_date")
	endDate := c.Query("end_date")

	rows, err := h.svc.repo.CountByType(startDate, endDate)
	if err != nil {
		return helpers.ResponseUtils(c, 500, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, 200, true, "ok", rows)
}

// GET trouble types lookup
func (h *Handler) TroubleTypes(c *fiber.Ctx) error {
	log.Printf("TroubleTypes handler called")

	rows, err := h.svc.repo.AllTroubleTypes()
	if err != nil {
		log.Printf("TroubleTypes error: %v", err)
		return helpers.ResponseUtils(c, 500, false, err.Error(), nil)
	}

	log.Printf("TroubleTypes returned %d items", len(rows))
	return helpers.ResponseUtils(c, 200, true, "ok", rows)
}

// GET hotspots by customer geolocation
func (h *Handler) HotLocations(c *fiber.Ctx) error {
	rows, err := h.svc.repo.HotLocations()
	if err != nil {
		return helpers.ResponseUtils(c, 500, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, 200, true, "ok", rows)
}

// POST create trouble type
func (h *Handler) CreateTroubleType(c *fiber.Ctx) error {
	var in struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := c.BodyParser(&in); err != nil {
		return helpers.ResponseUtils(c, 400, false, err.Error(), nil)
	}

	troubleType := entities.TroubleTypeRow{
		ID:   in.ID,
		Name: &in.Name,
	}

	err := h.svc.repo.CreateTroubleType(troubleType)
	if err != nil {
		return helpers.ResponseUtils(c, 500, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, 201, true, "created", troubleType)
}

// GET /api/tickets/updates?since=RFC3339
func (h *Handler) UpdatesSince(c *fiber.Ctx) error {
	sinceStr := c.Query("since")
	if sinceStr == "" {
		// default to 60 seconds ago
		since := time.Now().Add(-60 * time.Second)
		sinceStr = since.Format(time.RFC3339)
	}
	since, err := time.Parse(time.RFC3339, sinceStr)
	if err != nil {
		return helpers.ResponseUtils(c, 400, false, "Timestamp tidak valid", nil)
	}

	roleVal := c.Locals("role")
	role, _ := roleVal.(string)
	normalized := helpers.NormalizeRole(role)

	uidVal := c.Locals("user_id")
	userID, _ := uidVal.(string)

	items, err := h.svc.repo.UpdatesSinceForRole(since, normalized, userID)
	if err != nil {
		return helpers.ResponseUtils(c, 500, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, 200, true, "ok", items)
}

func (h *Handler) UploadNOCImage(c *fiber.Ctx) error {
	// Parse multipart form
	file, err := c.FormFile("image")
	if err != nil {
		return helpers.ResponseUtils(c, 400, false, "File gambar tidak disediakan", nil)
	}

	// Validate file type
	if !isValidImageType(file.Header.Get("Content-Type")) {
		return helpers.ResponseUtils(c, 400, false, "Tipe file tidak valid. Hanya gambar yang diizinkan", nil)
	}

	// Validate file size (10MB limit)
	if file.Size > 20*1024*1024 {
		return helpers.ResponseUtils(c, 400, false, "Ukuran file terlalu besar. Maksimum 10MB", nil)
	}

	// Generate unique filename
	filename := generateUniqueFilename(file.Filename)

	// Save file to uploads directory
	uploadDir := "./uploads/noc-images"
	if err := os.MkdirAll(uploadDir, 0755); err != nil {
		return helpers.ResponseUtils(c, 500, false, "Gagal membuat direktori upload", nil)
	}

	filepath := uploadDir + "/" + filename
	if err := c.SaveFile(file, filepath); err != nil {
		return helpers.ResponseUtils(c, 500, false, "Gagal menyimpan file", nil)
	}

	return helpers.ResponseUtils(c, 200, true, "Gambar berhasil diunggah", map[string]string{
		"filename": filename,
	})
}

func isValidImageType(contentType string) bool {
	validTypes := []string{
		"image/jpeg",
		"image/jpg",
		"image/png",
		"image/gif",
		"image/webp",
	}

	for _, validType := range validTypes {
		if contentType == validType {
			return true
		}
	}
	return false
}

func generateUniqueFilename(originalName string) string {
	ext := filepath.Ext(originalName)
	timestamp := time.Now().UnixNano()
	randomStr := fmt.Sprintf("%d", timestamp)
	return randomStr + ext
}

// MarkTechnicianCompleted allows technician to mark their work as completed
func (h *Handler) MarkTechnicianCompleted(c *fiber.Ctx) error {
	id, err := idParam(c)
	if err != nil {
		return helpers.ResponseUtils(c, 400, false, err.Error(), nil)
	}

	// Get technician user ID from token
	technicianUserID := c.Locals("user_id").(string)
	if technicianUserID == "" {
		return helpers.ResponseUtils(c, 401, false, "ID pengguna teknisi tidak ditemukan", nil)
	}

	result, err := h.svc.MarkTechnicianCompleted(id, technicianUserID)
	if err != nil {
		return helpers.ResponseUtils(c, 500, false, err.Error(), nil)
	}

	return helpers.ResponseUtils(c, 200, true, "Pekerjaan teknisi ditandai sebagai selesai", result)
}

// (removed duplicate SetNetworkArchitecture; see technician_handler.go)

// ValidateAndSetTeam validates and sets technician team composition
func (h *Handler) ValidateAndSetTeam(c *fiber.Ctx) error {
	id, err := idParam(c)
	if err != nil {
		return helpers.ResponseUtils(c, 400, false, err.Error(), nil)
	}

	var in struct {
		TeamMembers []entities.TechnicianTeamMember `json:"team_members"`
	}
	if err := c.BodyParser(&in); err != nil {
		return helpers.ResponseUtils(c, 400, false, err.Error(), nil)
	}

	if err := h.svc.ValidateAndSetTeam(id, in.TeamMembers); err != nil {
		return helpers.ResponseUtils(c, 400, false, err.Error(), nil)
	}

	return helpers.ResponseUtils(c, 200, true, "Komposisi tim berhasil diatur", nil)
}

// GetTechnicianTeamMembers gets all team members for a ticket
func (h *Handler) GetTechnicianTeamMembers(c *fiber.Ctx) error {
	id, err := idParam(c)
	if err != nil {
		return helpers.ResponseUtils(c, 400, false, err.Error(), nil)
	}

	members, err := h.svc.GetTechnicianTeamMembers(id)
	if err != nil {
		return helpers.ResponseUtils(c, 500, false, err.Error(), nil)
	}

	return helpers.ResponseUtils(c, 200, true, "Anggota tim berhasil diambil", members)
}
