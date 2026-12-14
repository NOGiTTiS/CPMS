package controllers

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"tunorth-cpms-backend/internal/config"
	"tunorth-cpms-backend/internal/database"
	"tunorth-cpms-backend/internal/models"
	"tunorth-cpms-backend/internal/services"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type StepSubmissionController struct {
	db       *gorm.DB
	cfg      *config.Config
	telegram *services.TelegramService
}

func NewStepSubmissionController(db *gorm.DB, cfg *config.Config, tg *services.TelegramService) *StepSubmissionController {
	return &StepSubmissionController{db: db, cfg: cfg, telegram: tg}
}

// ----------------------------------------------------
// PROJECT STEPS (CRUD)
// ----------------------------------------------------

func (ssc *StepSubmissionController) ListSteps(c *fiber.Ctx) error {
	userRole, _ := c.Locals("userRole").(models.UserRole)
	academicYear := strings.TrimSpace(c.Query("academic_year"))

	query := ssc.db.Model(&models.ProjectStep{}).Order("step_order ASC")

	// Students only see active steps of their own academic year
	if userRole == models.RoleStudent {
		query = query.Where("is_active = true")
		if academicYear == "" {
			userID, _ := c.Locals("userID").(uuid.UUID)
			var user models.User
			if err := ssc.db.Select("academic_year").Where("id = ?", userID).First(&user).Error; err == nil && user.AcademicYear != nil && *user.AcademicYear != "" {
				academicYear = *user.AcademicYear
			} else {
				academicYear = database.GetCurrentAcademicYear(ssc.db)
			}
		}
	}

	if academicYear != "" && academicYear != "ALL" {
		query = query.Where("academic_year = ?", academicYear)
	}

	var steps []models.ProjectStep
	if err := query.Find(&steps).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"success": false, "message": "Failed to fetch steps"})
	}

	return c.JSON(fiber.Map{
		"success": true,
		"count":   len(steps),
		"data":    steps,
	})
}

func (ssc *StepSubmissionController) GetStepByID(c *fiber.Ctx) error {
	idParam := c.Params("id")
	stepID, err := uuid.Parse(idParam)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"success": false, "message": "Invalid step ID"})
	}

	var step models.ProjectStep
	if err := ssc.db.Where("id = ?", stepID).First(&step).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"success": false, "message": "Step not found"})
	}

	return c.JSON(fiber.Map{
		"success": true,
		"data":    step,
	})
}

func parseStepDeadline(raw *string) (*time.Time, error) {
	if raw == nil {
		return nil, nil
	}
	s := strings.TrimSpace(*raw)
	if s == "" {
		return nil, nil
	}

	for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
		if t, err := time.Parse(layout, s); err == nil {
			return &t, nil
		}
	}

	loc, err := time.LoadLocation("Asia/Bangkok")
	if err != nil {
		loc = time.FixedZone("Asia/Bangkok", 7*3600)
	}

	localLayouts := []string{
		"2006-01-02T15:04",
		"2006-01-02T15:04:05",
		"2006-01-02 15:04",
		"2006-01-02 15:04:05",
		"2006-01-02",
	}
	for _, layout := range localLayouts {
		if t, err := time.ParseInLocation(layout, s, loc); err == nil {
			return &t, nil
		}
	}

	return nil, fmt.Errorf("invalid deadline format")
}

func trimOptionalString(raw *string) *string {
	if raw == nil {
		return nil
	}
	s := strings.TrimSpace(*raw)
	if s == "" {
		return nil
	}
	return &s
}

type CreateStepRequest struct {
	StepName        string  `json:"step_name"`
	Description     *string `json:"description"`
	StepOrder       int     `json:"step_order"`
	FileFormPath    *string `json:"file_form_path"`
	FileExamplePath *string `json:"file_example_path"`
	Deadline        *string `json:"deadline"`
	IsActive        bool    `json:"is_active"`
	MaxScore        float64 `json:"max_score"`
	AcademicYear    string  `json:"academic_year"`
}

