package controllers

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"strings"

	"tunorth-cpms-backend/internal/config"
	"tunorth-cpms-backend/internal/database"
	"tunorth-cpms-backend/internal/models"
	"tunorth-cpms-backend/internal/services"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type TeacherController struct {
	db       *gorm.DB
	cfg      *config.Config
	telegram *services.TelegramService
}

func NewTeacherController(db *gorm.DB, cfg *config.Config, tg *services.TelegramService) *TeacherController {
	return &TeacherController{db: db, cfg: cfg, telegram: tg}
}

func (tc *TeacherController) GetAssignedRooms(c *fiber.Ctx) error {
	teacherID, ok := c.Locals("userID").(uuid.UUID)
	if !ok {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"success": false, "message": "Unauthorized"})
	}

	yearQuery := strings.TrimSpace(c.Query("academic_year"))
	if yearQuery == "" {
		yearQuery = database.GetCurrentAcademicYear(tc.db)
	}

	var assignments []models.TeacherAssignment
	query := tc.db.Where("teacher_id = ?", teacherID)
	if yearQuery != "" {
		query = query.Where("academic_year = ?", yearQuery)
	}

	if err := query.Find(&assignments).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"success": false, "message": "Failed to fetch room assignments"})
	}

	// Fallback if no assignments for current year, fetch all for teacher
	if len(assignments) == 0 && yearQuery != "" {
		tc.db.Where("teacher_id = ?", teacherID).Find(&assignments)
	}

	var rooms []string
	for _, a := range assignments {
		rooms = append(rooms, a.Room)
	}

	return c.JSON(fiber.Map{
		"success": true,
		"data":    rooms,
	})
}

func (tc *TeacherController) GetPendingSubmissionsQueue(c *fiber.Ctx) error {
	teacherID, ok := c.Locals("userID").(uuid.UUID)
	if !ok {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"success": false, "message": "Unauthorized"})
	}
	userRole, _ := c.Locals("userRole").(models.UserRole)

	academicYear := strings.TrimSpace(c.Query("academic_year"))
	if academicYear == "" {
		academicYear = database.GetCurrentAcademicYear(tc.db)
	}
	room := strings.TrimSpace(c.Query("room"))
	statusParam := strings.ToLower(strings.TrimSpace(c.Query("status")))

	query := tc.db.Model(&models.Submission{}).
		Preload("Group.Members.User").
		Preload("Group.Advisor").
		Preload("Step").
		Preload("Submitter").
		Joins("JOIN project_groups ON project_groups.id = submissions.group_id").
		Where("project_groups.academic_year = ?", academicYear)

	switch statusParam {
	case "reviewed":
		query = query.Where("submissions.status IN (?)", []models.SubmissionStatus{models.SubmissionStatusApproved, models.SubmissionStatusRejected}).
			Order("submissions.reviewed_at DESC, submissions.submitted_at DESC")
	case "approved":
		query = query.Where("submissions.status = ?", models.SubmissionStatusApproved).
			Order("submissions.reviewed_at DESC, submissions.submitted_at DESC")
	case "rejected":
		query = query.Where("submissions.status = ?", models.SubmissionStatusRejected).
			Order("submissions.reviewed_at DESC, submissions.submitted_at DESC")
	case "all":
		query = query.Order("submissions.submitted_at DESC")
	default: // "pending"
		query = query.Where("submissions.status = ?", models.SubmissionStatusPending).
			Order("submissions.submitted_at ASC")
	}

	if userRole != models.RoleAdmin {
		// Find rooms assigned to this teacher in this academic year
		var assignments []models.TeacherAssignment
		tc.db.Where("teacher_id = ? AND academic_year = ?", teacherID, academicYear).Find(&assignments)
		if len(assignments) == 0 {
			tc.db.Where("teacher_id = ?", teacherID).Find(&assignments)
		}
		var rooms []string
		for _, a := range assignments {
			rooms = append(rooms, a.Room)
		}

		// Show submissions where group room is in assigned rooms OR teacher is group advisor
		query = query.Where("project_groups.room IN (?) OR project_groups.advisor_id = ?", rooms, teacherID)
	}

	if room != "" {
		query = query.Where("project_groups.room = ?", room)
	}

	var list []models.Submission
	if err := query.Find(&list).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"success": false, "message": "Failed to fetch submissions queue"})
	}

	return c.JSON(fiber.Map{
		"success": true,
		"count":   len(list),
		"data":    list,
	})
}

