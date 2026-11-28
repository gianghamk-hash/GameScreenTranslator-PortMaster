package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	_ "golang.org/x/image/bmp"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

type Config struct {
	APIKeys        string `json:"apiKeys"`
	ModelName      string `json:"modelName"`
	TranslationMode string `json:"translationMode"`
	Style          string `json:"style"`
	CustomGlossary string `json:"customGlossary"`
	CinemaOutline  bool   `json:"cinemaOutline"`
	SubtitleColor  string `json:"subtitleColor"`
	Position       string `json:"position"`
	FontScale      int    `json:"fontScale"`
	Port           int    `json:"port"`
}

func defaultConfig() Config {
	return Config{
		APIKeys:        "",
		ModelName:      "gemini-3.5-flash-lite",
		TranslationMode: "HYBRID",
		Style:          "RPG_FANTASY",
		CustomGlossary: "",
		CinemaOutline:  true,
		SubtitleColor:  "WHITE",
		Position:       "BOTTOM",
		FontScale:      100,
		Port:           8765,
	}
}

type HistoryItem struct {
	Time      string `json:"time"`
	Text      string `json:"text"`
	LatencyMs int64  `json:"latencyMs"`
}

type AppState struct {
	mu           sync.RWMutex
	cfg          Config
	cfgPath      string
	cachePath    string
	parsedFont   *opentype.Font
	httpClient   *http.Client
	keyIndex     int
	keyCooldown  map[string]time.Time
	cache        map[string]string
	history      []HistoryItem
	totalCalls   int
	cacheHits    int
}

func newAppState(cfgPath, fontPath string) *AppState {
	st := &AppState{
		cfg:         defaultConfig(),
		cfgPath:     cfgPath,
		cachePath:   filepath.Join(filepath.Dir(cfgPath), "cache_envi.json"),
		httpClient:  &http.Client{Timeout: 18 * time.Second},
		keyCooldown: make(map[string]time.Time),
		cache:       make(map[string]string),
		history:     make([]HistoryItem, 0, 20),
	}
	st.loadConfig()
	st.loadDiskCache()
	loadOfflineDictionary(filepath.Dir(cfgPath))
	st.tryAutoImportAndroidBackup(filepath.Dir(cfgPath))

	if fb, err := os.ReadFile(fontPath); err == nil {
		if tt, perr := opentype.Parse(fb); perr == nil {
			st.parsedFont = tt
			log.Printf("Loaded & parsed Vietnamese font once: %s (%d bytes)", fontPath, len(fb))
		} else {
			log.Printf("WARNING: Failed to parse font %s: %v", fontPath, perr)
		}
	} else {
		log.Printf("WARNING: Font file not found at %s: %v", fontPath, err)
	}
	return st
}

func (s *AppState) loadConfig() {
	b, err := os.ReadFile(s.cfgPath)
	if err != nil {
		_ = s.saveConfigLocked()
		return
	}
	var loaded Config
	if err := json.Unmarshal(b, &loaded); err == nil {
		if strings.TrimSpace(loaded.ModelName) == "" {
			loaded.ModelName = "gemini-3.5-flash-lite"
		}
		if strings.TrimSpace(loaded.TranslationMode) == "" {
			loaded.TranslationMode = "HYBRID"
		}
		if loaded.Port <= 0 {
			loaded.Port = 8765
		}
		if loaded.FontScale < 60 || loaded.FontScale > 160 {
			loaded.FontScale = 100
		}
		s.cfg = loaded
	}
}

func (s *AppState) saveConfigLocked() error {
	b, err := json.MarshalIndent(s.cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.cfgPath, b, 0644)
}

func (s *AppState) loadDiskCache() {
	b, err := os.ReadFile(s.cachePath)
	if err != nil {
		return
	}
	var loaded map[string]string
	if err := json.Unmarshal(b, &loaded); err == nil && loaded != nil {
		s.cache = loaded
		log.Printf("Loaded %d offline disk-cached EN->VI entries", len(s.cache))
	}
}

func (s *AppState) saveDiskCacheLocked() {
	if b, err := json.Marshal(s.cache); err == nil {
		_ = os.WriteFile(s.cachePath, b, 0644)
	}
}