func (ssc *StepSubmissionController) CreateStep(c *fiber.Ctx) error {
	var req CreateStepRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"success": false, "message": "Invalid request body"})
	}

	req.StepName = strings.TrimSpace(req.StepName)
	if req.StepName == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"success": false, "message": "Step name is required"})
	}

	deadline, err := parseStepDeadline(req.Deadline)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"success": false, "message": "รูปแบบวันกำหนดส่ง (deadline) ไม่ถูกต้อง"})
	}

	academicYear := strings.TrimSpace(req.AcademicYear)
	if academicYear == "" {
		academicYear = database.GetCurrentAcademicYear(ssc.db)
	}

	if req.StepOrder <= 0 {
		var maxOrder int
		row := ssc.db.Model(&models.ProjectStep{}).Where("academic_year = ?", academicYear).Select("COALESCE(MAX(step_order), 0)").Row()
		_ = row.Scan(&maxOrder)
		req.StepOrder = maxOrder + 1
	}

	if req.MaxScore <= 0 {
		req.MaxScore = 10.0
	}

	step := models.ProjectStep{
		StepName:        req.StepName,
		Description:     req.Description,
		StepOrder:       req.StepOrder,
		FileFormPath:    trimOptionalString(req.FileFormPath),
		FileExamplePath: trimOptionalString(req.FileExamplePath),
		Deadline:        deadline,
		IsActive:        req.IsActive,
		MaxScore:        req.MaxScore,
		AcademicYear:    academicYear,
	}

	if err := ssc.db.Create(&step).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"success": false, "message": "Failed to create step"})
	}

	userID, _ := c.Locals("userID").(uuid.UUID)
	services.LogActivity(ssc.db, &userID, "ADMIN", "CREATE_STEP", fmt.Sprintf("Created step %d: %s (%s)", step.StepOrder, step.StepName, step.AcademicYear), c.IP())

	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"success": true,
		"message": "Project step created successfully",
		"data":    step,
	})
}

func (ssc *StepSubmissionController) UpdateStep(c *fiber.Ctx) error {
	idParam := c.Params("id")
	stepID, err := uuid.Parse(idParam)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"success": false, "message": "Invalid step ID"})
	}

	var step models.ProjectStep
	if err := ssc.db.Where("id = ?", stepID).First(&step).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"success": false, "message": "Step not found"})
	}

	var req map[string]interface{}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"success": false, "message": "Invalid request body"})
	}

	updates := map[string]interface{}{}

	if val, ok := req["step_name"]; ok {
		s, isStr := val.(string)
		if !isStr {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"success": false, "message": "Invalid step_name"})
		}
		trimmed := strings.TrimSpace(s)
		if trimmed == "" {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"success": false, "message": "Step name cannot be empty"})
		}
		updates["step_name"] = trimmed
	}

	if val, ok := req["description"]; ok {
		if val == nil {
			updates["description"] = nil
		} else if s, isStr := val.(string); isStr {
			updates["description"] = s
		} else {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"success": false, "message": "Invalid description"})
		}
	}

	if val, ok := req["step_order"]; ok {
		n, isNum := val.(float64)
		if !isNum || n != float64(int(n)) || n < 1 {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"success": false, "message": "Invalid step_order"})
		}
		updates["step_order"] = int(n)
	}

	if val, ok := req["max_score"]; ok {
		n, isNum := val.(float64)
		if !isNum || n < 0 {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"success": false, "message": "Invalid max_score"})
		}
		updates["max_score"] = n
	}

	if val, ok := req["is_active"]; ok {
		b, isBool := val.(bool)
		if !isBool {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"success": false, "message": "Invalid is_active"})
		}
		updates["is_active"] = b
	}

	if val, ok := req["academic_year"]; ok {
		if s, isStr := val.(string); isStr {
			trimmed := strings.TrimSpace(s)
			if trimmed != "" {
				updates["academic_year"] = trimmed
			}
		} else if val != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"success": false, "message": "Invalid academic_year"})
		}
	}

	for _, field := range []string{"file_form_path", "file_example_path"} {
		if val, ok := req[field]; ok {
			if val == nil {
				updates[field] = nil
			} else if s, isStr := val.(string); isStr {
				trimmed := strings.TrimSpace(s)
				if trimmed == "" {
					updates[field] = nil
				} else {
					updates[field] = trimmed
				}
			} else {
				return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"success": false, "message": fmt.Sprintf("Invalid %s", field)})
			}
		}
	}

	if val, ok := req["deadline"]; ok {
		if val == nil {
			updates["deadline"] = nil
		} else if s, isStr := val.(string); isStr {
			parsed, err := parseStepDeadline(&s)
			if err != nil {
				return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"success": false, "message": "รูปแบบวันกำหนดส่ง (deadline) ไม่ถูกต้อง"})
			}
			if parsed == nil {
				updates["deadline"] = nil
			} else {
				updates["deadline"] = *parsed
			}
		} else {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"success": false, "message": "รูปแบบวันกำหนดส่ง (deadline) ไม่ถูกต้อง"})
		}
	}

	if len(updates) == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"success": false, "message": "No valid fields to update"})
	}

	updates["updated_at"] = time.Now()

	if err := ssc.db.Model(&step).Updates(updates).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"success": false, "message": "Failed to update step"})
	}

	var updated models.ProjectStep
	ssc.db.Where("id = ?", stepID).First(&updated)

	userID, _ := c.Locals("userID").(uuid.UUID)
	services.LogActivity(ssc.db, &userID, "ADMIN", "UPDATE_STEP", fmt.Sprintf("Updated step: %s", updated.StepName), c.IP())

	return c.JSON(fiber.Map{
		"success": true,
		"message": "Step updated successfully",
		"data":    updated,
	})
}

