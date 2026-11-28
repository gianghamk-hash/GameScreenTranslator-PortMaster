package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

var exactGamePhrasesEnVi = map[string]string{
	"new game": "Chơi mới", "continue": "Tiếp tục", "load game": "Tải game", "save game": "Lưu game",
	"options": "Tùy chọn", "settings": "Cài đặt", "exit": "Thoát", "quit": "Thoát", "pause": "Tạm dừng",
	"resume": "Tiếp tục", "start": "Bắt đầu", "press start": "Nhấn Start", "press any button": "Nhấn nút bất kỳ",
	"game over": "Trò chơi kết thúc", "you died": "Bạn đã tử trận", "victory": "Chiến thắng!",
	"defeat": "Thất bại", "level up": "Lên cấp!", "mission complete": "Hoàn thành nhiệm vụ",
	"mission failed": "Nhiệm vụ thất bại", "quest complete": "Hoàn thành nhiệm vụ",
	"new quest": "Nhiệm vụ mới", "item": "Vật phẩm", "items": "Vật phẩm", "equipment": "Trang bị",
	"equip": "Trang bị", "unequip": "Tháo trang bị", "inventory": "Túi đồ", "status": "Trạng thái",
	"skills": "Kỹ năng", "magic": "Phép thuật", "party": "Đội hình", "map": "Bản đồ", "shop": "Cửa hàng",
	"buy": "Mua", "sell": "Bán", "talk": "Nói chuyện", "examine": "Kiểm tra", "open": "Mở",
	"close": "Đóng", "use": "Sử dụng", "drop": "Vứt bỏ", "yes": "Có", "no": "Không", "ok": "Đồng ý",
	"cancel": "Hủy", "confirm": "Xác nhận", "back": "Quay lại", "next": "Tiếp theo", "attack": "Tấn công",
	"defend": "Phòng thủ", "guard": "Phòng thủ", "run": "Chạy trốn", "escape": "Trốn thoát",
	"heal": "Hồi máu", "revive": "Hồi sinh", "poison": "Trúng độc", "burn": "Bỏng", "freeze": "Đóng băng",
	"stun": "Choáng", "sleep": "Ngủ", "paralyze": "Tê liệt", "blind": "Mù", "silence": "Câm lặng",
	"critical hit": "Đòn chí mạng!", "miss": "Trượt!", "blocked": "Đã đỡ đòn!",
	"not enough mp": "Không đủ MP!", "not enough gold": "Không đủ vàng!", "out of ammo": "Hết đạn!",
	"locked": "Đã bị khóa.", "it is locked": "Nó đã bị khóa.", "nothing here": "Không có gì ở đây.",
	"saving": "Đang lưu...", "loading": "Đang tải...", "are you sure": "Bạn có chắc chắn không?",
	"do you want to save": "Bạn có muốn lưu game không?", "thank you": "Cảm ơn!",
	"watch out": "Coi chừng!", "be careful": "Hãy cẩn thận!", "wait": "Chờ đã!", "stop": "Dừng lại!",
	"hurry up": "Nhanh lên!", "follow me": "Đi theo tôi!", "let us go": "Đi thôi!", "lets go": "Đi thôi!",
	"what happened": "Chuyện gì đã xảy ra?", "who are you": "Ngươi là ai?", "where am i": "Ta đang ở đâu đây?",
	"help me": "Cứu tôi với!", "i see": "Ra là vậy.", "no way": "Không đời nào!",
	"impossible": "Không thể nào!", "sorry": "Xin lỗi.", "excuse me": "Xin lỗi cho hỏi.",
	"good luck": "Chúc may mắn!", "welcome": "Chào mừng!", "goodbye": "Tạm biệt!",
}