func (s *AppState) tryAutoImportAndroidBackup(dir string) {
	if strings.TrimSpace(s.cfg.APIKeys) != "" {
		return
	}
	matches, err := filepath.Glob(filepath.Join(dir, "GameScreenTranslator_Backup*.json"))
	if err != nil || len(matches) == 0 {
		return
	}
	raw, err := os.ReadFile(matches[0])
	if err != nil {
		return
	}
	if err := s.importAndroidBackupBytes(raw); err == nil {
		log.Printf("Auto-imported Android backup: %s", matches[0])
	}
}

func (s *AppState) importAndroidBackupBytes(raw []byte) error {
	var wrapper struct {
		Settings struct {
			APIKey            string `json:"apiKey"`
			ModelName         string `json:"modelName"`
			TranslationMode   string `json:"translationMode"`
			TranslationStyle  string `json:"translationStyle"`
			CustomGlossary    string `json:"customGlossary"`
			CinemaOutlineMode bool   `json:"cinemaOutlineMode"`
			SubtitleColor     string `json:"subtitleColor"`
		} `json:"settings"`
	}
	if err := json.Unmarshal(raw, &wrapper); err != nil {
		return err
	}
	if strings.TrimSpace(wrapper.Settings.APIKey) == "" {
		return fmt.Errorf("file JSON không chứa Gemini apiKey")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cfg.APIKeys = strings.TrimSpace(wrapper.Settings.APIKey)
	if wrapper.Settings.ModelName != "" {
		s.cfg.ModelName = wrapper.Settings.ModelName
	}
	if strings.TrimSpace(wrapper.Settings.TranslationMode) != "" {
		s.cfg.TranslationMode = strings.ToUpper(strings.TrimSpace(wrapper.Settings.TranslationMode))
	} else {
		s.cfg.TranslationMode = "HYBRID"
	}
	if wrapper.Settings.TranslationStyle != "" {
		s.cfg.Style = wrapper.Settings.TranslationStyle
	}
	s.cfg.CustomGlossary = wrapper.Settings.CustomGlossary
	s.cfg.CinemaOutline = wrapper.Settings.CinemaOutlineMode
	if wrapper.Settings.SubtitleColor != "" {
		s.cfg.SubtitleColor = wrapper.Settings.SubtitleColor
	}
	return s.saveConfigLocked()
}

func (s *AppState) splitKeys(raw string) []string {
	replacer := strings.NewReplacer(",", "\n", ";", "\n", "\r", "")
	parts := strings.Split(replacer.Replace(raw), "\n")
	out := make([]string, 0, len(parts))
	seen := make(map[string]bool)
	for _, p := range parts {
		k := strings.TrimSpace(p)
		if k != "" && !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	return out
}

func (s *AppState) pickKey(keys []string, excluded map[string]bool) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	n := len(keys)
	if n == 0 {
		return ""
	}
	start := s.keyIndex % n
	for off := 0; off < n; off++ {
		idx := (start + off) % n
		cand := keys[idx]
		if excluded[cand] {
			continue
		}
		if until, ok := s.keyCooldown[cand]; ok && now.Before(until) {
			continue
		}
		s.keyIndex = (idx + 1) % n
		return cand
	}
	return ""
}

func (s *AppState) markRateLimited(key string) {
	s.mu.Lock()
	s.keyCooldown[key] = time.Now().Add(35 * time.Second)
	s.mu.Unlock()
}

func styleInstruction(style string) string {
	switch style {
	case "ACTION_MODERN":
		return "Văn phong game hành động/hiện đại: ngắn gọn, mạnh mẽ, tự nhiên."
	case "VISUAL_NOVEL":
		return "Văn phong Visual Novel/cốt truyện: giàu cảm xúc, mượt mà như phụ đề phim."
	case "LITERAL_UI":
		return "Văn phong sát nghĩa, gọn gàng cho menu, kỹ năng, vật phẩm."
	default:
		return "Văn phong game RPG giả tưởng/nhập vai: giàu khí chất, tự nhiên, giữ nguyên tên riêng nhân vật và địa danh."
	}
}

func (s *AppState) translateImageWithGemini(jpegBytes []byte) (string, error) {
	s.mu.RLock()
	cfg := s.cfg
	s.mu.RUnlock()

	keys := s.splitKeys(cfg.APIKeys)
	if len(keys) == 0 {
		return "", fmt.Errorf("Chưa nhập Gemini API Key! Hãy mở Web UI cổng %d trên điện thoại để dán Key.", cfg.Port)
	}

	b64 := base64.StdEncoding.EncodeToString(jpegBytes)
	prompt := fmt.Sprintf(
		"Bạn là chuyên gia Việt hóa phụ đề game retro tiếng Anh sang tiếng Việt. Đọc đoạn thoại hoặc menu tiếng Anh nổi bật nhất trong ảnh game này và dịch sang tiếng Việt. %s Giữ nguyên tên riêng nhân vật, địa danh. ",
		styleInstruction(cfg.Style),
	)
	if strings.TrimSpace(cfg.CustomGlossary) != "" {
		prompt += "Từ điển/tên riêng bắt buộc: " + strings.TrimSpace(cfg.CustomGlossary) + ". "
	}
	prompt += "Nếu là danh sách lựa chọn, xuống dòng theo 1., 2., 3. Nếu ảnh không có chữ thoại rõ ràng, trả về NO_TEXT. Chỉ trả về DUY NHẤT bản dịch tiếng Việt, không giải thích."

	excluded := make(map[string]bool)
	allowThinking := strings.Contains(cfg.ModelName, "3.") || strings.Contains(cfg.ModelName, "2.5")

	for attempt := 0; attempt < len(keys)+2; attempt++ {
		apiKey := s.pickKey(keys, excluded)
		if apiKey == "" {
			return "", fmt.Errorf("Tất cả Gemini API Key đang chạm giới hạn 429, thử lại sau vài giây!")
		}

		genCfg := map[string]any{
			"temperature":     0.2,
			"maxOutputTokens": 280,
		}
		if allowThinking {
			genCfg["thinkingConfig"] = map[string]any{"thinkingBudget": 0}
		}

		payload := map[string]any{
			"contents": []any{
				map[string]any{
					"parts": []any{
						map[string]any{"text": prompt},
						map[string]any{
							"inlineData": map[string]any{
								"mimeType": "image/jpeg",
								"data":     b64,
							},
						},
					},
				},
			},
			"generationConfig": genCfg,
		}

		bodyBytes, _ := json.Marshal(payload)
		url := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent?key=%s", cfg.ModelName, apiKey)
		req, err := http.NewRequest("POST", url, bytes.NewReader(bodyBytes))
		if err != nil {
			return "", err
		}
		req.Header.Set("Content-Type", "application/json")

		resp, err := s.httpClient.Do(req)
		if err != nil {
			return "", fmt.Errorf("Lỗi mạng Gemini: %v", err)
		}
		respBody, _ := io.ReadAll(resp.Body)
		resp.Body.Close()

		if resp.StatusCode == 429 {
			s.markRateLimited(apiKey)
			excluded[apiKey] = true
			continue
		}
		if resp.StatusCode == 400 && allowThinking {
			allowThinking = false
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			snippet := string(respBody)
			if len(snippet) > 120 {
				snippet = snippet[:120]
			}
			return "", fmt.Errorf("Gemini HTTP %d: %s", resp.StatusCode, snippet)
		}

		var parsed struct {
			Candidates []struct {
				Content struct {
					Parts []struct {
						Text string `json:"text"`
					} `json:"parts"`
				} `json:"content"`
			} `json:"candidates"`
		}
		if err := json.Unmarshal(respBody, &parsed); err != nil {
			return "", fmt.Errorf("Lỗi đọc JSON Gemini: %v", err)
		}
		if len(parsed.Candidates) == 0 || len(parsed.Candidates[0].Content.Parts) == 0 {
			return "", fmt.Errorf("Gemini trả về rỗng")
		}
		txt := strings.TrimSpace(parsed.Candidates[0].Content.Parts[0].Text)
		txt = strings.Trim(txt, "\"")
		return txt, nil
	}
	return "", fmt.Errorf("Không gọi được Gemini API")
}

func (s *AppState) renderSubtitleOverlayPNG(width, height int, text string) ([]byte, error) {
	if width < 160 {
		width = 640
	}
	if height < 120 {
		height = 480
	}

	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	if s.parsedFont == nil || strings.TrimSpace(text) == "" {
		var buf bytes.Buffer
		_ = png.Encode(&buf, dst)
		return buf.Bytes(), nil
	}

	s.mu.RLock()
	cfg := s.cfg
	s.mu.RUnlock()

	basePt := float64(height) * 0.046 * (float64(cfg.FontScale) / 100.0)
	if basePt < 10 {
		basePt = 10
	}
	if basePt > 38 {
		basePt = 38
	}

	maxTextWidth := int(float64(width) * 0.88)
	var face font.Face
	var lines []string
	var lineHeight, padX, padY int
	var err error

	// Tự co nhỏ cỡ chữ tối đa 3 nhịp nếu phụ đề quá dài trên màn retro nhỏ (144p/240p)
	for shrink := 0; shrink < 4; shrink++ {
		if face != nil {
			_ = face.Close()
		}
		face, err = opentype.NewFace(s.parsedFont, &opentype.FaceOptions{
			Size:    basePt,
			DPI:     72,
			Hinting: font.HintingFull,
		})
		if err != nil {
			return nil, err
		}
		lines = wrapVietnameseLines(text, face, maxTextWidth)
		m := face.Metrics()
		lineHeight = (m.Ascent + m.Descent).Ceil() + int(basePt*0.26)
		padX = int(basePt * 0.70)
		padY = int(basePt * 0.40)
		estH := len(lines)*lineHeight + padY*2
		if float64(estH) <= float64(height)*0.72 || basePt <= 9.5 {
			break
		}
		basePt *= 0.84
	}
	defer face.Close()
	metrics := face.Metrics()

	maxLineW := 0
	for _, ln := range lines {
		w := font.MeasureString(face, ln).Ceil()
		if w > maxLineW {
			maxLineW = w
		}
	}

	boxW := maxLineW + padX*2
	if boxW > width-12 {
		boxW = width - 12
	}
	boxH := len(lines)*lineHeight + padY*2
	boxX := (width - boxW) / 2
	var boxY int
	if strings.EqualFold(cfg.Position, "TOP") {
		boxY = int(float64(height) * 0.04)
	} else {
		boxY = height - boxH - int(float64(height)*0.04)
	}
	if boxY < 4 {
		boxY = 4
	}

	if !cfg.CinemaOutline {
		bg := color.RGBA{R: 11, G: 15, B: 23, A: 225}
		draw.Draw(dst, image.Rect(boxX, boxY, boxX+boxW, boxY+boxH), &image.Uniform{C: bg}, image.Point{}, draw.Src)
	}

	textColor := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	switch strings.ToUpper(cfg.SubtitleColor) {
	case "YELLOW":
		textColor = color.RGBA{R: 253, G: 224, B: 71, A: 255}
	case "CYAN":
		textColor = color.RGBA{R: 0, G: 212, B: 255, A: 255}
	case "GREEN":
		textColor = color.RGBA{R: 74, G: 222, B: 128, A: 255}
	}

	outlineRadius := 2
	if basePt >= 22 {
		outlineRadius = 3
	}

	ascent := metrics.Ascent.Ceil()
	for i, ln := range lines {
		lw := font.MeasureString(face, ln).Ceil()
		var startX int
		if len(lines) > 1 && strings.Contains(text, "\n") {
			startX = boxX + padX
		} else {
			startX = (width - lw) / 2
		}
		baselineY := boxY + padY + i*lineHeight + ascent

		// Vẽ viền đen dày sắc nét quanh chữ (Cinema Outline)
		outlineDrawer := &font.Drawer{
			Dst:  dst,
			Src:  image.NewUniform(color.RGBA{R: 0, G: 0, B: 0, A: 255}),
			Face: face,
		}
		for dx := -outlineRadius; dx <= outlineRadius; dx++ {
			for dy := -outlineRadius; dy <= outlineRadius; dy++ {
				if dx == 0 && dy == 0 {
					continue
				}
				outlineDrawer.Dot = fixed.P(startX+dx, baselineY+dy)
				outlineDrawer.DrawString(ln)
			}
		}

		// Vẽ chữ chính
		mainDrawer := &font.Drawer{
			Dst:  dst,
			Src:  image.NewUniform(textColor),
			Face: face,
			Dot:  fixed.P(startX, baselineY),
		}
		mainDrawer.DrawString(ln)
	}

	var out bytes.Buffer
	if err := png.Encode(&out, dst); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func wrapVietnameseLines(text string, face font.Face, maxWidth int) []string {
	paragraphs := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	var result []string
	for _, para := range paragraphs {
		p := strings.TrimSpace(para)
		if p == "" {
			continue
		}
		words := strings.Fields(p)
		if len(words) == 0 {
			continue
		}
		var expanded []string
		for _, w := range words {
			if font.MeasureString(face, w).Ceil() <= maxWidth {
				expanded = append(expanded, w)
				continue
			}
			// Ngắt theo rune nếu 1 từ đơn quá dài vượt bề rộng màn hình
			runes := []rune(w)
			chunk := ""
			for _, r := range runes {
				cand := chunk + string(r)
				if chunk != "" && font.MeasureString(face, cand).Ceil() > maxWidth {
					expanded = append(expanded, chunk)
					chunk = string(r)
				} else {
					chunk = cand
				}
			}
			if chunk != "" {
				expanded = append(expanded, chunk)
			}
		}
		cur := expanded[0]
		for _, w := range expanded[1:] {
			cand := cur + " " + w
			if font.MeasureString(face, cand).Ceil() <= maxWidth {
				cur = cand
			} else {
				result = append(result, cur)
				cur = w
			}
		}
		result = append(result, cur)
	}
	if len(result) == 0 {
		result = append(result, text)
	}
	return result
}

func (s *AppState) handleRetroArchAI(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	body, err := io.ReadAll(io.LimitReader(r.Body, 12*1024*1024))
	if err != nil {
		http.Error(w, "read error", http.StatusBadRequest)
		return
	}

	var req struct {
		Image string `json:"image"`
	}
	if err := json.Unmarshal(body, &req); err != nil || req.Image == "" {
		http.Error(w, "invalid json image", http.StatusBadRequest)
		return
	}

	cleanB64 := strings.NewReplacer("\r", "", "\n", "", " ", "").Replace(req.Image)
	imgBytes, err := base64.StdEncoding.DecodeString(cleanB64)
	if err != nil {
		imgBytes, err = base64.RawStdEncoding.DecodeString(strings.TrimRight(cleanB64, "="))
	}
	if err != nil {
		http.Error(w, "invalid base64", http.StatusBadRequest)
		return
	}

	decoded, _, err := image.Decode(bytes.NewReader(imgBytes))
	if err != nil {
		http.Error(w, "unsupported image format", http.StatusBadRequest)
		return
	}
	bounds := decoded.Bounds()
	wPx, hPx := bounds.Dx(), bounds.Dy()

	var jpegBuf bytes.Buffer
	if err := jpeg.Encode(&jpegBuf, decoded, &jpeg.Options{Quality: 78}); err != nil {
		http.Error(w, "jpeg encode error", http.StatusInternalServerError)
		return
	}

	sum := sha256.Sum256(jpegBuf.Bytes())
	cacheKey := hex.EncodeToString(sum[:8])

	s.mu.RLock()
	cached, ok := s.cache[cacheKey]
	s.mu.RUnlock()

	s.mu.RLock()
	curMode := strings.ToUpper(s.cfg.TranslationMode)
	curGlossary := s.cfg.CustomGlossary
	s.mu.RUnlock()

	var translated string
	if ok {
		translated = cached
		s.mu.Lock()
		s.cacheHits++
		s.mu.Unlock()
	} else {
		tryOffline := func(fallbackReason string) string {
			var pngForOcr bytes.Buffer
			_ = png.Encode(&pngForOcr, decoded)
			if ocrText, okOcr := runLocalTesseractOCR(filepath.Dir(s.cfgPath), pngForOcr.Bytes()); okOcr {
				if ocrText == "" {
					return ""
				}
				return translateOfflineEnVi(ocrText, curGlossary) + " (Offline)"
			}
			if fallbackReason != "" {
				return fallbackReason + " • Offline cần file offline/tesseract"
			}
			return "Chế độ Offline cần đặt binary tesseract ARM64 vào gametranslator/offline/tesseract (hoặc bật HYBRID + Wi-Fi)"
		}

		if curMode == "OFFLINE" {
			translated = tryOffline("")
		} else {
			aiRes, aiErr := s.translateImageWithGemini(jpegBuf.Bytes())
			if aiErr == nil {
				if strings.EqualFold(strings.TrimSpace(aiRes), "NO_TEXT") {
					translated = ""
				} else {
					translated = aiRes
					if translated != "" {
						s.mu.Lock()
						if len(s.cache) > 600 {
							s.cache = make(map[string]string)
						}
						s.cache[cacheKey] = translated
						s.saveDiskCacheLocked()
						s.totalCalls++
						s.history = append([]HistoryItem{{
							Time:      time.Now().Format("15:04:05"),
							Text:      translated,
							LatencyMs: time.Since(start).Milliseconds(),
						}}, s.history...)
						if len(s.history) > 20 {
							s.history = s.history[:20]
						}
						s.mu.Unlock()
					}
				}
			} else if curMode == "HYBRID" {
				translated = tryOffline("Mất mạng/AI lỗi")
			} else {
				translated = "Lỗi: " + aiErr.Error()
			}
		}
	}

	overlayPNG, err := s.renderSubtitleOverlayPNG(wPx, hPx, translated)
	if err != nil {
		http.Error(w, "render error", http.StatusInternalServerError)
		return
	}

	respObj := map[string]string{
		"image": base64.StdEncoding.EncodeToString(overlayPNG),
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(respObj)
	log.Printf("Translated (%dx%d) in %dms -> %s", wPx, hPx, time.Since(start).Milliseconds(), translated)
}

const webDashboardHTML = `<!DOCTYPE html>
<html lang="vi">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>GameScreenTranslator — Trimui PortMaster</title>
<style>
  body { background:#0d1117; color:#f0f6fc; font-family:system-ui,-apple-system,sans-serif; margin:0; padding:16px; }
  .wrap { max-width:520px; margin:0 auto; }
  .card { background:#161b22; border:1px solid #30363d; border-radius:14px; padding:16px; margin-bottom:12px; }
  h1 { font-size:19px; margin:0 0 4px 0; color:#00d4ff; }
  .sub { font-size:12px; color:#9ba6b2; margin-bottom:14px; }
  label { display:block; font-size:12.5px; color:#9ba6b2; margin:10px 0 4px; }
  input, select, textarea { width:100%; box-sizing:border-box; background:#0d1117; color:#f0f6fc; border:1px solid #30363d; border-radius:10px; padding:10px; font-size:14px; }
  .row { display:flex; gap:8px; margin-top:12px; }
  button { flex:1; background:#3b82f6; color:#fff; border:none; border-radius:10px; padding:11px; font-weight:700; font-size:13.5px; cursor:pointer; }
  button.sec { background:#1f2630; border:1px solid #30363d; color:#00d4ff; }
  button.ok { background:#16a34a; }
  .msg { margin-top:10px; font-size:13px; color:#4ade80; min-height:18px; }
  .hist { font-size:12.5px; color:#c9d1d9; border-top:1px solid #262c36; padding:6px 0; }
</style>
</head>
<body>
<div class="wrap">
  <h1>GameScreenTranslator • PortMaster</h1>
  <div class="sub">Trimui Smart Pro S (Stock OS) • RetroArch AI Service Bridge</div>

  <div class="card">
    <label>Gemini API Key (mỗi dòng 1 key để chống 429)</label>
    <textarea id="apiKeys" rows="2" placeholder="AIza..."></textarea>

    <label>Model Gemini</label>
    <input id="modelName" value="gemini-3.5-flash-lite">

    <label>Chế độ dịch (Chỉ Anh → Việt)</label>
    <select id="translationMode">
      <option value="HYBRID">Hybrid (AI Gemini + Tự dự phòng Offline)</option>
      <option value="ONLINE">Chỉ AI Gemini Vision</option>
      <option value="OFFLINE">Chỉ Offline (Tesseract + Từ điển + Cache đĩa)</option>
    </select>

    <label>Văn phong dịch</label>
    <select id="style">
      <option value="RPG_FANTASY">RPG / Giả tưởng</option>
      <option value="ACTION_MODERN">Hành động / Hiện đại</option>
      <option value="VISUAL_NOVEL">Visual Novel</option>
      <option value="LITERAL_UI">Sát nghĩa / Menu</option>
    </select>

    <label>Từ điển / Tên riêng (vd: Cloud, Midgar, Guild=Công hội)</label>
    <input id="customGlossary" placeholder="Cloud, Midgar">

    <label>Kiểu hiển thị & Vị trí phụ đề</label>
    <div class="row" style="margin-top:4px">
      <select id="cinemaOutline">
        <option value="true">Viền đen không nền (Rạp phim)</option>
        <option value="false">Hộp nền tối</option>
      </select>
      <select id="position">
        <option value="BOTTOM">Dưới màn hình</option>
        <option value="TOP">Trên màn hình</option>
      </select>
    </div>

    <label>Màu chữ & Cỡ chữ (%)</label>
    <div class="row" style="margin-top:4px">
      <select id="subtitleColor">
        <option value="WHITE">Trắng</option>
        <option value="YELLOW">Vàng</option>
        <option value="CYAN">Cyan</option>
        <option value="GREEN">Xanh lá</option>
      </select>
      <input id="fontScale" type="number" min="60" max="160" value="100">
    </div>

    <div class="row">
      <button onclick="saveCfg()">Lưu cấu hình</button>
      <button class="sec" onclick="document.getElementById('jsonFile').click()">Nhập JSON Android</button>
      <input id="jsonFile" type="file" accept=".json" style="display:none" onchange="importJson(this)">
    </div>
    <div class="msg" id="msg"></div>
  </div>

  <div class="card">
    <div style="font-weight:700; margin-bottom:6px; color:#00d4ff;">Gói dịch Offline (Anh → Việt)</div>
    <div class="sub" id="offStatus" style="margin-bottom:8px;">Đang kiểm tra...</div>
    <div class="row" style="margin-top:4px;">
      <button class="ok" id="btnDlOff" onclick="downloadOffline()">Tải gói Offline</button>
      <button class="sec" onclick="deleteOffline()">Xóa gói</button>
    </div>
  </div>

  <div class="card">
    <div style="font-weight:700; margin-bottom:6px; color:#00d4ff;">Lịch sử dịch gần nhất</div>
    <div id="hist">Chưa có câu dịch nào.</div>
  </div>
</div>
<script>
async function loadStatus() {
  const r = await fetch('/api/status');
  const d = await r.json();
  const c = d.config;
  document.getElementById('apiKeys').value = c.apiKeys || '';
  document.getElementById('modelName').value = c.modelName || 'gemini-3.5-flash-lite';
  document.getElementById('translationMode').value = c.translationMode || 'HYBRID';
  document.getElementById('style').value = c.style || 'RPG_FANTASY';
  document.getElementById('customGlossary').value = c.customGlossary || '';
  document.getElementById('cinemaOutline').value = String(c.cinemaOutline);
  document.getElementById('position').value = c.position || 'BOTTOM';
  document.getElementById('subtitleColor').value = c.subtitleColor || 'WHITE';
  document.getElementById('fontScale').value = c.fontScale || 100;
  const off = d.offline || {};
  const totalEntries = (off.phraseCount || 0) + (off.wordCount || 0);
  const ocrTag = off.tessDataReady ? ('OCR ' + off.tessDataSizeMB + 'MB OK') : 'Chưa tải OCR';
  document.getElementById('offStatus').textContent = (off.dictLoaded ? ('Từ điển: ' + totalEntries + ' mục • ') : 'Chưa tải từ điển • ') + ocrTag;
  const esc = s => String(s || '').replace(/&/g,'&amp;').replace(/</g,'&lt;').replace(/>/g,'&gt;');
  const h = d.history || [];
  document.getElementById('hist').innerHTML = h.length ? h.map(x => '<div class="hist"><b>[' + esc(x.time) + ' • ' + x.latencyMs + 'ms]</b> ' + esc(x.text) + '</div>').join('') : 'Chưa có câu dịch nào.';
}
async function saveCfg() {
  const payload = {
    apiKeys: document.getElementById('apiKeys').value,
    modelName: document.getElementById('modelName').value,
    translationMode: document.getElementById('translationMode').value,
    style: document.getElementById('style').value,
    customGlossary: document.getElementById('customGlossary').value,
    cinemaOutline: document.getElementById('cinemaOutline').value === 'true',
    position: document.getElementById('position').value,
    subtitleColor: document.getElementById('subtitleColor').value,
    fontScale: parseInt(document.getElementById('fontScale').value || '100', 10)
  };
  const r = await fetch('/api/config', { method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify(payload) });
  document.getElementById('msg').textContent = r.ok ? 'Đã lưu cấu hình thành công!' : 'Lỗi lưu cấu hình!';
}
async function importJson(input) {
  if (!input.files || !input.files[0]) return;
  const txt = await input.files[0].text();
  const r = await fetch('/api/import', { method:'POST', headers:{'Content-Type':'application/json'}, body:txt });
  if (r.ok) {
    document.getElementById('msg').textContent = 'Đã nhập cấu hình từ Backup JSON Android!';
    loadStatus();
  } else {
    document.getElementById('msg').textContent = 'File JSON không hợp lệ!';
  }
}
async function downloadOffline() {
  const btn = document.getElementById('btnDlOff');
  btn.disabled = true;
  document.getElementById('offStatus').textContent = 'Đang tải gói Offline (Từ điển + OCR ~4MB)...';
  try {
    const r = await fetch('/api/offline/download', { method:'POST' });
    const txt = await r.text();
    document.getElementById('msg').textContent = r.ok ? 'Đã tải xong gói Offline EN→VI!' : ('Lỗi: ' + txt);
  } catch (e) {
    document.getElementById('msg').textContent = 'Lỗi kết nối: ' + e;
  }
  btn.disabled = false;
  loadStatus();
}
async function deleteOffline() {
  await fetch('/api/offline/delete', { method:'POST' });
  document.getElementById('msg').textContent = 'Đã xóa gói Offline.';
  loadStatus();
}
loadStatus();
</script>
</body>
</html>`

func main() {
	cfgPath := flag.String("config", "./config.json", "Path to config.json")
	fontPath := flag.String("font", "./font.ttf", "Path to Vietnamese TTF font")
	flag.Parse()

	state := newAppState(*cfgPath, *fontPath)

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			state.handleRetroArchAI(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(webDashboardHTML))
	})

	mux.HandleFunc("/api/status", func(w http.ResponseWriter, r *http.Request) {
		state.mu.RLock()
		resp := map[string]any{
			"config":     state.cfg,
			"history":    state.history,
			"totalCalls": state.totalCalls,
			"cacheHits":  state.cacheHits,
			"offline":    getOfflinePackStatus(filepath.Dir(state.cfgPath)),
		}
		state.mu.RUnlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	})

	mux.HandleFunc("/api/config", func(w http.ResponseWriter, r *http.Request) {
		var incoming Config
		if err := json.NewDecoder(r.Body).Decode(&incoming); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		state.mu.Lock()
		incoming.Port = state.cfg.Port
		if strings.TrimSpace(incoming.ModelName) == "" {
			incoming.ModelName = "gemini-3.5-flash-lite"
		}
		if strings.TrimSpace(incoming.TranslationMode) == "" {
			incoming.TranslationMode = "HYBRID"
		}
		if incoming.FontScale < 60 || incoming.FontScale > 160 {
			incoming.FontScale = 100
		}
		state.cfg = incoming
		err := state.saveConfigLocked()
		state.mu.Unlock()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	})

	mux.HandleFunc("/api/import", func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(io.LimitReader(r.Body, 2*1024*1024))
		if err != nil {
			http.Error(w, "read error", http.StatusBadRequest)
			return
		}
		if err := state.importAndroidBackupBytes(raw); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusOK)
	})

	mux.HandleFunc("/api/offline/download", func(w http.ResponseWriter, r *http.Request) {
		if err := downloadOfflinePack(filepath.Dir(state.cfgPath)); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	})

	mux.HandleFunc("/api/offline/delete", func(w http.ResponseWriter, r *http.Request) {
		deleteOfflinePack(filepath.Dir(state.cfgPath))
		w.WriteHeader(http.StatusOK)
	})

	addr := fmt.Sprintf("0.0.0.0:%d", state.cfg.Port)
	log.Printf("GameScreenTranslator PortMaster Bridge listening on http://%s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatalf("Server error: %v", err)
	}
}