func (ssc *StepSubmissionController) DeleteStep(c *fiber.Ctx) error {
	idParam := c.Params("id")
	stepID, err := uuid.Parse(idParam)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"success": false, "message": "Invalid step ID"})
	}

	var step models.ProjectStep
	if err := ssc.db.Where("id = ?", stepID).First(&step).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"success": false, "message": "Step not found"})
	}

	// Safety Guardrail: Prevent deleting step with existing submissions
	var submissionCount int64
	ssc.db.Model(&models.Submission{}).Where("step_id = ?", stepID).Count(&submissionCount)
	if submissionCount > 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"success": false,
			"message": fmt.Sprintf("ไม่สามารถลบขั้นตอน '%s' ได้ เนื่องจากมีประวัติการส่งงานของนักเรียนแล้ว %d รายการ เพื่อรักษาความสมบูรณ์ของข้อมูลย้อนหลัง กรุณาปิดการใช้งาน (Inactive) แทนการลบ", step.StepName, submissionCount),
		})
	}

	if err := ssc.db.Delete(&step).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"success": false, "message": "Failed to delete step"})
	}

	userID, _ := c.Locals("userID").(uuid.UUID)
	services.LogActivity(ssc.db, &userID, "ADMIN", "DELETE_STEP", fmt.Sprintf("Deleted step: %s", step.StepName), c.IP())

	return c.JSON(fiber.Map{
		"success": true,
		"message": "Step deleted successfully",
	})
}

type CloneStepsRequest struct {
	FromYear string `json:"from_year"`
	ToYear   string `json:"to_year"`
}

func (ssc *StepSubmissionController) CloneSteps(c *fiber.Ctx) error {
	var req CloneStepsRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"success": false, "message": "Invalid request body"})
	}

	req.FromYear = strings.TrimSpace(req.FromYear)
	req.ToYear = strings.TrimSpace(req.ToYear)
	if req.FromYear == "" || req.ToYear == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"success": false, "message": "กรุณาระบุปีการศึกษาต้นทางและปลายทาง"})
	}
	if req.FromYear == req.ToYear {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"success": false, "message": "ปีการศึกษาต้นทางและปลายทางต้องไม่ซ้ำกัน"})
	}

	var sourceSteps []models.ProjectStep
	if err := ssc.db.Where("academic_year = ?", req.FromYear).Order("step_order ASC").Find(&sourceSteps).Error; err != nil || len(sourceSteps) == 0 {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"success": false, "message": fmt.Sprintf("ไม่พบขั้นตอนส่งงานของปีการศึกษา %s", req.FromYear)})
	}

	// Check if to_year already has steps
	var targetCount int64
	ssc.db.Model(&models.ProjectStep{}).Where("academic_year = ?", req.ToYear).Count(&targetCount)
	if targetCount > 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"success": false, "message": fmt.Sprintf("ปีการศึกษา %s มีขั้นตอนส่งงานอยู่แล้ว (%d ขั้นตอน) หากต้องการโคลนใหม่ กรุณาลบขั้นตอนของปีปลายทางก่อน", req.ToYear, targetCount)})
	}

	clonedCount := 0
	err := ssc.db.Transaction(func(tx *gorm.DB) error {
		for _, s := range sourceSteps {
			newStep := models.ProjectStep{
				StepName:        s.StepName,
				Description:     s.Description,
				StepOrder:       s.StepOrder,
				FileFormPath:    s.FileFormPath,
				FileExamplePath: s.FileExamplePath,
				Deadline:        s.Deadline,
				IsActive:        s.IsActive,
				MaxScore:        s.MaxScore,
				AcademicYear:    req.ToYear,
				CreatedAt:       time.Now(),
				UpdatedAt:       time.Now(),
			}
			if err := tx.Create(&newStep).Error; err != nil {
				return err
			}
			clonedCount++
		}
		return nil
	})

	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"success": false, "message": "คัดลอกขั้นตอนส่งงานไม่สำเร็จ"})
	}

	userID, _ := c.Locals("userID").(uuid.UUID)
	services.LogActivity(ssc.db, &userID, "ADMIN", "CLONE_STEPS", fmt.Sprintf("Cloned %d steps from %s to %s", clonedCount, req.FromYear, req.ToYear), c.IP())

	return c.JSON(fiber.Map{
		"success":      true,
		"message":      fmt.Sprintf("คัดลอกขั้นตอนส่งงานจากปี %s ไปยังปี %s สำเร็จ (%d ขั้นตอน)", req.FromYear, req.ToYear, clonedCount),
		"cloned_count": clonedCount,
	})
}

