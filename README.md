# GameScreenTranslator — PortMaster Edition (Trimui Stock OS)

Công cụ Việt hóa phụ đề game retro theo thời gian thực (**Anh → Việt**, chế độ **Hybrid AI + Offline**) dành riêng cho các máy chơi game cầm tay chạy **Trimui Stock OS** thông qua **PortMaster** và **RetroArch AI Service**.

- **Nhẹ tuyệt đối**: File nhị phân Go tĩnh ARM64 (`CGO_ENABLED=0`, `aarch64`), không phụ thuộc thư viện hệ thống hay Python, tiêu thụ `< 20MB RAM` và `0% CPU` lúc chờ.
- **0% nháy, 0% tụt FPS**: Để chính RetroArch chụp khung hình và phủ ảnh phụ đề PNG viền đen sắc nét trực tiếp lên game.
- **Không cần gõ tay trên máy cầm tay**: Tích hợp sẵn **Web Dashboard** (`http://<IP-Trimui>:8765`) mở trên điện thoại và hỗ trợ **tự động nạp file Backup JSON** từ bản Android.

---

## Thiết bị hỗ trợ (Stock OS)

Mỗi bản Release tự động xuất đồng thời **2 gói ZIP** tối ưu sẵn theo tỷ lệ màn hình và nút bấm:

| Thiết bị | Gói tải về | Tỷ lệ màn hình | Cỡ chữ mặc định | Phím tắt gợi ý |
|---|---|---|---|---|
| **Trimui Smart Pro S** | `GameScreenTranslator-TrimuiSmartProS-*.zip` | 16:9 (`1280×720`) | `fontScale: 100%` | `R3` hoặc `Select + R2` |
| **Trimui Brick / Brick Pro** | `GameScreenTranslator-TrimuiBrickPro-*.zip` | 4:3 (`1024×768`) | `fontScale: 90%` | `Select + R2` |

---

## Tính năng nổi bật

- **Chế độ Hybrid Anh → Việt (Mặc định)**:
  1. **Persistent Disk Cache (`cache_envi.json`, 0ms Offline)**: Tự lưu tối đa 600 câu đã dịch bằng AI xuống thẻ nhớ — gặp lại menu hoặc hội thoại cũ sẽ hiển thị ngay lập tức không cần mạng.
  2. **Gemini Vision (`gemini-3.5-flash-lite`)**: Gửi ảnh JPEG nén nhẹ (~25–35KB/lần) để vừa đọc chữ pixel vừa dịch mượt theo ngữ cảnh game.
  3. **Dự phòng Offline (`dict_envi.json` + `offline_envi.go`)**: Bộ từ điển mở rộng 921 cụm & từ lõi RPG/Menu, thuật toán khớp cụm dài nhất (`4-gram → 1-gram`), tách hậu tố tiếng Anh (`-ing`, `-ed`, `-s`/`-es`), giữ nguyên tên riêng và hỗ trợ từ điển tùy chỉnh `A=B`.
- **Không giới hạn API Key**: Dán nhiều Gemini API Key (mỗi dòng 1 Key) để tự xoay vòng và cho Key chạm `429` nghỉ riêng 35 giây.
- **Phụ đề chuẩn rạp phim (Cinema Outline)**: Font tiếng Việt đầy đủ dấu (`DejaVuSans-Bold.ttf`) vẽ viền đen dày sắc nét, tự ngắt dòng kể cả từ dài không khoảng trắng và tự co cỡ chữ trên màn hình retro độ phân giải nhỏ (`144p`–`768p`).
- **Tự động cấu hình Stock OS**: Tự tìm & sao lưu `retroarch.cfg.bak`, bật sẵn RetroArch AI Service và tự xử lý thẻ nhớ FAT32/exFAT có cờ `noexec`.
- **Quản lý gói Offline ngay trên Web UI**: Tải hoặc xóa gói từ điển + dữ liệu OCR `eng.traineddata` (~4MB) chỉ bằng 1 chạm từ trình duyệt điện thoại.

---

## Cơ chế hoạt động

1. Mở **PortMaster → GameScreenTranslator** để khởi chạy dịch vụ nền `gametranslator-bridge` trên cổng `8765`.
2. Khi đang chơi game RetroArch, bấm phím tắt **AI Service** → RetroArch tạm dừng game, chụp khung hình hiện tại và gửi về `http://127.0.0.1:8765`.
3. `gametranslator-bridge` kiểm tra **Cache đĩa** → nếu chưa có sẽ gọi **Gemini Vision** (hoặc tự rơi xuống lớp **Offline** khi mất mạng/429).
4. Bản dịch tiếng Việt được vẽ lên ảnh PNG trong suốt với viền đen rồi trả về để RetroArch hiển thị trực tiếp lên màn hình game. Bấm nút bất kỳ để tiếp tục chơi.

---

## Hướng dẫn cài đặt (3 bước)

### Bước 1: Tải gói đúng với máy của bạn
Vào mục **Releases** bên phải repo và tải file ZIP tương ứng (`TrimuiSmartProS` hoặc `TrimuiBrickPro`).

### Bước 2: Chép vào thẻ nhớ Stock OS
Giải nén file ZIP trực tiếp vào thư mục **`Data/ports/`** trên thẻ nhớ sao cho cấu trúc như sau:

```text
/mnt/SDCARD/Data/ports/
├── GameScreenTranslator.sh
└── gametranslator/
    ├── gametranslator-bridge
    ├── config.json
    ├── font.ttf
    ├── controls.gptk
    ├── port.json
    └── offline/
        ├── dict_envi.json
        └── eng.traineddata

**Bước 3: Bật dịch nền & nạp API Key
Trên máy Trimui, mở Apps → PortMaster → GameScreenTranslator để bật dịch nền (lần đầu mở sẽ tự cấu hình retroarch.cfg).

Nạp Gemini API Key bằng 1 trong 2 cách:

Cách nhanh nhất (đồng bộ từ Android): Xuất file GameScreenTranslator_Backup_*.json trên bản Android rồi chép vào Data/ports/gametranslator/ — máy tự động đọc Key, văn phong và từ điển riêng.

Qua trình duyệt điện thoại (cùng Wi-Fi): Mở http://<IP-Trimui>:8765 trên điện thoại → dán 1 hoặc nhiều Gemini API Key → bấm Lưu cấu hình.

Gán phím bấm 1 lần duy nhất trong RetroArch:

Vào RetroArch → Settings → Input → Hotkeys → AI Service → chọn phím thuận tay (R3 hoặc Select + R2).

Vào Main Menu → Configuration File → Save Current Configuration.**