func (tc *TeacherController) GetClassProgressMatrix(c *fiber.Ctx) error {
	room := c.Query("room")
	academicYear := strings.TrimSpace(c.Query("academic_year"))
	if academicYear == "" {
		academicYear = database.GetCurrentAcademicYear(tc.db)
	}

	// Get all steps
	var steps []models.ProjectStep
	if err := tc.db.Where("academic_year = ? AND is_active = true", academicYear).Order("step_order ASC").Find(&steps).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"success": false, "message": "Failed to load steps"})
	}

	// Query groups
	groupQuery := tc.db.Model(&models.ProjectGroup{}).
		Preload("Advisor").
		Preload("Members.User").
		Preload("Submissions.Step").
		Preload("Submissions.Submitter").
		Where("academic_year = ?", academicYear)

	if room != "" {
		groupQuery = groupQuery.Where("room = ?", room)
	}

	var groups []models.ProjectGroup
	if err := groupQuery.Order("room ASC, project_name_th ASC").Find(&groups).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"success": false, "message": "Failed to load groups"})
	}

	return c.JSON(fiber.Map{
		"success": true,
		"data": fiber.Map{
			"steps":  steps,
			"groups": groups,
		},
	})
}

func (tc *TeacherController) ExportGradeSheetCSV(c *fiber.Ctx) error {
	room := c.Query("room")
	academicYear := strings.TrimSpace(c.Query("academic_year"))
	if academicYear == "" {
		academicYear = database.GetCurrentAcademicYear(tc.db)
	}

	var steps []models.ProjectStep
	tc.db.Where("academic_year = ? AND is_active = true", academicYear).Order("step_order ASC").Find(&steps)

	groupQuery := tc.db.Model(&models.ProjectGroup{}).
		Preload("Advisor").
		Preload("Members.User").
		Preload("Submissions").
		Where("academic_year = ?", academicYear)

	if room != "" {
		groupQuery = groupQuery.Where("room = ?", room)
	}

	var groups []models.ProjectGroup
	if err := groupQuery.Order("room ASC, project_name_th ASC").Find(&groups).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"success": false, "message": "Failed to load groups for export"})
	}

	buf := new(bytes.Buffer)
	// UTF-8 BOM for Microsoft Excel Thai support
	buf.WriteString("\xEF\xBB\xBF")

	writer := csv.NewWriter(buf)

	// Build dynamic header
	header := []string{"ลำดับ", "ห้อง", "ชื่อโครงงาน (ไทย)", "ชื่อโครงงาน (อังกฤษ)", "ครูที่ปรึกษา", "สมาชิกในกลุ่ม"}
	for _, step := range steps {
		header = append(header, fmt.Sprintf("%s (เต็ม %.0f)", step.StepName, step.MaxScore))
	}
	header = append(header, "คะแนนรวมทุกขั้นตอน")
	_ = writer.Write(header)

	for i, g := range groups {
		groupRoom := "-"
		if g.Room != nil {
			groupRoom = *g.Room
		}

		var memberNames []string
		for _, m := range g.Members {
			if m.User != nil {
				roleTag := ""
				if m.IsLeader {
					roleTag = " (หัวหน้า)"
				}
				memberNames = append(memberNames, fmt.Sprintf("%s%s", m.User.FullName, roleTag))
			}
		}

		advisor := "-"
		if g.AdvisorName != nil {
			advisor = *g.AdvisorName
		}

		// Map submissions by step ID
		subMap := make(map[uuid.UUID]models.Submission)
		for _, s := range g.Submissions {
			subMap[s.StepID] = s
		}

		var totalScore float64 = 0
		row := []string{
			fmt.Sprintf("%d", i+1),
			groupRoom,
			g.ProjectNameTH,
			g.ProjectNameEN,
			advisor,
			strings.Join(memberNames, ", "),
		}

		for _, step := range steps {
			if sub, exists := subMap[step.ID]; exists {
				if sub.Status == models.SubmissionStatusApproved && sub.Score != nil {
					row = append(row, fmt.Sprintf("%.2f", *sub.Score))
					totalScore += *sub.Score
				} else {
					row = append(row, string(sub.Status))
				}
			} else {
				row = append(row, "ยังไม่ส่ง")
			}
		}

		row = append(row, fmt.Sprintf("%.2f", totalScore))
		_ = writer.Write(row)
	}

	writer.Flush()

	c.Set("Content-Type", "text/csv; charset=utf-8")
	fileName := fmt.Sprintf("gradesheet_%s", academicYear)
	if room != "" {
		fileName += fmt.Sprintf("_room_%s", room)
	}
	c.Set("Content-Disposition", fmt.Sprintf("attachment; filename=%s.csv", fileName))
	return c.Send(buf.Bytes())
}
