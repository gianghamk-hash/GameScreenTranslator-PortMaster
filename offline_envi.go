package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"
)

const (
	tessdataFastURL = "https://github.com/tesseract-ocr/tessdata_fast/raw/main/eng.traineddata"
	offlineDictURL  = "https://raw.githubusercontent.com/gianghamk-hash/GameScreenTranslator-PortMaster/main/portmaster/gametranslator/offline/dict_envi.json"
)

type OfflineDictData struct {
	Version string            `json:"version"`
	Phrases map[string]string `json:"phrases"`
	Words   map[string]string `json:"words"`
}

type OfflinePackStatus struct {
	DictLoaded      bool   `json:"dictLoaded"`
	PhraseCount     int    `json:"phraseCount"`
	WordCount       int    `json:"wordCount"`
	TessDataReady   bool   `json:"tessDataReady"`
	TessDataSizeMB  string `json:"tessDataSizeMB"`
	TesseractBinOk  bool   `json:"tesseractBinOk"`
}

var (
	offlineDictMu sync.RWMutex
	extPhrases    = map[string]string{}
	extWords      = map[string]string{}
)

var fallbackPhrasesEnVi = map[string]string{
	"new game": "Chơi mới", "continue": "Tiếp tục", "load game": "Tải game", "save game": "Lưu game",
	"press start": "Nhấn Start", "game over": "Trò chơi kết thúc", "you died": "Bạn đã tử trận",
	"level up": "Lên cấp!", "not enough mp": "Không đủ MP!", "it is locked": "Nó đã bị khóa.",
}

var fallbackWordsEnVi = map[string]string{
	"i": "tôi", "you": "bạn", "we": "chúng ta", "must": "phải", "leave": "rời khỏi",
	"tonight": "đêm nay", "before": "trước khi", "gate": "cổng", "hero": "anh hùng",
	"boss": "trùm", "sword": "kiếm", "potion": "bình máu", "gold": "vàng",
}

func loadOfflineDictionary(baseDir string) {
	p := filepath.Join(baseDir, "offline", "dict_envi.json")
	raw, err := os.ReadFile(p)
	if err != nil {
		return
	}
	var parsed OfflineDictData
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return
	}
	offlineDictMu.Lock()
	if parsed.Phrases != nil {
		extPhrases = parsed.Phrases
	}
	if parsed.Words != nil {
		extWords = parsed.Words
	}
	offlineDictMu.Unlock()
}

func getOfflinePackStatus(baseDir string) OfflinePackStatus {
	offlineDictMu.RLock()
	pCount := len(extPhrases)
	wCount := len(extWords)
	offlineDictMu.RUnlock()

	tdPath := filepath.Join(baseDir, "offline", "eng.traineddata")
	tdReady := false
	tdSize := "0.0"
	if fi, err := os.Stat(tdPath); err == nil && fi.Size() > 100000 {
		tdReady = true
		tdSize = fmt.Sprintf("%.1f", float64(fi.Size())/(1024.0*1024.0))
	}

	tessOk := false
	if fi, err := os.Stat(filepath.Join(baseDir, "offline", "tesseract")); err == nil && !fi.IsDir() {
		tessOk = true
	} else if _, err := exec.LookPath("tesseract"); err == nil {
		tessOk = true
	}

	return OfflinePackStatus{
		DictLoaded:     (pCount + wCount) > 0,
		PhraseCount:    pCount,
		WordCount:      wCount,
		TessDataReady:  tdReady,
		TessDataSizeMB: tdSize,
		TesseractBinOk: tessOk,
	}
}

func downloadFileTo(client *http.Client, urlStr, dstPath string) error {
	if err := os.MkdirAll(filepath.Dir(dstPath), 0755); err != nil {
		return err
	}
	req, err := http.NewRequest("GET", urlStr, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "GameScreenTranslator-PortMaster")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d khi tải %s", resp.StatusCode, filepath.Base(dstPath))
	}
	tmpPath := dstPath + ".tmp"
	out, err := os.Create(tmpPath)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, resp.Body)
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(tmpPath)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(tmpPath)
		return closeErr
	}
	return os.Rename(tmpPath, dstPath)
}