// ----------------------------------------------------
// SUBMISSIONS (Student Upload / Link & Revision)
// ----------------------------------------------------

func parseSubmissionLinkURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fmt.Errorf("empty URL")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return "", err
	}
	scheme := strings.ToLower(parsed.Scheme)
	if (scheme != "http" && scheme != "https") || strings.TrimSpace(parsed.Host) == "" {
		return "", fmt.Errorf("invalid http/https URL")
	}
	// Normalize only the scheme to lowercase while preserving the exact rest of the URL
	normalized := scheme + trimmed[len(parsed.Scheme):]
	return normalized, nil
}

func (ssc *StepSubmissionController) SubmitWork(c *fiber.Ctx) error {
	userID, ok := c.Locals("userID").(uuid.UUID)
	if !ok {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"success": false, "message": "Unauthorized"})
	}

	// 1. Verify student's group
	var member models.GroupMember
	if err := ssc.db.Preload("Group").Where("user_id = ?", userID).First(&member).Error; err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"success": false, "message": "You are not a member of any project group"})
	}

	stepIDParam := c.FormValue("step_id")
	stepID, err := uuid.Parse(stepIDParam)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"success": false, "message": "Invalid step_id"})
	}

	// 2. Fetch step
	var currentStep models.ProjectStep
	if err := ssc.db.Where("id = ? AND is_active = true", stepID).First(&currentStep).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"success": false, "message": "Project step not found or inactive"})
	}

	// 3. Check Sequential Mode
	var submissionModeSetting models.SystemSetting
	isSequential := true
	if err := ssc.db.Where("key = ?", "submission_mode").First(&submissionModeSetting).Error; err == nil {
		if strings.ToLower(submissionModeSetting.Value) == "open" {
			isSequential = false
		}
	}

	if isSequential && currentStep.StepOrder > 1 {
		// Find previous step
		var prevStep models.ProjectStep
		if err := ssc.db.Where("academic_year = ? AND step_order < ? AND is_active = true", currentStep.AcademicYear, currentStep.StepOrder).
			Order("step_order DESC").First(&prevStep).Error; err == nil {
			// Check if previous step submission is APPROVED
			var prevSubmission models.Submission
			err := ssc.db.Where("group_id = ? AND step_id = ? AND status = ?", member.GroupID, prevStep.ID, models.SubmissionStatusApproved).First(&prevSubmission).Error
			if err != nil {
				return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
					"success": false,
					"message": fmt.Sprintf("Sequential mode enabled: You must complete and get '%s' approved before submitting this step.", prevStep.StepName),
				})
			}
		}
	}

	submissionType := models.SubmissionType(c.FormValue("submission_type"))
	if submissionType != models.SubmissionTypeFile && submissionType != models.SubmissionTypeLink {
		submissionType = models.SubmissionTypeFile
	}

	var filePath string
	if submissionType == models.SubmissionTypeLink {
		link := strings.TrimSpace(c.FormValue("link_url"))
		if link == "" {
			link = strings.TrimSpace(c.FormValue("file_path"))
		}
		normalizedLink, err := parseSubmissionLinkURL(link)
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"success": false,
				"message": "กรุณาระบุลิงก์ผลงานที่ถูกต้อง (ต้องขึ้นต้นด้วย http:// หรือ https://)",
			})
		}
		filePath = normalizedLink
	} else {
		// File upload handling
		file, err := c.FormFile("file")
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"success": false, "message": "File upload is required"})
		}

		// Check size (<= 20MB)
		maxSizeBytes := ssc.cfg.MaxUploadSizeMB * 1024 * 1024
		if file.Size > maxSizeBytes {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"success": false,
				"message": fmt.Sprintf("File size exceeds maximum allowed limit (%d MB)", ssc.cfg.MaxUploadSizeMB),
			})
		}

		// Destination directory
		groupUploadDir := filepath.Join(ssc.cfg.UploadDir, "submissions", member.GroupID.String())
		if err := os.MkdirAll(groupUploadDir, os.ModePerm); err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"success": false, "message": "Failed to create upload directory"})
		}

		ext := filepath.Ext(file.Filename)
		cleanFileName := fmt.Sprintf("step_%d_rev_%d_%d%s", currentStep.StepOrder, time.Now().Unix(), time.Now().Nanosecond()%1000, ext)
		targetPath := filepath.Join(groupUploadDir, cleanFileName)

		if err := c.SaveFile(file, targetPath); err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"success": false, "message": "Failed to save uploaded file"})
		}

		// Relative path for database storage
		filePath = filepath.ToSlash(filepath.Join("submissions", member.GroupID.String(), cleanFileName))
	}

	// 4. Create or Update Submission with Revision Tracking
	var existingSubmission models.Submission
	err = ssc.db.Where("group_id = ? AND step_id = ?", member.GroupID, stepID).First(&existingSubmission).Error

	var submission models.Submission
	if err == nil {
		// Revision increment
		existingSubmission.SubmissionType = submissionType
		existingSubmission.FilePath = filePath
		existingSubmission.Status = models.SubmissionStatusPending
		existingSubmission.SubmittedBy = &userID
		existingSubmission.RevisionNumber = existingSubmission.RevisionNumber + 1
		existingSubmission.SubmittedAt = time.Now()
		existingSubmission.ReviewedAt = nil

		if err := ssc.db.Save(&existingSubmission).Error; err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"success": false, "message": "Failed to update submission"})
		}
		submission = existingSubmission
	} else {
		// New submission
		submission = models.Submission{
			GroupID:        member.GroupID,
			StepID:         stepID,
			SubmittedBy:    &userID,
			SubmissionType: submissionType,
			FilePath:       filePath,
			Status:         models.SubmissionStatusPending,
			RevisionNumber: 1,
			SubmittedAt:    time.Now(),
		}
		if err := ssc.db.Create(&submission).Error; err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"success": false, "message": "Failed to create submission"})
		}
	}

	// Telegram notification to teachers
	var submitter models.User
	ssc.db.Where("id = ?", userID).First(&submitter)

	services.LogActivity(ssc.db, &userID, "STUDENT", "SUBMIT_WORK", fmt.Sprintf("Submitted step %d (%s) rev %d", currentStep.StepOrder, currentStep.StepName, submission.RevisionNumber), c.IP())

	ssc.telegram.SendAsync(fmt.Sprintf(
		"📤 <b>มีการส่งงานโครงงานใหม่</b>\n\n📌 <b>โครงงาน:</b> %s\n📋 <b>ขั้นตอนที่ %d:</b> %s\n👤 <b>ผู้ส่ง:</b> %s (ครั้งที่ %d)\n🔗 <b>ประเภท:</b> %s",
		member.Group.ProjectNameTH, currentStep.StepOrder, currentStep.StepName, submitter.FullName, submission.RevisionNumber, strings.ToUpper(string(submissionType)),
	))

	return c.JSON(fiber.Map{
		"success": true,
		"message": "Work submitted successfully and pending teacher review",
		"data":    submission,
	})
}

