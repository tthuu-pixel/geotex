# GeoTex

Chương trình soạn và chạy LaTeX gọn nhẹ trên Windows, dành cho giáo viên Toán. Có sẵn bộ LaTeX bên trong nên không cần cài TeX Live hay MiKTeX. Cài xong chiếm khoảng 135 MB.

## Cài đặt

1. Vào [Releases](https://github.com/tthuu-pixel/geotex/releases/latest), tải `GeoTex-Setup-<phiên bản>.exe` (khoảng 65 MB) rồi chạy. Không cần quyền quản trị.
2. Windows có thể báo "Windows protected your PC" vì bộ cài chưa có chữ ký số. Bấm *More info*, rồi *Run anyway*.
3. Để nguyên chỗ cài `C:\GeoTex`. Đường dẫn cài không được có dấu tiếng Việt; thư mục chứa bài soạn thì có dấu được.

Máy cần Windows 10 hoặc 11 bản 64 bit, có Microsoft Edge WebView2 (Windows 11 có sẵn).

## Cập nhật

Khi có bản mới, góc dưới bên phải hiện nút *Update*. Bấm vào để tải, xong GeoTex tự đóng và mở lại. Kiểm tra bằng tay ở *Help > Check for Updates*. Phần lớn bản cập nhật chỉ tải chương trình, khoảng 10 MB; khi đổi bộ LaTeX thì tải cả bộ cài.

## Phím hay dùng

| Phím | Tác dụng |
|---|---|
| F5 | Dựng và xem PDF. Tài liệu dài thì chỉ dựng lại file vừa sửa, bản đủ chạy tiếp ở nền |
| F6 | Như F5 |
| Shift+F6 | Chỉ dựng file đang soạn |
| F7 | Đến đúng chỗ đang soạn trong PDF |
| Bấm chuột phải trong PDF | Go to Source: về đúng dòng trong bài (bấm đúp cũng được) |
| Tab hoặc Enter | Nhận lệnh đang gợi ý |
| Alt+P | Xem thử đoạn đang chọn |
| Ctrl+Shift+Down | Đến lỗi kế tiếp |

## Thiếu gói

Bộ LaTeX đi kèm chỉ có pdfLaTeX và các gói hay dùng. Main cần gói khác thì GeoTex tự chép từ TeX Live hoặc MiKTeX nếu máy đang cài. Không có thì chép file `.sty` vào thư mục gói thêm (*Options > Configure GeoTex > Open Folder*).

## Phát hành bản mới

1. Tăng số trong `phien-ban.txt`.
2. Thêm mục `## <số>` vào `NHAT-KY.md`.
3. Đẩy lên `main`. GitHub Actions đóng gói, chạy thử trên Windows rồi đăng lên Releases.

Đẩy lên mà không tăng số thì chỉ đóng gói thử. Đóng gói trên máy Linux: `npm ci && dong-goi/dong-goi.sh`.

Giấy phép của bộ LaTeX và các thư viện: xem `dong-goi/GIAY-PHEP.txt`. Bố cục và màu theo TeXstudio, nhưng đây là chương trình riêng, không phải bản của nhóm TeXstudio.