func downloadOfflinePack(baseDir string) error {
	client := &http.Client{Timeout: 60 * time.Second}
	dictDst := filepath.Join(baseDir, "offline", "dict_envi.json")
	if err := downloadFileTo(client, offlineDictURL, dictDst); err != nil {
		// Nếu chưa push dict lên GitHub mà đã có sẵn local thì bỏ qua lỗi tải dict
		if _, statErr := os.Stat(dictDst); statErr != nil {
			return fmt.Errorf("Lỗi tải từ điển EN-VI: %v", err)
		}
	}
	loadOfflineDictionary(baseDir)

	tdDst := filepath.Join(baseDir, "offline", "eng.traineddata")
	if err := downloadFileTo(client, tessdataFastURL, tdDst); err != nil {
		return fmt.Errorf("Lỗi tải gói OCR eng.traineddata: %v", err)
	}
	return nil
}

func deleteOfflinePack(baseDir string) {
	_ = os.Remove(filepath.Join(baseDir, "offline", "eng.traineddata"))
	_ = os.Remove(filepath.Join(baseDir, "offline", "dict_envi.json"))
	offlineDictMu.Lock()
	extPhrases = map[string]string{}
	extWords = map[string]string{}
	offlineDictMu.Unlock()
}

func normalizePhraseKey(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsSpace(r) || r == '\'' {
			b.WriteRune(r)
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func parseCustomGlossaryMap(glossary string) map[string]string {
	res := make(map[string]string)
	replacer := strings.NewReplacer(",", "\n", ";", "\n", "\r", "")
	for _, entry := range strings.Split(replacer.Replace(glossary), "\n") {
		idx := strings.Index(entry, "=")
		if idx <= 0 || idx >= len(entry)-1 {
			continue
		}
		k := strings.ToLower(strings.TrimSpace(entry[:idx]))
		v := strings.TrimSpace(entry[idx+1:])
		if k != "" && v != "" {
			res[k] = v
		}
	}
	return res
}

func lookupPhrase(norm string, customMap map[string]string) (string, bool) {
	if v, ok := customMap[norm]; ok {
		return v, true
	}
	offlineDictMu.RLock()
	v, ok := extPhrases[norm]
	offlineDictMu.RUnlock()
	if ok {
		return v, true
	}
	v, ok = fallbackPhrasesEnVi[norm]
	return v, ok
}

func lookupWordWithStemming(low string, customMap map[string]string) (string, bool) {
	if v, ok := customMap[low]; ok {
		return v, true
	}
	offlineDictMu.RLock()
	defer offlineDictMu.RUnlock()

	find := func(k string) (string, bool) {
		if v, ok := extWords[k]; ok {
			return v, true
		}
		if v, ok := fallbackWordsEnVi[k]; ok {
			return v, true
		}
		return "", false
	}

	if v, ok := find(low); ok {
		return v, true
	}
	if len(low) > 4 && strings.HasSuffix(low, "ing") {
		base := low[:len(low)-3]
		if v, ok := find(base); ok {
			return "đang " + v, true
		}
		if v, ok := find(base + "e"); ok {
			return "đang " + v, true
		}
	}
	if len(low) > 3 && strings.HasSuffix(low, "ed") {
		base := low[:len(low)-2]
		if v, ok := find(base); ok {
			return "đã " + v, true
		}
		if v, ok := find(low[:len(low)-1]); ok {
			return "đã " + v, true
		}
	}
	if len(low) > 3 && strings.HasSuffix(low, "es") {
		if v, ok := find(low[:len(low)-2]); ok {
			return v, true
		}
	}
	if len(low) > 2 && strings.HasSuffix(low, "s") && !strings.HasSuffix(low, "ss") {
		if v, ok := find(low[:len(low)-1]); ok {
			return v, true
		}
	}
	return "", false
}

func stripTokenPunct(w string) (string, string, string, []rune) {
	runes := []rune(w)
	start := 0
	end := len(runes)
	for start < end && strings.ContainsRune("\"'([<“‘", runes[start]) {
		start++
	}
	for end > start && strings.ContainsRune("\"'.,!?;:)]>”’", runes[end-1]) {
		end--
	}
	coreRunes := runes[start:end]
	return string(runes[:start]), string(coreRunes), string(runes[end:]), coreRunes
}

func translateOfflineEnVi(src string, customGlossary string) string {
	clean := strings.TrimSpace(src)
	if clean == "" {
		return ""
	}

	// Bảo toàn tên người nói ở đầu câu (vd "Cloud: ...")
	speakerPrefix := ""
	body := clean
	if colonIdx := strings.Index(clean, ":"); colonIdx > 0 && colonIdx <= 18 {
		cand := strings.TrimSpace(clean[:colonIdx])
		if len(strings.Fields(cand)) <= 2 {
			speakerPrefix = cand + ": "
			body = strings.TrimSpace(clean[colonIdx+1:])
		}
	}

	customMap := parseCustomGlossaryMap(customGlossary)
	fullNorm := normalizePhraseKey(body)
	if v, ok := lookupPhrase(fullNorm, customMap); ok {
		return speakerPrefix + v
	}

	// Khớp cụm dài nhất trước (4-gram -> 3-gram -> 2-gram -> 1-gram + stemming)
	rawWords := strings.Fields(body)
	n := len(rawWords)
	out := make([]string, 0, n)

	for i := 0; i < n; {
		matched := false
		maxSpan := 4
		if n-i < maxSpan {
			maxSpan = n - i
		}
		for span := maxSpan; span >= 2; span-- {
			var parts []string
			leadFirst := ""
			trailLast := ""
			for k := 0; k < span; k++ {
				l, c, t, _ := stripTokenPunct(rawWords[i+k])
				if k == 0 {
					leadFirst = l
				}
				if k == span-1 {
					trailLast = t
				}
				parts = append(parts, strings.ToLower(c))
			}
			candKey := normalizePhraseKey(strings.Join(parts, " "))
			if v, ok := lookupPhrase(candKey, customMap); ok {
				out = append(out, leadFirst+v+trailLast)
				i += span
				matched = true
				break
			}
		}
		if matched {
			continue
		}

		lead, core, trail, coreRunes := stripTokenPunct(rawWords[i])
		low := strings.ToLower(core)
		if i > 0 && len(coreRunes) > 1 && unicode.IsUpper(coreRunes[0]) && !unicode.IsUpper(coreRunes[1]) {
			// Giữ nguyên tên riêng viết hoa ở giữa câu
			out = append(out, rawWords[i])
		} else if v, ok := lookupWordWithStemming(low, customMap); ok {
			out = append(out, lead+v+trail)
		} else {
			out = append(out, rawWords[i])
		}
		i++
	}
	return speakerPrefix + strings.Join(out, " ")
}

func runLocalTesseractOCR(baseDir string, pngBytes []byte) (string, bool) {
	tessBin := ""
	localBin := filepath.Join(baseDir, "offline", "tesseract")
	if info, err := os.Stat(localBin); err == nil && !info.IsDir() {
		tessBin = localBin
	} else if p, err := exec.LookPath("tesseract"); err == nil {
		tessBin = p
	}
	if tessBin == "" {
		return "", false
	}

	tessDataDir := filepath.Join(baseDir, "offline")
	args := []string{"stdin", "stdout", "-l", "eng", "--psm", "6"}
	if _, err := os.Stat(filepath.Join(tessDataDir, "eng.traineddata")); err == nil {
		args = append(args, "--tessdata-dir", tessDataDir)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, tessBin, args...)
	cmd.Stdin = bytes.NewReader(pngBytes)
	var outBuf bytes.Buffer
	cmd.Stdout = &outBuf
	if err := cmd.Run(); err != nil {
		return "", false
	}
	txt := strings.Join(strings.Fields(outBuf.String()), " ")
	return strings.TrimSpace(txt), true
}
