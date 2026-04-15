package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
)

type GrokRequest struct {
	Model    string        `json:"model"`
	Messages []GrokMessage `json:"messages"`
}

type GrokMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type GrokResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

func cleanAIResponse(raw string) string {
	// remove markdown ```json ``` wrappers
	raw = strings.TrimSpace(raw)

	raw = strings.TrimPrefix(raw, "```json")
	raw = strings.TrimPrefix(raw, "```")
	raw = strings.TrimSuffix(raw, "```")

	// remove accidental quotes wrapping JSON
	if strings.HasPrefix(raw, `"`) && strings.HasSuffix(raw, `"`) {
		unquoted, err := strconv.Unquote(raw)
		if err == nil {
			raw = unquoted
		}
	}

	return raw
}

// canonEmailKey maps common model variants (casing, underscores, stray brackets) to the keys we validate.
func canonEmailKey(k string) string {
	k = strings.TrimSpace(k)
	k = strings.TrimPrefix(k, "<")
	k = strings.TrimSuffix(k, ">")
	k = strings.ReplaceAll(k, "_", "-")
	switch strings.ToLower(k) {
	case "header-image":
		return "Header-Image"
	case "header":
		return "Header"
	case "introductory-paragraph":
		return "Introductory-Paragraph"
	case "cta":
		return "CTA"
	case "secondary-paragraph":
		return "Secondary-Paragraph"
	case "footer":
		return "Footer"
	default:
		return k
	}
}

func normalizeEmailContentKeys(parsed map[string]string) map[string]string {
	out := make(map[string]string, len(parsed))
	for k, v := range parsed {
		ck := canonEmailKey(k)
		if _, dup := out[ck]; !dup {
			out[ck] = v
		}
	}
	return out
}

func GrokEmailGeneration(Ed EmailDetails) (map[string]string, error) {
	prompt := CreatePrompt(Ed)

	reqBody := GrokRequest{
		Model: "grok-4",
		Messages: []GrokMessage{
			{
				Role:    "user",
				Content: prompt,
			},
		},
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("marshal error: %w", err)
	}

	req, err := http.NewRequest("POST", "https://api.x.ai/v1/chat/completions", bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, fmt.Errorf("request creation error: %w", err)
	}

	apiKey := os.Getenv("GROK_API_KEY")
	if apiKey == "" {
		return nil, fmt.Errorf("missing GROK_API_KEY")
	}

	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("API error: %s", string(body))
	}

	var grokResp GrokResponse
	err = json.Unmarshal(body, &grokResp)
	if err != nil {
		return nil, fmt.Errorf("response parse error: %w", err)
	}

	if len(grokResp.Choices) == 0 {
		return nil, fmt.Errorf("empty response")
	}

	raw := grokResp.Choices[0].Message.Content

	// 🔥 STEP 1: CLEAN common junk (VERY IMPORTANT)
	raw = cleanAIResponse(raw)

	// 🔥 STEP 2: Parse into map
	var parsed map[string]string
	err = json.Unmarshal([]byte(raw), &parsed)
	if err != nil {
		return nil, fmt.Errorf("invalid JSON from AI: %w\nRAW: %s", err, raw)
	}

	parsed = normalizeEmailContentKeys(parsed)

	// 🔥 STEP 3: Validate required fields
	required := []string{
		"Header-Image",
		"Header",
		"Introductory-Paragraph",
		"CTA",
		"Secondary-Paragraph",
		"Footer",
	}

	for _, key := range required {
		if _, ok := parsed[key]; !ok {
			return nil, fmt.Errorf("missing key: %s", key)
		}
	}

	return parsed, nil
}

func CreatePrompt(Ed EmailDetails) string {
	prompt := fmt.Sprintf(`### System Prompt Start ###
You are a senior copywriter and email marketing strategist specializing in high-conversion, enterprise-grade marketing emails used by Fortune 500 companies and leading tech brands.
### System Prompt End ### 

### Task ###
Your task is to generate a high-converting marketing email. The output MUST be in strict JSON format, where each key represents an email component and each value contains production-ready, email-safe HTML for that component.

### Mail Details 
- Company Name: %s
- Company Safe URL: %s
- Mail Goal (critical: defines tone, urgency, and messaging intent): %s

### Instructions & Constraints ###
1. Output MUST be valid JSON only (no explanations, no extra text).
2. Use email-safe HTML (table-based layout + inline CSS only).
3. Ensure full compatibility with Gmail, Outlook, and major email clients.
4. Do NOT use JavaScript, external CSS, or unsupported HTML tags.
5. Follow modern email design best practices (responsive-friendly structure, clean spacing, readable typography).
6. Apply visual hierarchy using <b>, <i>, <u>, font sizes, and spacing strategically.
7. Use ONLY the provided URLs (logo/header/links). Never fabricate, alter, or shorten URLs.
8. CTA button must be centered, visually prominent, and conversion-focused.
9. Maintain ~200–300 words total content length.
10. Tone should align with the Mail Goal (e.g., urgency, trust, exclusivity, onboarding, retention).
11. Write persuasive, concise, and action-driven copy using proven marketing frameworks (AIDA / PAS where applicable).
12. Return a single JSON object only. Every key below is REQUIRED and must appear exactly as written (same spelling, hyphens, and capitalization).

### Required JSON keys (use these strings verbatim as object keys) ###
You MUST output an object with exactly these six keys — no omissions, no renames, no angle brackets in key names:
- "Header-Image"
- "Header"
- "Introductory-Paragraph"
- "CTA"
- "Secondary-Paragraph"
- "Footer"

### Shape (fill each value with email-safe HTML; use the logo URL only in Header-Image) ###
{
  "Header-Image": "(full-width banner <img> with src=\"%s\", table-based responsive layout)",
  "Header": "(headline HTML)",
  "Introductory-Paragraph": "(opening HTML)",
  "CTA": "(centered button linking to Company Safe URL)",
  "Secondary-Paragraph": "(30–50 words reinforcement HTML)",
  "Footer": "(footer HTML)"
}

### What each value should contain ###
- Header-Image: Full-width banner image using src="%s", spanning entire email container (responsive table layout).
- Header: Strong, benefit-driven headline aligned with the mail goal, styled with bold text and highlighted background.
- Introductory-Paragraph: Engaging opening that builds context, emotional appeal, and urgency to drive CTA clicks.
- CTA: Center-aligned button with compelling action text, high contrast styling, and clickable link to Company Safe URL.
- Secondary-Paragraph: 30–50 words reinforcing value, trust, and appreciation (social proof or reassurance tone).
- Footer: Clean, minimal, professional footer with small text, company identity, and compliance-friendly structure.`, Ed.CompanyName, Ed.SafeUrl, Ed.MailDetails, Ed.CompanyLogo, Ed.CompanyLogo)

	return prompt
}
