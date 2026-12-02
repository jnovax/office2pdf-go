# office2pdf

API chuyển DOCX sang PDF bằng engine viết bằng Go. API, parser, dàn trang và bộ render chạy trong một tiến trình; không cần LibreOffice, Rust, trình duyệt hay dịch vụ bên ngoài. Font Liberation và Noto Color Emoji được nhúng trong binary; giấy phép tương ứng tại [fonts/LICENSE](fonts/LICENSE) và [fonts/emoji/LICENSE](fonts/emoji/LICENSE).

```sh
go run .
curl -F 'file=@examples/mau-bien-ban-thoa-thuan.docx' http://localhost:3000/convert -o agreement.pdf
```

Hoặc chạy container: `docker build -t office2pdf .` và `docker run --rm -p 3000:3000 office2pdf`.

- `GET /health`: trạng thái và định dạng đang hỗ trợ.
- `GET /`: form upload.
- `POST /convert`: multipart field `file`, trả PDF. Chỉ nhận `.docx`.
- Query `paper=a4|letter|legal`, `landscape=true|false` để đổi khổ và hướng giấy. PDF/A chưa hỗ trợ và bị từ chối.
- `PORT` mặc định 3000; `MAX_UPLOAD_MIB` mặc định 10 MiB cho toàn bộ request. Tối đa bốn tác vụ đồng thời.

Engine hỗ trợ văn bản Unicode trong BMP, emoji phổ biến, tô màu chữ, gạch ngang, chỉ số trên/dưới, chữ hoa và small caps, style chữ và khoảng cách đoạn, danh sách đánh số/bullet, tab stop trái, ngắt trang, bảng lưới, nền ô màu RGB, chiều cao hàng, ô gộp ngang/dọc cơ bản và hàng bảng trải nhiều trang, header/footer, trường PAGE/NUMPAGES, một số ngắt section, hyperlink, footnote/endnote cơ bản và ảnh PNG/JPEG nhúng trong dòng. Các font Times New Roman, Arial, Courier New được thay bằng Liberation tương ứng; font khác có thể bị thay thế. Đây là engine đang phát triển, chưa tái hiện đầy đủ mọi tính năng Word: chẳng hạn ảnh nổi, biểu đồ, trường động khác PAGE/NUMPAGES, section phức tạp và nhiều định dạng bảng. Footnote có thể chia giữa các dòng và bên trong hàng bảng tại vị trí không cắt qua nội dung ô; có đọc kiểu số, số bắt đầu và cách đánh số lại theo trang hoặc section từ cấu hình tài liệu hoặc section; chuyển chú thích sang trang có chiều rộng vùng chữ khác hiện trả lỗi. Một hàng không có điểm ngắt phù hợp hoặc ô chứa ngắt trang tường minh sẽ trả lỗi. Endnote được đặt ở cuối tài liệu; các tùy chọn đặt cuối section và đánh số lại theo section chưa hỗ trợ. Emoji được kết xuất bằng glyph ảnh của Noto Color Emoji và kèm ActualText để công cụ đọc PDF có thể trích xuất ký tự; cách ngắt dòng khi sao chép phụ thuộc công cụ đọc. Các ký tự ngoài BMP chưa có glyph phù hợp vẫn trả lỗi 422. Cần đối chiếu PDF với bản gốc trước khi dùng tài liệu phức tạp. XLSX/PPTX sẽ xử lý ở giai đoạn sau.

## Kiểm thử

```sh
go test -race ./...
# Với server đang chạy; cần Python 3, curl và Poppler
python3 tests/agreement_http.py http://localhost:3000
python3 tests/feature_http.py http://localhost:3000
```

Kiểm thử tài liệu `mau-bien-ban-thoa-thuan.docx` kiểm tra hai trang, tọa độ một số dòng chữ, bảng phí, header, chữ ký và đường chấm theo bản đối chiếu. Tài liệu thử nhiều tính năng được kiểm tra số trang, hướng trang, header/footer, footnote và nội dung emoji. Các kiểm thử này không đảm bảo mọi chi tiết của mọi DOCX giống bản gốc.
