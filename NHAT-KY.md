# Nhật ký thay đổi

## 1.0.8

- Menu Đáp án chỉ hiện các lệnh ẩn hiện lời giải mà bài đang mở có khai báo, đúng tên của từng bộ main.
- Gõ sai tên lệnh thì thông báo lỗi nêu luôn lệnh gần giống có trong bài.

## 1.0.7

- Sửa lỗi lượt dựng đầu mất đầu trang, chân trang và logo mờ.
- Sửa lỗi bản xem nhanh ngắt trang khác bản đủ ở chỗ có hình nặng (ví dụ "Lời giải" nằm cuối trang, hình sang trang sau).
- Bài ngắn được chạy đủ lượt luôn, không cần chờ lượt nền.

## 1.0.6

- Mở file chính trên Google Drive hay ổ mạng: danh sách bên trái hiện ngay, các mục con hiện thêm khi đọc xong.

## 1.0.5

- Giữ Ctrl và rê chuột vào `\input{...}` thì tên file đổi màu, có gạch dưới; bấm vào là mở file đó.

## 1.0.4

- Biểu tượng mới: chữ TeX, chữ E vàng, chữ X hai nét đan nhau.

## 1.0.3

- Đóng hết file thì cột Structure, khung PDF và khung thông báo cũng trống theo.
- Biểu tượng mới, cùng kiểu và cùng màu với GeoInk, GeoLab.

## 1.0.2

- Dựng nhanh hơn nhiều với tài liệu dài: F5 chỉ dựng lại file `\input` vừa sửa rồi ghép vào PDF đang xem, bản đủ chạy tiếp ở nền. Tài liệu Toán 7 dài 116 trang: từ khoảng 50 giây mỗi lượt còn khoảng 2 giây (lần dựng đầu tiên vẫn phải chạy cả bài).
- Hình TikZ nặng đã vẽ một lần thì lần xem nhanh sau lấy lại, không vẽ từ đầu.
- Nút tách khung PDF ra cửa sổ riêng, đặt được sang màn hình thứ hai.
- Bấm chuột phải trong PDF có Go to Source, dẫn về đúng dòng trong bài.
- Gợi ý lệnh ngay từ chữ đầu sau dấu `\`, có cả lệnh và môi trường khai báo trong bài, tên file cho `\input` và `\includegraphics`. Gõ nhầm `/` thay `\` vẫn gợi ý.
- Hàng nút mới trên thanh công cụ: ex, bt, vd, dạng, lí thuyết, lưu ý, danh sách, chia cột, phương án, lời giải, ẩn hiện đáp án, TikZ, bảng, công thức.

## 1.0.1

- Bản đầu tiên phát hành trên GitHub.
- Bộ LaTeX đi kèm, không cần cài TeX Live hay MiKTeX.
- Giao diện tối theo bố cục TeXstudio, xem PDF ngay bên cạnh, nhảy qua lại giữa bài và PDF.
- Chỉ dựng file đang soạn (Shift+F6), xem thử đoạn đang chọn (Alt+P).
- Tự báo khi có bản mới.