var coreWordEnVi = map[string]string{
	"i": "tôi", "you": "bạn", "he": "hắn", "she": "cô ấy", "we": "chúng ta", "they": "họ", "it": "nó",
	"my": "của tôi", "your": "của bạn", "our": "của chúng ta", "this": "này", "that": "đó",
	"here": "ở đây", "there": "ở đó", "now": "ngay bây giờ", "tonight": "đêm nay", "today": "hôm nay",
	"must": "phải", "have": "có", "need": "cần", "want": "muốn", "can": "có thể", "will": "sẽ",
	"not": "không", "no": "không", "yes": "có", "and": "và", "or": "hoặc", "but": "nhưng",
	"before": "trước khi", "after": "sau khi", "from": "từ", "to": "đến", "in": "trong", "on": "trên",
	"go": "đi", "leave": "rời khỏi", "find": "tìm", "get": "nhận", "take": "lấy", "give": "đưa",
	"fight": "chiến đấu", "kill": "tiêu diệt", "save": "cứu", "protect": "bảo vệ", "open": "mở",
	"close": "đóng", "enter": "vào", "escape": "thoát khỏi", "stop": "dừng", "wait": "chờ",
	"king": "nhà vua", "queen": "nữ hoàng", "hero": "anh hùng", "enemy": "kẻ địch", "boss": "trùm",
	"monster": "quái vật", "dragon": "rồng", "sword": "kiếm", "shield": "khiên", "armor": "giáp",
	"potion": "bình máu", "key": "chìa khóa", "door": "cánh cửa", "gate": "cổng", "castle": "lâu đài",
	"village": "ngôi làng", "town": "thị trấn", "forest": "khu rừng", "cave": "hang động",
	"world": "thế giới", "power": "sức mạnh", "magic": "phép thuật", "gold": "vàng", "money": "tiền",
	"health": "máu", "damage": "sát thương", "defense": "phòng thủ", "speed": "tốc độ", "level": "cấp độ",
	"quest": "nhiệm vụ", "secret": "bí mật", "treasure": "kho báu", "chest": "rương", "weapon": "vũ khí",
	"dark": "bóng tối", "light": "ánh sáng", "fire": "lửa", "ice": "băng", "thunder": "sấm sét",
	"water": "nước", "wind": "gió", "earth": "đất", "dead": "đã chết", "alive": "còn sống",
	"danger": "nguy hiểm", "safe": "an toàn", "strong": "mạnh", "weak": "yếu", "new": "mới", "old": "cũ",
	"found": "tìm thấy", "obtained": "nhận được", "received": "nhận được", "unlocked": "đã mở khóa",
}

func normalizePhraseKey(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsSpace(r) {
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
	norm := normalizePhraseKey(body)
	if v, ok := customMap[norm]; ok {
		return speakerPrefix + v
	}
	if v, ok := exactGamePhrasesEnVi[norm]; ok {
		return speakerPrefix + v
	}

	// Dịch từng từ kết hợp từ điển tùy chỉnh (giữ nguyên tên riêng viết hoa ở giữa câu)
	words := strings.Fields(body)
	out := make([]string, 0, len(words))
	for i, w := range words {
		runes := []rune(w)
		start := 0
		end := len(runes)
		for start < end && strings.ContainsRune("\"'([<“‘", runes[start]) {
			start++
		}
		for end > start && strings.ContainsRune("\"'.,!?;:)]>”’", runes[end-1]) {
			end--
		}
		lead := string(runes[:start])
		coreRunes := runes[start:end]
		trail := string(runes[end:])
		core := string(coreRunes)
		low := strings.ToLower(core)
		if v, ok := customMap[low]; ok {
			out = append(out, lead+v+trail)
		} else if i > 0 && len(coreRunes) > 1 && unicode.IsUpper(coreRunes[0]) && !unicode.IsUpper(coreRunes[1]) {
			// Giữ nguyên tên riêng (vd: Midgar, Shinra, Cloud)
			out = append(out, w)
		} else if v, ok := coreWordEnVi[low]; ok {
			out = append(out, lead+v+trail)
		} else {
			out = append(out, w)
		}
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
