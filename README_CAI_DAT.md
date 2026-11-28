# GameScreenTranslator — Bản PortMaster (Trimui Smart Pro S • Stock OS)

Gói PortMaster độc lập viết bằng **Go tĩnh ARM64 (`aarch64`)** siêu nhẹ (<15MB RAM, không phụ thuộc thư viện OS), kết hợp **RetroArch AI Service** + **Gemini Vision** và tích hợp sẵn **Web Dashboard trên điện thoại** (`http://<IP-Trimui>:8765`).

## Bước 1: Build file ARM64 tự động qua GitHub Actions (20 giây)
1. Tạo 1 repo GitHub mới (ví dụ `GameScreenTranslator-PortMaster`) và push toàn bộ thư mục này lên nhánh `main`.
2. Vào tab **Actions → Build PortMaster Package (Trimui Smart Pro S) → Run workflow** (tag `pm-v1.0`).
3. Tải file **`GameScreenTranslator-PortMaster-pm-v1.0.zip`** trong mục **Releases**.

## Bước 2: Cài lên thẻ nhớ Trimui Smart Pro S (Stock OS)
1. Giải nén file `GameScreenTranslator-PortMaster-pm-v1.0.zip` trực tiếp vào thư mục **`Data/ports/`** trên thẻ nhớ (để có `Data/ports/GameScreenTranslator.sh` và thư mục `Data/ports/gametranslator/`).
2. *(Tùy chọn 1 chạm)*: Copy luôn file **`GameScreenTranslator_Backup_*.json`** xuất từ bản Android vào `Data/ports/gametranslator/` — app sẽ tự nạp API Key, văn phong và từ điển riêng ngay khi khởi động!

## Bước 3: Chạy & dịch game trên Trimui Smart Pro S
1. Mở **Apps → PortMaster → GameScreenTranslator**.
2. Chọn **1. Bật dịch nền (Start)** và **2. Tự động cấu hình RetroArch AI Service**.
3. Nếu chưa copy Backup JSON, mở trình duyệt trên điện thoại (cùng Wi-Fi) vào địa chỉ **`http://<IP-Trimui>:8765`** để dán Gemini API Key.
4. Thoát về Stock OS, mở bất kỳ game RetroArch nào và bấm phím tắt **AI Service** (cài 1 lần trong *RetroArch → Settings → Input → Hotkeys → AI Service*, gợi ý nút `R3` hoặc `Select + R2`) để dịch và hiện phụ đề tiếng Việt viền đen ngay trên màn hình game!
