package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type EmailDetails struct {
	CompanyName string `json:"companyname"`
	CompanyLogo string `json:"companylogo"`
	MailDetails string `json:"maildetails"`
	SafeUrl     string `json:"safeurl"`
}

type EmailOutput struct {
	Content   map[string]string `json:"content"` // ✅ FIXED
	CreatedAt time.Time         `json:"created_at"`
}

// emailComponentOrder is the vertical stack order for the final HTML email body.
var emailComponentOrder = []string{
	"Header-Image",
	"Header",
	"Introductory-Paragraph",
	"CTA",
	"Secondary-Paragraph",
	"Footer",
}

func sanitizeEmailHTMLFragment(s string) string {
	s = strings.ReplaceAll(s, `\"`, `"`)
	return strings.TrimSpace(s)
}

func mergeEmailComponents(content map[string]string) string {
	var b strings.Builder
	for _, key := range emailComponentOrder {
		if frag, ok := content[key]; ok {
			if frag = sanitizeEmailHTMLFragment(frag); frag != "" {
				b.WriteString(frag)
			}
		}
	}
	return b.String()
}

func emailDocumentShell(innerBodyHTML string) string {
	return `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<meta http-equiv="X-UA-Compatible" content="IE=edge">
<title>Email</title>
</head>
<body style="margin:0;padding:0;background-color:#f4f4f4;">
<table role="presentation" cellpadding="0" cellspacing="0" border="0" width="100%" style="margin:0;padding:0;background-color:#f4f4f4;">
<tr><td align="center" style="padding:0;">
<table role="presentation" cellpadding="0" cellspacing="0" border="0" width="100%" style="max-width:600px;margin:0 auto;">
<tr><td style="padding:0;font-family:Arial,Helvetica,sans-serif;">` + innerBodyHTML + `</td></tr>
</table>
</td></tr>
</table>
</body>
</html>`
}

// GenerateEmailFromComponents reads outputs/{filename} JSON, merges email sections into one body,
// wraps them in an email-safe HTML document, writes outputs/{stem}.html, and returns the full HTML bytes.
func GenerateEmailFromComponents(filename string) ([]byte, error) {
	base := filepath.Base(filename)
	if !strings.EqualFold(filepath.Ext(base), ".json") {
		return nil, fmt.Errorf("expected a .json file in outputs")
	}
	jsonPath := filepath.Join("outputs", base)
	data, err := os.ReadFile(jsonPath)
	if err != nil {
		return nil, err
	}
	var out EmailOutput
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	if out.Content == nil {
		return nil, fmt.Errorf("missing content in json")
	}
	merged := mergeEmailComponents(out.Content)
	if merged == "" {
		return nil, fmt.Errorf("no mergeable html in content")
	}
	doc := emailDocumentShell(merged)
	htmlBytes := []byte(doc)

	stem := strings.TrimSuffix(base, filepath.Ext(base))
	htmlPath := filepath.Join("outputs", stem+".html")
	if err := os.WriteFile(htmlPath, htmlBytes, 0644); err != nil {
		return nil, err
	}
	return htmlBytes, nil
}

func GenerateEmail(w http.ResponseWriter, r *http.Request) {
	// Step 1: Decode request
	var ed EmailDetails
	err := json.NewDecoder(r.Body).Decode(&ed)
	if err != nil {
		log.Println("Decode error:", err)
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	// 🔥 Step 1.1: Basic validation
	if ed.CompanyName == "" || ed.SafeUrl == "" || ed.MailDetails == "" {
		http.Error(w, "Missing required fields", http.StatusBadRequest)
		return
	}

	// Step 2: Call Grok (returns parsed JSON now)
	content, err := GrokEmailGeneration(ed)
	if err != nil {
		log.Println("Grok error:", err)
		http.Error(w, "AI generation failed", http.StatusInternalServerError)
		return
	}

	// Step 3: Prepare output
	output := EmailOutput{
		Content:   content,
		CreatedAt: time.Now(),
	}

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	err = enc.Encode(&output)
	if err != nil {
		log.Println("Marshal error:", err)
		http.Error(w, "Internal error", http.StatusInternalServerError)
		return
	}
	jsonData := bytes.TrimSuffix(buf.Bytes(), []byte{'\n'})

	// Step 4: Save file
	err = os.MkdirAll("outputs", os.ModePerm)
	if err != nil {
		log.Println("Folder error:", err)
		http.Error(w, "Storage error", http.StatusInternalServerError)
		return
	}

	fileName := fmt.Sprintf("email_%s.json", time.Now().Format("20060102_150405"))
	filePath := filepath.Join("outputs", fileName)

	err = os.WriteFile(filePath, jsonData, 0644)
	if err != nil {
		log.Println("Write error:", err)
		http.Error(w, "Failed to save file", http.StatusInternalServerError)
		return
	}

	// Step 5: Response (NO HTML ESCAPING)
	w.Header().Set("Content-Type", "application/json")

	response := map[string]string{
		"message":  "Email generated successfully",
		"fileName": fileName,
	}

	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false) // 🔥 IMPORTANT
	encoder.Encode(response)
}

func GetEmail(w http.ResponseWriter, r *http.Request) {
	fileName := r.URL.Query().Get("file")
	if fileName == "" {
		http.Error(w, "file query param required", http.StatusBadRequest)
		return
	}
	fileName = filepath.Base(fileName)

	htmlBytes, err := GenerateEmailFromComponents(fileName)
	if err != nil {
		log.Println("GetEmail:", err)
		http.Error(w, "Email not found", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(htmlBytes)
}