func (ssc *StepSubmissionController) GetGroupSubmissions(c *fiber.Ctx) error {
	groupIDParam := c.Params("groupId")
	groupID, err := uuid.Parse(groupIDParam)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"success": false, "message": "Invalid groupId"})
	}

	var submissions []models.Submission
	if err := ssc.db.Preload("Step").Preload("Submitter").Where("group_id = ?", groupID).Order("submitted_at ASC").Find(&submissions).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"success": false, "message": "Failed to load submissions"})
	}

	userRole, _ := c.Locals("userRole").(string)
	if userRole == "STUDENT" {
		var showScoresSetting models.SystemSetting
		if err := ssc.db.Where("key = ?", "show_scores_to_students").First(&showScoresSetting).Error; err == nil {
			if showScoresSetting.Value == "false" || showScoresSetting.Value == "0" {
				for i := range submissions {
					submissions[i].Score = nil
				}
			}
		}
	}

	return c.JSON(fiber.Map{
		"success": true,
		"data":    submissions,
	})
}

// ----------------------------------------------------
// TEACHER REVIEW & GRADING
// ----------------------------------------------------

type ReviewSubmissionRequest struct {
	Status  models.SubmissionStatus `json:"status"` // APPROVED | REJECTED
	Score   *float64                `json:"score"`
	Comment *string                 `json:"comment"`
}

