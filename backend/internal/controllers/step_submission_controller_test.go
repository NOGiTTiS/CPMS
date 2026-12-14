package controllers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
)

func strPtr(s string) *string {
	return &s
}

func TestParseStepDeadline(t *testing.T) {
	t.Run("nil and empty strings return nil", func(t *testing.T) {
		for _, input := range []*string{nil, strPtr(""), strPtr("   ")} {
			got, err := parseStepDeadline(input)
			if err != nil {
				t.Fatalf("expected no error, got %v", err)
			}
			if got != nil {
				t.Fatalf("expected nil time, got %v", got)
			}
		}
	})

	expectedInstant := time.Date(2026, 12, 31, 16, 59, 0, 0, time.UTC)

	validSameInstant := []string{
		"2026-12-31T16:59:00.000Z",
		"2026-12-31T23:59:00+07:00",
		"2026-12-31T23:59",
	}
	for _, raw := range validSameInstant {
		t.Run("parses "+raw, func(t *testing.T) {
			got, err := parseStepDeadline(strPtr(raw))
			if err != nil {
				t.Fatalf("expected no error for %q, got %v", raw, err)
			}
			if got == nil {
				t.Fatalf("expected non-nil time for %q", raw)
			}
			if !got.UTC().Equal(expectedInstant) {
				t.Fatalf("for %q: expected %v, got %v", raw, expectedInstant, got.UTC())
			}
		})
	}

	t.Run("parses datetime-local with seconds", func(t *testing.T) {
		got, err := parseStepDeadline(strPtr("2026-12-31T23:59:30"))
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		want := time.Date(2026, 12, 31, 16, 59, 30, 0, time.UTC)
		if got == nil || !got.UTC().Equal(want) {
			t.Fatalf("expected %v, got %v", want, got)
		}
	})

	t.Run("parses date-only in Asia/Bangkok", func(t *testing.T) {
		got, err := parseStepDeadline(strPtr("2026-12-31"))
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		want := time.Date(2026, 12, 30, 17, 0, 0, 0, time.UTC)
		if got == nil || !got.UTC().Equal(want) {
			t.Fatalf("expected %v, got %v", want, got)
		}
	})

	t.Run("rejects invalid date string", func(t *testing.T) {
		if _, err := parseStepDeadline(strPtr("not-a-date")); err == nil {
			t.Fatalf("expected error for invalid date string")
		}
	})
}

func TestCreateStepValidation(t *testing.T) {
	app := fiber.New()
	ctrl := NewStepSubmissionController(nil, nil, nil)
	app.Post("/steps", ctrl.CreateStep)

	t.Run("malformed JSON returns Invalid request body", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/steps", bytes.NewBufferString("{invalid-json"))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test failed: %v", err)
		}
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", resp.StatusCode)
		}
		var body map[string]interface{}
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			t.Fatalf("decode failed: %v", err)
		}
		if body["message"] != "Invalid request body" {
			t.Fatalf("expected 'Invalid request body', got %v", body["message"])
		}
	})

	t.Run("datetime-local deadline parses without Invalid request body", func(t *testing.T) {
		payload := `{"step_name":"","deadline":"2026-12-31T23:59","step_order":1,"max_score":10,"is_active":true}`
		req := httptest.NewRequest(http.MethodPost, "/steps", bytes.NewBufferString(payload))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test failed: %v", err)
		}
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", resp.StatusCode)
		}
		var body map[string]interface{}
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			t.Fatalf("decode failed: %v", err)
		}
		if body["message"] != "Step name is required" {
			t.Fatalf("expected 'Step name is required', got %v", body["message"])
		}
	})

	t.Run("invalid deadline returns explicit validation message", func(t *testing.T) {
		payload := `{"step_name":"บทที่ 1","deadline":"invalid-date","step_order":1,"max_score":10,"is_active":true}`
		req := httptest.NewRequest(http.MethodPost, "/steps", bytes.NewBufferString(payload))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test failed: %v", err)
		}
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", resp.StatusCode)
		}
		var body map[string]interface{}
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			t.Fatalf("decode failed: %v", err)
		}
		if body["message"] != "รูปแบบวันกำหนดส่ง (deadline) ไม่ถูกต้อง" {
			t.Fatalf("unexpected message: %v", body["message"])
		}
	})
}

func TestParseSubmissionLinkURL(t *testing.T) {
	validCases := []struct {
		name string
		raw  string
		want string
	}{
		{
			name: "valid https URL",
			raw:  "https://drive.google.com/file/d/abc123/view?usp=sharing",
			want: "https://drive.google.com/file/d/abc123/view?usp=sharing",
		},
		{
			name: "valid http URL",
			raw:  "http://example.com/project",
			want: "http://example.com/project",
		},
		{
			name: "uppercase scheme normalized",
			raw:  "HTTPS://GitHub.com/user/repo",
			want: "https://GitHub.com/user/repo",
		},
		{
			name: "trims surrounding whitespace",
			raw:  "  https://example.com/doc  ",
			want: "https://example.com/doc",
		},
	}

	for _, tc := range validCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseSubmissionLinkURL(tc.raw)
			if err != nil {
				t.Fatalf("expected no error for %q, got %v", tc.raw, err)
			}
			if got != tc.want {
				t.Fatalf("expected %q, got %q", tc.want, got)
			}
		})
	}

	invalidCases := []string{
		"",
		"   ",
		"drive.google.com/file",
		"https://",
		"javascript:alert(1)",
		"ftp://example.com/file",
	}

	for _, raw := range invalidCases {
		t.Run("rejects "+raw, func(t *testing.T) {
			if _, err := parseSubmissionLinkURL(raw); err == nil {
				t.Fatalf("expected error for %q", raw)
			}
		})
	}
}