func (ssc *StepSubmissionController) ReviewSubmission(c *fiber.Ctx) error {
	idParam := c.Params("id")
	submissionID, err := uuid.Parse(idParam)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"success": false, "message": "Invalid submission ID"})
	}

	reviewerID, _ := c.Locals("userID").(uuid.UUID)
	reviewerRole, _ := c.Locals("userRole").(models.UserRole)

	var submission models.Submission
	if err := ssc.db.Preload("Group").Preload("Step").Where("id = ?", submissionID).First(&submission).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"success": false, "message": "Submission not found"})
	}

	var req ReviewSubmissionRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"success": false, "message": "Invalid request body"})
	}

	if req.Status != models.SubmissionStatusApproved && req.Status != models.SubmissionStatusRejected {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"success": false,
			"message": "Status must be either APPROVED or REJECTED",
		})
	}

	// Validate score if approved
	if req.Status == models.SubmissionStatusApproved && req.Score != nil {
		if *req.Score < 0 || *req.Score > submission.Step.MaxScore {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"success": false,
				"message": fmt.Sprintf("Score must be between 0 and %.2f", submission.Step.MaxScore),
			})
		}
	}

	now := time.Now()
	submission.Status = req.Status
	submission.Score = req.Score
	submission.Comment = req.Comment
	submission.ReviewedAt = &now

	if err := ssc.db.Save(&submission).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"success": false, "message": "Failed to save review"})
	}

	var reviewer models.User
	ssc.db.Where("id = ?", reviewerID).First(&reviewer)

	services.LogActivity(ssc.db, &reviewerID, string(reviewerRole), "REVIEW_SUBMISSION", fmt.Sprintf("Reviewed step '%s' for group '%s' - %s", submission.Step.StepName, submission.Group.ProjectNameTH, submission.Status), c.IP())

	// Notify students via Telegram
	statusEmoji := "✅"
	if req.Status == models.SubmissionStatusRejected {
		statusEmoji = "❌"
	}

	scoreText := "-"
	if req.Score != nil {
		scoreText = fmt.Sprintf("%.2f / %.2f", *req.Score, submission.Step.MaxScore)
	}

	ssc.telegram.SendAsync(fmt.Sprintf(
		"%s <b>ผลการตรวจงานโครงงาน</b>\n\n📌 <b>โครงงาน:</b> %s\n📋 <b>ขั้นตอน:</b> %s\n📊 <b>ผลการตรวจ:</b> <b>%s</b>\n⭐️ <b>คะแนน:</b> %s\n👨‍🏫 <b>ผู้ตรวจ:</b> %s",
		statusEmoji, submission.Group.ProjectNameTH, submission.Step.StepName, submission.Status, scoreText, reviewer.FullName,
	))

	return c.JSON(fiber.Map{
		"success": true,
		"message": "Submission reviewed successfully",
		"data":    submission,
	})
}

// Download file endpoint
func (ssc *StepSubmissionController) DownloadFile(c *fiber.Ctx) error {
	filePath := c.Query("path")
	if filePath == "" || strings.Contains(filePath, "..") {
		return c.Status(fiber.StatusBadRequest).SendString("Invalid file path")
	}

	cleanPath := strings.TrimPrefix(filePath, "/")
	cleanNoUploads := strings.TrimPrefix(cleanPath, "uploads/")

	// Candidates list to search for file across all possible volume mounts and local dev paths
	candidates := []string{
		filepath.Join(ssc.cfg.UploadDir, cleanPath),
		filepath.Join(ssc.cfg.UploadDir, cleanNoUploads),
		filepath.Join(ssc.cfg.UploadDir, "submissions", cleanPath),
		filepath.Join(ssc.cfg.UploadDir, "submissions", cleanNoUploads),
		filepath.Join(ssc.cfg.UploadDir, "branding", cleanPath),
		filepath.Join(ssc.cfg.UploadDir, "branding", strings.TrimPrefix(cleanPath, "branding/")),
		filepath.Join(ssc.cfg.UploadDir, "avatars", cleanPath),
		filepath.Join(ssc.cfg.UploadDir, "avatars", strings.TrimPrefix(cleanPath, "avatars/")),
		filepath.Join(ssc.cfg.UploadDir, "templates", cleanPath),
		filepath.Join(ssc.cfg.UploadDir, "templates", strings.TrimPrefix(cleanPath, "templates/")),
		filepath.Join(ssc.cfg.UploadDir, "legacy", cleanPath),
		filepath.Join(ssc.cfg.UploadDir, "legacy", cleanNoUploads),
		filepath.Join("./uploads", cleanPath),
		filepath.Join("./uploads", cleanNoUploads),
		filepath.Join("./uploads/submissions", cleanPath),
		filepath.Join("./uploads/submissions", cleanNoUploads),
		filepath.Join("../../data/uploads/cpms", cleanPath),
		filepath.Join("../../data/uploads/cpms", cleanNoUploads),
		filepath.Join("/var/tunorth_data/uploads", cleanPath),
		filepath.Join("/var/tunorth_data/uploads", cleanNoUploads),
		filepath.Join(`D:\TUNorth\data\uploads\cpms`, cleanPath),
		filepath.Join(`D:\TUNorth\data\uploads\cpms`, cleanNoUploads),
		filepath.Join(`D:\TUNorth\apps\cpms\backend\uploads`, cleanPath),
		filepath.Join(`D:\TUNorth\apps\cpms\backend\uploads`, cleanNoUploads),
		filepath.Join(`D:\TUNorth\apps\cpms\old_system\tunorth-cpms`, cleanPath),
		filepath.Join(`../old_system/tunorth-cpms`, cleanPath),
		cleanPath,
	}

	for _, p := range candidates {
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
			ext := strings.ToLower(filepath.Ext(p))
			fileName := filepath.Base(p)

			switch ext {
			case ".pdf":
				c.Set("Content-Type", "application/pdf")
				c.Set("Content-Disposition", fmt.Sprintf("inline; filename=\"%s\"", fileName))
			case ".png":
				c.Set("Content-Type", "image/png")
			case ".jpg", ".jpeg":
				c.Set("Content-Type", "image/jpeg")
			case ".docx":
				c.Set("Content-Type", "application/vnd.openxmlformats-officedocument.wordprocessingml.document")
				c.Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", fileName))
			case ".doc":
				c.Set("Content-Type", "application/msword")
				c.Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", fileName))
			case ".pptx":
				c.Set("Content-Type", "application/vnd.openxmlformats-officedocument.presentationml.presentation")
				c.Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", fileName))
			case ".ppt":
				c.Set("Content-Type", "application/vnd.ms-powerpoint")
				c.Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", fileName))
			case ".zip":
				c.Set("Content-Type", "application/zip")
				c.Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", fileName))
			}

			return c.SendFile(p)
		}
	}

	// JSON response for API clients
	if strings.Contains(c.Get("Accept"), "application/json") {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"success":   false,
			"message":   "File not found on server storage",
			"file_path": filePath,
		})
	}

	// Friendly HTML response for browser navigation
	c.Set("Content-Type", "text/html; charset=utf-8")
	htmlResponse := fmt.Sprintf(`<!DOCTYPE html>
<html lang="th">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>ไม่พบไฟล์เอกสาร - TU-North CPMS</title>
  <link rel="preconnect" href="https://fonts.googleapis.com">
  <link rel="preconnect" href="https://fonts.gstatic.com" crossorigin>
  <link href="https://fonts.googleapis.com/css2?family=Prompt:wght@400;500;600;700&display=swap" rel="stylesheet">
  <style>
    * { box-sizing: border-box; margin: 0; padding: 0; font-family: 'Prompt', sans-serif; }
    body { background: #0f172a; color: #f8fafc; display: flex; align-items: center; justify-content: center; min-height: 100vh; padding: 20px; }
    .card { background: #1e293b; border: 1px solid #334155; border-radius: 24px; padding: 36px 28px; max-width: 520px; width: 100%%; text-align: center; box-shadow: 0 20px 25px -5px rgba(0, 0, 0, 0.5); }
    .icon { width: 64px; height: 64px; background: rgba(244, 63, 94, 0.15); color: #f43f5e; border-radius: 20px; display: inline-flex; align-items: center; justify-content: center; font-size: 32px; margin: 0 auto 20px auto; }
    h1 { font-size: 20px; font-weight: 700; margin-bottom: 8px; color: #ffffff; }
    p { font-size: 13px; color: #94a3b8; line-height: 1.6; margin-bottom: 20px; }
    .path-box { background: #0f172a; border: 1px dashed #475569; border-radius: 12px; padding: 10px 14px; font-size: 11px; color: #cbd5e1; font-family: monospace; word-break: break-all; margin-bottom: 20px; text-align: left; }
    .path-label { color: #64748b; font-size: 10px; text-transform: uppercase; margin-bottom: 4px; }
    .info-box { background: rgba(95, 6, 196, 0.12); border: 1px solid rgba(95, 6, 196, 0.3); border-radius: 14px; padding: 12px 14px; font-size: 12px; color: #c084fc; margin-bottom: 24px; text-align: left; line-height: 1.5; }
    .btn-group { display: flex; gap: 10px; justify-content: center; }
    .btn { background: #5f06c4; color: #ffffff; border: none; padding: 10px 20px; border-radius: 12px; font-size: 13px; font-weight: 600; cursor: pointer; text-decoration: none; display: inline-flex; align-items: center; justify-content: center; transition: all 0.2s; }
    .btn:hover { background: #7c3aed; }
    .btn-sec { background: #334155; color: #cbd5e1; }
    .btn-sec:hover { background: #475569; }
  </style>
</head>
<body>
  <div class="card">
    <div class="icon">📁</div>
    <h1>ไม่พบไฟล์เอกสารบนเซิร์ฟเวอร์</h1>
    <p>ไฟล์เอกสารที่ท่านต้องการเปิดดู ไม่มีอยู่ในพื้นที่จัดเก็บข้อมูลของเซิร์ฟเวอร์ในขณะนี้</p>
    <div class="path-box">
      <div class="path-label">ชื่อไฟล์ที่ระบุ (File Identifier):</div>
      <div>%s</div>
    </div>
    <div class="info-box">
      💡 <b>คำแนะนำ:</b> หากเป็นรายการประวัติโครงงานจากระบบเดิม ไฟล์เอกสารต้นฉบับอาจยังไม่ได้ถูกย้ายมายังเซิร์ฟเวอร์ หรือหากเป็นงานปัจจุบัน นักเรียนในกลุ่มสามารถอัปโหลดไฟล์ใหม่เข้าระบบได้ทันที
    </div>
    <div class="btn-group">
      <button class="btn btn-sec" onclick="window.close(); if(!window.closed){ history.back(); }">ปิดหน้านี้</button>
      <a class="btn" href="/">กลับสู่หน้าหลัก CPMS</a>
    </div>
  </div>
</body>
</html>`, filePath)

	return c.Status(fiber.StatusNotFound).SendString(htmlResponse)
}

// Upload Step Template or Example document (Admin)
func (ssc *StepSubmissionController) UploadStepAsset(c *fiber.Ctx) error {
	file, err := c.FormFile("file")
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"success": false, "message": "File is required"})
	}

	assetDir := filepath.Join(ssc.cfg.UploadDir, "templates")
	if err := os.MkdirAll(assetDir, os.ModePerm); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"success": false, "message": "Failed to create asset directory"})
	}

	cleanFileName := fmt.Sprintf("template_%d%s", time.Now().UnixNano(), filepath.Ext(file.Filename))
	targetPath := filepath.Join(assetDir, cleanFileName)

	if err := c.SaveFile(file, targetPath); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"success": false, "message": "Failed to save asset"})
	}

	relPath := filepath.ToSlash(filepath.Join("templates", cleanFileName))
	return c.JSON(fiber.Map{
		"success":   true,
		"file_path": relPath,
		"url":       "/api/files/download?path=" + relPath,
	})
}
