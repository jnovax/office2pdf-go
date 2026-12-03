# Trạng thái office2pdf — 02/12/2026

## Mục tiêu và phạm vi

Xây dựng `office2pdf` bằng Go, ưu tiên chuyển DOCX sang PDF và giữ bố cục/định dạng của `examples/mau-bien-ban-thoa-thuan.docx`. Tham khảo `../pdf-converter` và API cũ `../office2pdf-api`. Engine Go phải độc lập với LibreOffice và engine/API Rust khi chạy. XLSX/PPTX để giai đoạn sau. Không tuyên bố hỗ trợ đầy đủ mọi tính năng Word khi chưa kiểm chứng.

## Cấu trúc và cách chạy

- `main.go`: HTTP API (`GET /health`, `GET /`, `POST /convert`), cấu hình `PORT`, `MAX_UPLOAD_MIB`; query `paper`, `landscape`. Chỉ nhận DOCX.
- `docx.go`: đọc ZIP/XML, đoạn văn, bảng, style, section, header/footer, ảnh và quan hệ của tài liệu.
- `render.go`: dàn trang và tạo PDF bằng `github.com/go-pdf/fpdf`; font nhúng trong `fonts/`.
- `numbering.go`: danh sách có đánh số/bullet; `emoji.go`: emoji màu, `ActualText`.
- `tests/agreement_http.py`: kiểm tra bố cục tài liệu mẫu; `tests/feature_http.py`: kiểm tra tài liệu nhiều tính năng trong `tests/fixtures/`.
- `Dockerfile`: build Go, chạy từ image `scratch`; không chứa LibreOffice hoặc Rust.

```sh
go test -count=1 ./...
go test -race ./...
go vet ./...
go run .
# Khi server chạy; cần Python 3, curl, Poppler (pdftotext, pdfinfo)
python3 tests/agreement_http.py http://localhost:3000
python3 tests/feature_http.py http://localhost:3000
```

Có thể dùng Podman thay Docker. Trước đó Poppler được chạy bằng container `office2pdf-pdfcheck` thông qua wrapper tại `/tmp/office2pdf-testbin`; các file `/tmp` và image cục bộ không phải thành phần của dự án.

## Kết quả đã kiểm tra

- Ngày 02/12/2026, `go test -count=1 ./...` chạy thành công trên trạng thái mã lúc ghi file này.
- Trước các thay đổi gần nhất về ảnh neo và bảng, `go test -race ./...`, `go vet ./...`, build container, và cả hai kiểm thử HTTP đều đạt. Sau khi thêm ảnh neo và bảng lồng, hai kiểm thử HTTP đã đạt lại. Sau thay đổi gộp ô dọc, ngày 02/12/2026 đã chạy lại `go test -race -count=1 ./...`, `go vet ./...`, build container và hai kiểm thử HTTP trên server Go thành công. Sau sửa lỗi ngắt chuỗi dài, đã build lại container `scratch` và chạy thành công cả hai kiểm thử HTTP trong container.
- Tài liệu mẫu được đối chiếu qua Poppler: hai trang, bảng phí và chữ ký đúng trang, header, tọa độ bốn dòng chấm và một số mốc chữ trong sai số kiểm thử. `examples/mau-bien-ban-thoa-thuan.pdf` được tạo trước các thay đổi gần nhất; nên tạo lại sau khi xác minh.
- Tài liệu nhiều tính năng từng chuyển được 15 trang, trang 14 ngang; header/footer và emoji có thể trích xuất. Đây là kiểm tra một số mốc, không chứng minh toàn bộ bố cục khớp.

## Tình trạng hiện tại

Đã có đọc/render cơ bản văn bản, định dạng chữ, bảng, bullet/numbering, section, ngắt trang, ảnh inline PNG/JPEG, hyperlink, header/footer, emoji. Gần đây đã thêm ảnh neo `wrapNone`, bảng lồng, khởi đầu hỗ trợ ô gộp dọc (`vMerge`) và xuống dòng chuỗi dài theo cụm Unicode. Các tính năng này vẫn cần kiểm thử sâu hơn bằng tài liệu thực và so sánh trực quan, đặc biệt khi gộp dọc qua trang, căn giữa/dưới, kết hợp bảng lồng, kích thước dòng, và ảnh neo nằm sau/trước chữ. Các kiểu ảnh bao chữ chưa được triển khai đầy đủ.

Hiện chưa hỗ trợ đầy đủ Word: ảnh nổi và bao chữ phức tạp, biểu đồ, chú thích, trường động khác PAGE/NUMPAGES, các kiểu đường viền và bảng, section phức tạp, font và ngôn ngữ ngoài phạm vi font nhúng. Ký tự ngoài BMP không có glyph emoji phù hợp trả lỗi 422. PDF/A chưa hỗ trợ. Xem thêm `README.md` (mô tả ảnh nổi tại đó chưa được cập nhật theo phần `wrapNone` vừa thêm).

Dự án `/home/lamnh/projects/office2pdf` là Git repository; thư mục làm việc có thay đổi chưa commit. Không tự xóa hoặc ghi đè các thay đổi hiện có khi tiếp tục.

## Cập nhật tiếp theo — 02/12/2026

- Bổ sung kế thừa thuộc tính đoạn qua chuỗi style `basedOn`, gồm căn lề, thụt dòng, khoảng cách, tab stop và ngắt trang; thuộc tính trực tiếp được ưu tiên.
- Có kiểm thử ô gộp dọc căn giữa qua nhiều trang, kiểm tra từng dòng xuất hiện một lần. Các kiểu gộp phức tạp vẫn cần đối chiếu thêm.
- Sau thay đổi này đã chạy thành công `go test -race -count=1 ./...`, `go vet ./...`, build container và cả hai kiểm thử HTTP trên container. PDF mẫu đã được tạo lại.

## Cập nhật bảng — 02/12/2026

- Đã đọc và tô nền ô (`w:shd`), bao gồm phần tiếp nối của ô gộp dọc; hỗ trợ nền màu RGB trực tiếp, chưa giải quyết toàn bộ theme/pattern Word.
- Đã đọc chiều cao hàng tối thiểu/cố định (`w:trHeight`); hàng cố định dùng clipping cho nội dung. Cần kiểm tra thêm trường hợp ô gộp và ảnh neo kết hợp chiều cao cố định.
- Đã chạy `go test -race -count=1 ./...`, `go vet ./...`, build container và hai kiểm thử HTTP trong container thành công; PDF mẫu được tạo lại.

## Cập nhật đường viền bảng — 02/12/2026

- Phân biệt cạnh ngoài và đường kẻ trong (`tblBorders`), đọc độ dày và màu RGB; thuộc tính không khai báo không tự bật nếu không có style TableGrid. Ô gộp dọc không vẽ cạnh trong vùng gộp.
- Hiện các kiểu đường kẻ phức tạp (nét đứt, nét kép), độ ưu tiên/xung đột viền ở cấp ô và theme vẫn chưa được tái hiện đầy đủ.
- Kiểm thử race, vet, build container và hai kiểm thử HTTP trong container đạt sau thay đổi; PDF mẫu đã tạo lại.

## Cập nhật viền ô — 02/12/2026

- Đã đọc `tcBorders` và xử lý ghi đè viền bảng cho cạnh ô; cạnh dọc chung có thể lấy từ viền trái ô kế bên. Có kiểm thử viền màu, tắt cạnh và cạnh chung.
- Chưa hoàn thiện luật giải quyết xung đột khi cả hai ô cùng khai báo viền, đặc biệt cạnh ngang; các kiểu nét đứt/nét kép vẫn cần hỗ trợ.
- `go test -race -count=1 ./...`, `go vet ./...`, build container và hai kiểm thử HTTP trong container đã đạt; PDF mẫu được tạo lại.

## Cập nhật cạnh chung — 02/12/2026

- Cạnh ngang chung xét viền dưới của hàng trước và viền trên của hàng sau, chia đoạn khi hàng có ô gộp ngang. Cạnh dọc và ngang có xử lý cơ bản `nil`, `none` và ưu tiên viền đơn dày hơn.
- Đây chưa phải toàn bộ thuật toán xung đột viền Word: độ ưu tiên theo kiểu nét/màu, cell spacing và viền nét kép/đứt vẫn cần xử lý.
- `go test -race -count=1 ./...`, `go vet ./...`, build container và hai kiểm thử HTTP trong container đạt; PDF mẫu được tạo lại.

## Cập nhật phân trang — 02/12/2026

- Hỗ trợ `keepLines` và `keepNext`, bao gồm kế thừa style; nhóm lớn hơn một trang vẫn phân trang thông thường. Việc đo nhóm còn xấp xỉ đối với khoảng cách đoạn và bảng phức tạp; cần đối chiếu thêm.
- `go test -race -count=1 ./...`, `go vet ./...`, build container và hai kiểm thử HTTP trong container đạt; PDF mẫu đã tạo lại.

## Cập nhật giãn dòng — 02/12/2026

- Đã áp dụng `line`/`lineRule` dạng auto, atLeast và exact, cùng thứ tự kế thừa mặc định tài liệu → style bảng → style đoạn → định dạng trực tiếp. Có kiểm thử khoảng cách thực giữa các dòng trong PDF.
- Vị trí baseline và clipping cho font/phần tử hỗn hợp vẫn là xấp xỉ và cần đối chiếu thêm trên tài liệu đa dạng.
- `go test -race -count=1 ./...`, `go vet ./...`, build container và hai kiểm thử HTTP trong container đạt; PDF mẫu được tạo lại.

## Việc nên làm tiếp

1. Chạy `go test -race -count=1 ./...`, `go vet ./...`, build và hai kiểm thử HTTP trên **mã hiện tại**. Tạo lại PDF mẫu và so sánh kết quả với bản đối chiếu; nếu lỗi, sửa trước khi mở rộng.
2. Rà soát `planTableRows`, `drawCellBorders`, `drawNestedTable` trong `render.go`: kiểm tra ô gộp dọc trải nhiều trang, căn nội dung, ô không hợp lệ, ô lồng và đường viền; viết test hành vi và kiểm tra PDF thực tế bằng Poppler.
3. Kiểm thử ảnh neo trước/sau văn bản, nhiều section/khổ trang, ảnh trong bảng và header. Tiếp tục các kiểu bao chữ và vị trí neo còn thiếu.
4. Đối chiếu từng trang `tests/fixtures/docx_feature_test.docx` với bản tham chiếu, ưu tiên lỗi mất nội dung và xuống dòng; bổ sung kiểm thử hồi quy có số đo hoặc hình ảnh.
5. Cập nhật `README.md` khi phạm vi hỗ trợ được xác nhận. Chỉ coi mục tiêu hoàn thành sau khi kiểm chứng đầy đủ các yêu cầu thực tế, không chỉ dựa vào các mốc hiện có.

## Cập nhật bookmark — 02/12/2026

- Đọc bookmark và hyperlink nội bộ, tạo đích PDF tại vị trí đã render và bổ sung annotation sau khi dàn trang. Liên kết tới bookmark không xuất hiện trong PDF được bỏ qua để tránh tạo tham chiếu PDF không hợp lệ; bookmark lặp trong header/footer dùng vị trí xuất hiện đầu tiên.
- Đã kiểm tra đích liên kết sang trang thứ hai và bookmark không được render. Chưa xác minh đầy đủ bookmark nằm trong bảng bị cắt, liên kết hình ảnh/emoji và tài liệu có section với kích thước trang khác nhau.
- Trên mã hiện tại, `go test -race -count=1 ./...`, `go vet ./...`, build container và hai kiểm thử HTTP với server Go đạt. Đã tạo lại `examples/mau-bien-ban-thoa-thuan.pdf`; các mốc được kiểm tra chưa chứng minh mọi chi tiết hình ảnh khớp Word.

## Đối chiếu toàn trang — 02/12/2026

- Tạo bản tham chiếu tạm bằng LibreOffice trong container kiểm thử, cấu hình dùng đúng các font trong `fonts/`; công cụ đối chiếu này không nằm trong engine hoặc container chạy API. Bản tham chiếu trước khi cấu hình đúng font có khác biệt lớn do font dự phòng, vì vậy không dùng bản đó làm chuẩn.
- Đã xem hai trang và so sánh vị trí chữ: sửa `w:spacing` để đo/vẽ khoảng cách ký tự, không áp kiểu của dấu đoạn (`pPr/rPr`) lên mọi run, xếp các đoạn header/footer theo thứ tự, neo cả khối footer theo mép dưới. Mốc `2015;` lệch khoảng 0,14 pt và số trang lệch khoảng 0,57 pt so với bản tham chiếu cùng font. Đây là đối chiếu với LibreOffice, chưa phải bản xuất Microsoft Word.
- Bổ sung kiểm thử vị trí hai số trang, mốc có giãn ký tự, đoạn footer nhiều dòng và kích thước giãn ký tự; `go test -race -count=1 ./...`, `go vet ./...`, build container và hai kiểm thử HTTP đều đạt. PDF mẫu trong `examples/` đã được tạo lại.
- Khoảng cách ký tự hiện tính theo số rune; cần kiểm tra thêm ký tự tổ hợp và script cần shaping. Cần tiếp tục xác minh định dạng, hình ảnh và phân trang trên tài liệu đa dạng.

## Phân tích footnote — 02/12/2026

- So sánh văn bản 15 trang của tài liệu nhiều tính năng với bản LibreOffice dùng font nhúng cho thấy trang 11 thiếu cả ba dấu tham chiếu và nội dung footnote. Các mốc kiểm thử HTTP cũ không phát hiện lỗi này.
- Parser đã đọc `word/footnotes.xml`, quan hệ riêng và các marker tham chiếu/marker trong nội dung, với kiểm thử trên tài liệu thực. **Renderer chưa hiển thị footnote**: phải bổ sung đánh số theo thứ tự, gắn marker vào dòng thực tế, dành chỗ cuối trang trước khi phân trang, xử lý footnote trong bảng và footnote dài qua trang; không coi parser này là hỗ trợ hoàn chỉnh. Bảng nằm trong footnote và endnote cũng chưa được xử lý.
- `go test -race -count=1 ./...`, `go vet ./...`, build container và hai kiểm thử HTTP với server được khởi động từ mã mới đều đạt sau thay đổi parser. Hai kiểm thử HTTP chưa kiểm tra footnote.

## Render footnote cơ bản — 02/12/2026

- Đã đánh số theo thứ tự tham chiếu, vẽ số mũ và nội dung ở chân trang, cùng đường phân cách. Phân trang lặp để dành chỗ theo trang có tham chiếu; kiểm thử trường hợp dấu tham chiếu sát cuối trang trong cả đoạn văn và ô bảng. Đối chiếu tài liệu nhiều tính năng xác nhận đủ ba footnote trên trang 11; kiểm thử HTTP đã kiểm tra chúng.
- Cách dành chỗ hiện giữ phần đặt trước của các lần lặp, do đó có thể tạo khoảng trống thừa. Footnote dài qua trang, bảng trong footnote, endnote và tùy chọn đánh số/khởi động lại chưa hỗ trợ; nhóm chú thích cao hơn vùng trang trả lỗi. Cần tiếp tục cải thiện và đối chiếu bố cục, nhất là bảng gộp qua trang và section liên tục.
- PDF mẫu đã được tạo lại; hai kiểm thử HTTP, build container, kiểm thử race và `go vet` đều đạt sau thay đổi.

## Bảng trong footnote — 02/12/2026

- Parser giữ nguyên thứ tự đoạn văn và bảng bên trong footnote, bao gồm footnote có `w:type="normal"`. Renderer đo chiều cao và vẽ bảng bằng cùng cơ chế bảng lồng; test tạo DOCX có đoạn văn → bảng → đoạn văn và kiểm tra cả ba phần xuất hiện đúng thứ tự trong PDF.
- Đã kiểm tra hợp lệ ảnh và nội dung trong footnote; tham chiếu footnote lồng nhau được báo lỗi rõ ràng. Bảng phức tạp và bảng/footnote trải trang vẫn cần hoàn thiện; footnote quá cao tiếp tục trả lỗi thay vì bị cắt âm thầm.
- `go test -race -count=1 ./...`, `go vet ./...`, build container và hai kiểm thử HTTP đều đạt; PDF mẫu đã tạo lại từ mã mới.

## Footnote trải trang — 02/12/2026

- Bộ phân trang hiện chia footnote giữa các dòng văn bản hoặc giữa các hàng bảng; thêm trang tiếp nối nếu cần, đồng thời dành chỗ trên trang có nội dung chính. Test xác nhận 30 dòng chú thích, 25 hàng bảng và nội dung chính tiếp diễn đều xuất hiện đúng một lần; tài liệu 15 trang và mẫu thỏa thuận vẫn đạt kiểm thử HTTP.
- Chưa ngắt bên trong một hàng bảng cao quá vùng trang, chưa hỗ trợ footnote tiếp nối sang trang có chiều rộng vùng chữ khác hoặc ngắt trang tường minh trong footnote; các trường hợp này báo lỗi. Việc giữ phần dành chỗ từ các lần phân trang trước có thể tạo khoảng trống thừa. Cần đối chiếu trực quan với tài liệu Word thực tế, nhất là ô gộp dọc và section liên tục.
- Đã chạy `go test -race -count=1 ./...`, `go vet ./...`, build container và hai kiểm thử HTTP; PDF mẫu đã tạo lại. Có thêm kiểm thử riêng xác nhận lỗi khi một hàng footnote quá cao.

## Hàng bảng dài trong footnote — 02/12/2026

- Đã chia hàng bảng dài tại các khoảng không cắt qua dòng nội dung của bất kỳ ô nào, sử dụng các khoảng giao của dòng để chọn điểm ngắt. Các lát liên tiếp cùng trang được gộp trước khi vẽ để không tạo thêm đường viền giữa các dòng.
- Kiểm thử bao gồm hàng 30 dòng, hàng hai ô có chiều cao dòng khác nhau, và kiểm tra số đường viền. Các dòng xuất hiện đúng một lần. Nếu không có điểm ngắt phù hợp trong vùng trang, engine vẫn trả lỗi; ô gộp dọc phức tạp cần đối chiếu trực quan thêm.
- `go test -race -count=1 ./...`, `go vet ./...`, build container và hai kiểm thử HTTP đạt; PDF mẫu đã tạo lại.

## Ô gộp dọc trong footnote — 02/12/2026

- Sửa lỗi chọn điểm ngắt tại biên hàng dù dòng của ô gộp dọc chạy qua biên đó: giờ xét các khoảng dòng trên toàn bảng trước khi chọn điểm ngắt an toàn.
- Test dùng ô gộp căn giữa có dòng đi qua biên hàng, xác nhận không chọn điểm ngắt tại biên và mọi dòng trong ba ô xuất hiện đúng một lần qua nhiều trang. Các biến thể ô gộp phức tạp vẫn cần đối chiếu trực quan.
- `go test -race -count=1 ./...`, `go vet ./...`, build container và hai kiểm thử HTTP đạt; PDF mẫu đã tạo lại.

## Ngắt trang trong footnote — 02/12/2026

- Hỗ trợ ngắt trang tường minh trong đoạn văn footnote; kiểm thử xác nhận nội dung trước và sau ngắt nằm trên hai trang đúng thứ tự. Ngắt trang bên trong ô bảng footnote hiện trả lỗi rõ ràng, tránh bỏ qua âm thầm.
- Sau phần hỗ trợ đoạn văn, kiểm thử race đầy đủ, `go vet`, build container và hai kiểm thử HTTP đạt. Sau khi thêm kiểm tra từ chối ngắt trang trong ô bảng, đã chạy lại kiểm thử race liên quan, `go vet` và build container; hai kiểm thử HTTP trước đó không bao phủ nhánh mới này.

## Endnote cơ bản — 02/12/2026

- Đã đọc tham chiếu và nội dung `word/endnotes.xml`, kể cả bảng và quan hệ riêng; đánh số theo thứ tự tham chiếu, mặc định La Mã thường và đọc `numFmt`/`numStart` trong settings. Nội dung được render bắt đầu tại trang mới ở cuối tài liệu, có thể phân trang cùng cơ chế nội dung chính.
- Đối chiếu một DOCX tạo riêng với LibreOffice: cả hai đặt endnote ở trang thứ hai và dùng dấu `i` mặc định; header/footer của trang endnote có khác biệt. Các tùy chọn cuối section, đánh số lại theo section và tham chiếu chú thích lồng nhau chưa hỗ trợ; cần thêm corpus thực tế và so sánh bố cục.
- `go test -race -count=1 ./...`, `go vet ./...`, build container, hai kiểm thử HTTP và kiểm thử riêng số La Mã, thứ tự, đích thiếu đều đạt. PDF mẫu đã tạo lại.

## Đánh số footnote — 02/12/2026

- Đã đọc `footnotePr/numFmt` và `numStart` trong settings; áp dụng cho cả dấu tham chiếu và dấu ở chú thích theo thứ tự xuất hiện. Test DOCX cấu hình La Mã hoa từ IV và ID không theo thứ tự xác nhận hai bên khớp nhau.
- Chưa hỗ trợ đánh số lại theo trang hoặc section, cấu hình đặc biệt ở từng section và các định dạng số ngoài những kiểu `formatNumber` hiện hỗ trợ.
- `go test -race -count=1 ./...`, `go vet ./...`, build container và hai kiểm thử HTTP đạt; PDF mẫu đã tạo lại.

## Đánh số footnote theo section — 02/12/2026

- Đọc `numRestart`, cùng `numFmt`/`numStart` ghi đè ở từng section. Hỗ trợ `continuous` và `eachSect`; section không khai báo trở lại cấu hình toàn tài liệu. `eachPage` hiện trả lỗi rõ ràng khi có footnote, tránh tạo số sai âm thầm.
- Kiểm thử DOCX ba section với các kiểu IV, b, 1 xác nhận cấu hình không rò sang section sau; có kiểm thử số chạy liên tục và chế độ mỗi trang chưa hỗ trợ. Cấu trúc ghi đè được đối chiếu với [Microsoft Open XML FootnoteProperties](https://learn.microsoft.com/en-us/dotnet/api/documentformat.openxml.wordprocessing.footnoteproperties) và [RestartNumberValues](https://learn.microsoft.com/en-us/dotnet/api/documentformat.openxml.wordprocessing.restartnumbervalues). LibreOffice trong container không áp dụng các giá trị đánh số trong mẫu thử, nên chưa dùng nó làm bằng chứng về hiển thị tương đương Word.
- `go test -race -count=1 ./...`, `go vet ./...`, build container và hai kiểm thử HTTP đạt; kiểm thử race phần đánh số cũng đạt sau khi thêm test liên tục. PDF mẫu đã tạo lại.

## Đánh số footnote theo trang — 02/12/2026

- Đã hỗ trợ `numRestart=eachPage`: sau mỗi lần dàn trang, cập nhật nhãn theo trang thực tế và dàn lại nếu nhãn thay đổi. Kiểm thử gồm hai footnote mỗi trang và dấu tham chiếu bị đẩy sang trang sau khi dành chỗ cho chú thích.
- Tham chiếu cùng một ID dẫn tới số theo trang mâu thuẫn trả lỗi rõ ràng. Trường hợp section liên tục có các cấu hình đánh số khác nhau trên cùng trang và tài liệu thực phức tạp cần đối chiếu thêm; phân trang lặp chưa hội tụ cũng trả lỗi.
- `go test -race -count=1 ./...`, `go vet ./...`, build container và hai kiểm thử HTTP đạt; PDF mẫu đã tạo lại.

## Hyperlink trên ảnh và emoji — 02/12/2026

- Giữ hyperlink của ảnh inline, ảnh neo `wrapNone` và emoji; đọc cả liên kết bao quanh run và quan hệ `hlinkClick` của DrawingML. Bookmark nội bộ được gắn sau khi đích đã render.
- Test xác nhận đích URL của ảnh, bookmark trên trang sau của emoji và tọa độ liên kết ảnh nổi khi trang sau đổi khổ. Kiểu ảnh nổi/bao chữ và các hành động DrawingML khác vẫn chưa đầy đủ.
- `go test -race -count=1 ./...`, `go vet ./...`, build container và hai kiểm thử HTTP đạt; PDF mẫu đã tạo lại.

## Kiểu nét viền — 02/12/2026

- Viền bảng/ô và viền dưới đoạn văn hỗ trợ cơ bản nét chấm, đứt, chấm-gạch, chấm-chấm-gạch và nét đôi; có đặt lại trạng thái nét để không làm thay đổi đối tượng vẽ sau đó. Test kiểm tra pattern nét đứt, hai đường nét đôi và màu viền.
- Độ dài nét và khoảng cách của nét đôi hiện là xấp xỉ; các kiểu viền trang trí, ưu tiên xung đột đầy đủ và đối chiếu với Word vẫn cần hoàn thiện.
- `go test -race -count=1 ./...`, `go vet ./...`, build container và hai kiểm thử HTTP đạt; PDF mẫu đã tạo lại.

## Đối chiếu kiểu nét — 02/12/2026

- Đối chiếu hai DOCX bảng thử với bản LibreOffice dùng font nhúng: điều chỉnh pattern nét chấm/đứt/chấm-gạch, độ dày và khoảng cách hai nét đôi theo các lệnh vẽ quan sát được. Viền đôi ở cạnh ngoài vẽ ra ngoài bảng; viền dưới đoạn văn dành thêm chiều cao cho nét đôi. Test kiểm tra chiều dày 3 pt và khoảng cách tâm hai nét 6 pt trong trường hợp tương ứng.
- Đây là đối chiếu với LibreOffice, chưa xác nhận tương đương Microsoft Word cho mọi kiểu nét. Bảng thử còn lệch khoảng 5,4 pt theo phương ngang so với bản tham chiếu; cần phân tích căn lề/indent bảng riêng trước khi sửa, tránh làm sai tài liệu mẫu.
- `go test -race -count=1 ./...`, `go vet ./...`, build container và hai kiểm thử HTTP đạt; PDF mẫu đã tạo lại.

## Căn ngang bảng theo compatibility mode — 02/12/2026

- Tạo các biến thể DOCX chỉ đổi `compatibilityMode`: bản LibreOffice dùng mode 15 đặt bảng lệch phải khoảng 5,4 pt so với tài liệu không khai báo mode hiện đại. Engine hiện đọc mode và căn bảng thường/bảng lồng tương ứng; test kiểm tra mode 14 và 15.
- Với bảng thử mode 15, tọa độ chữ lệch 0,6 pt so với bản LibreOffice thay vì khoảng 6 pt; với biến thể mode 15 của tài liệu mẫu, mốc chữ trong bảng phí lệch 0,35 pt. Đây là hai mốc đối chiếu, chưa chứng minh mọi bảng hoặc bảng lồng đều khớp Word.
- `go test -race -count=1 ./...`, `go vet ./...`, build container và hai kiểm thử HTTP đạt; PDF mẫu gốc đã tạo lại.

## Lề ô bảng — 02/12/2026

- Đọc lề trên/dưới/trái/phải từ style bảng mặc định, chuỗi `basedOn`, `tblCellMar` và `tcMar`, với ghi đè từng cạnh. Các giá trị được dùng khi đo chiều rộng, chiều cao hàng, căn dọc, phân trang, bảng lồng và bảng trong footnote. Chế độ căn bảng cũ dùng lề trái của bảng thay cho hằng số.
- Test xác nhận kế thừa và ghi đè từng cạnh, chiều cao hàng và tọa độ chữ. Đối chiếu DOCX có lề tùy chỉnh với LibreOffice cùng font cho thấy các mốc ngang lệch khoảng 0,6 pt; chưa chứng minh toàn bộ kiểu bảng hoặc kiểu lề không phải `dxa`.
- Đã chạy kiểm thử race đầy đủ, `go vet`, build container và hai kiểm thử HTTP sau thay đổi chức năng; sau chỉnh định danh nội bộ của style mặc định đã chạy lại kiểm thử race liên quan, `go vet` và build container. PDF mẫu đã tạo lại trước chỉnh định danh không đổi hành vi.

## Căn giữa/căn phải bảng — 02/12/2026

- Đọc căn chỉnh `tblPr/jc` và kế thừa từ style bảng; căn theo chiều rộng lưới và vùng chứa, kể cả bảng lồng. Thuộc tính trực tiếp được ưu tiên so với style.
- Với hai DOCX thử căn giữa và căn phải, mốc chữ đầu bảng lệch ngang khoảng 0,15 pt và 0,10 pt so với LibreOffice cùng font. Kiểm thử đơn vị bao gồm kế thừa style và vùng chứa bảng lồng; bảng có chiều rộng tự động/đặc biệt vẫn cần đối chiếu thêm.
- `go test -race -count=1 ./...`, `go vet ./...`, build container và hai kiểm thử HTTP đạt; PDF mẫu đã tạo lại.

## Lặp hàng tiêu đề bảng — 02/12/2026

- Đọc `tblHeader` và lặp các hàng tiêu đề liên tiếp ở đầu bảng khi bảng sang trang, kể cả khi hàng nội dung bị chia. Đã sửa trường hợp nội dung lấp đầy trang ngay trước một hàng cao khiến tiêu đề trang tiếp theo bị bỏ sót; test tái hiện đã thất bại trước sửa và đạt sau sửa.
- Một DOCX thử so sánh với LibreOffice cùng có hai trang và tiêu đề xuất hiện hai lần. Đây chỉ là đối chiếu số trang và nội dung, chưa xác nhận toàn bộ vị trí hoặc so sánh với Microsoft Word. Hàng tiêu đề chứa ô gộp dọc hoặc quá cao để còn chỗ cho nội dung hiện không lặp; bảng trong footnote và bảng lồng chưa hỗ trợ lặp tiêu đề qua trang.
- `go test -race -count=1 ./...`, `go vet ./...`, build container và hai kiểm thử HTTP đạt. Các kiểm thử HTTP chạy server Go, dùng Poppler trong container vì máy host không cài Poppler. PDF mẫu trong `examples/` đã tạo lại; các mốc kiểm tra không chứng minh mọi chi tiết giống Word.

## Kiểm tra toàn bộ từ của tài liệu mẫu — 02/12/2026

- Lưu tọa độ chữ trích xuất từ PDF tham chiếu LibreOffice 7.4 dùng font Liberation nhúng trong dự án vào `tests/fixtures/agreement-reference-words.json`. Kiểm thử HTTP giờ so khớp từng từ trên từng trang theo vị trí gần nhất, với sai số cho phép 2 pt ngang, 1,5 pt đỉnh và 4 pt đáy hộp chữ; cả 282 từ trang đầu và 324 từ trang hai đều khớp trên bản hiện tại.
- Kiểm thử không xác minh màu, nét vẽ, đường viền, thứ tự đọc hay tính tương đương với Microsoft Word. Thứ tự trích xuất quanh bảng phí giữa hai PDF có khác; cần cải thiện và xác minh riêng. Dung sai cạnh đáy rộng hơn vì hộp chữ của hai bộ tạo PDF khác nhau.
- `tests/agreement_http.py` đạt với server Go và Poppler trong container sau khi mở rộng. Không thay đổi mã engine trong lần này; kiểm thử race và build gần nhất được ghi ở mục ngay trước.

## Đối chiếu ảnh toàn trang — 02/12/2026

- Lưu hai ảnh đơn sắc 100 dpi của bản tham chiếu LibreOffice cùng font; `tests/agreement_visual.py` lấy PDF từ API, raster hóa bằng Poppler và so sánh hai chiều. Mỗi điểm mực được coi là khớp nếu có điểm mực bên kia trong phạm vi hai pixel; mỗi chiều cho phép tối đa 3% điểm không khớp trên từng trang.
- Kết quả hiện tại: trang 1 thiếu 847/38822 điểm và thừa 751/38765 điểm theo cách đo này; trang 2 tương ứng 13/36275 và 3/36316. Các ngưỡng nhằm phát hiện sai lệch hình học lớn, có thể bỏ sót sai lệch nhỏ hoặc thay đổi màu; không thay thế đối chiếu Microsoft Word. So sánh hiển thị hai trang vẫn cần được xem xét cùng nội dung và định dạng gốc.
- `tests/agreement_visual.py` và `tests/agreement_http.py` đạt qua server Go; Poppler chạy trong container kiểm thử. Không thay đổi engine trong lần này.

## Tiêu đề bảng có ô gộp dọc — 02/12/2026

- Cho phép lặp tiêu đề có ô gộp dọc nếu toàn bộ ô gộp nằm trong các hàng tiêu đề. Nếu ô gộp kéo xuống hàng thân, tiếp tục không lặp tiêu đề để tránh vẽ sai vùng gộp; tiêu đề quá cao cũng chưa lặp.
- Test kiểm tra tiêu đề hai hàng có ô gộp căn giữa được lặp trên các trang, và ô gộp kéo xuống thân không bị lặp. Với một DOCX hai trang tạo riêng, cả PDF Go lẫn LibreOffice đều có hai trang và hai lần xuất hiện nội dung ô gộp; chưa đối chiếu toàn bộ bố cục hoặc Microsoft Word.
- `go test -race -count=1 ./...`, `go vet ./...`, build container và ba kiểm thử HTTP (nội dung, ảnh mẫu và tài liệu nhiều tính năng) đều đạt. Engine Go và container chạy API không dùng LibreOffice.

## Trường PAGE/NUMPAGES không có kết quả lưu sẵn — 02/12/2026

- Đối chiếu nội dung từng trang của `docx_feature_test.docx` phát hiện hai trường trong nội dung trang 10 bị mất: XML có `begin`, instruction, `separate`, `end` nhưng không chứa run kết quả. Parser nay tạo run cho PAGE/NUMPAGES trong trường hợp đó và giữ thuộc tính định dạng của run kết thúc.
- Kiểm thử parser và HTTP tái hiện lỗi trước khi sửa; sau sửa, trang 10 hiển thị số trang 10 và tổng số trang 15. Đây là kiểm thử cho trường phức hợp có `separate`; các dạng trường khác và định dạng phức tạp cần kiểm tra thêm.
- Đối chiếu cũng phát hiện tab căn phải trên trang 12 đang bị xuống dòng; cần ưu tiên sửa tiếp. Trích xuất small caps khác về chữ hoa/chữ thường và một symbol khác với LibreOffice, cần phân biệt khác biệt hiển thị với khác biệt lớp văn bản PDF.
- `go test -race -count=1 ./...`, `go vet ./...`, build container và ba kiểm thử HTTP đều đạt.

## Tab căn phải và giữa — 02/12/2026

- Giữ kiểu căn cùng vị trí tab khi đọc thuộc tính đoạn; đo nội dung sau tab qua các run cho đến tab hoặc ngắt dòng tiếp theo để căn phải hoặc giữa. Kiểm thử xác nhận tab trái, phải, giữa và tính lại tab sau xuống dòng.
- Trên trang 12 tài liệu nhiều tính năng, ba ngày đã nằm cùng dòng với tên. Mốc cạnh phải của `31/07/2026` là 508,00 pt so với 508,01 pt trong PDF LibreOffice cùng font. Chưa hỗ trợ đầy đủ decimal tab, leader và các trường hợp tab vượt vùng chữ/phân dòng phức tạp.
- `go test -race -count=1 ./...`, `go vet ./...`, build container và ba kiểm thử HTTP đạt trên mã engine mới; sau đó thêm kiểm thử riêng cho tab giữa và chạy thành công nhóm kiểm thử tab.

## Nền đoạn văn — 02/12/2026

- Đọc màu `pPr/shd/@fill` qua các cấp style và vẽ nền RGB theo chiều rộng đoạn, bên dưới văn bản, trên từng dòng. Test kiểm tra màu nền thực sự xuất hiện trong PDF trước chữ; PDF tài liệu nhiều tính năng đã hiển thị nền vàng trên trang 4.
- Chưa hỗ trợ đầy đủ màu theme, pattern shading hoặc các hiệu ứng biên; so với LibreOffice, nền trang 4 còn lệch theo chiều dọc do viền đoạn phía trước hiện mới vẽ cạnh dưới và chưa tính đủ khoảng cách. Trang 8 còn thiếu các shape; hai phần này cần ưu tiên tiếp.
- `go test -race -count=1 ./...`, `go vet ./...`, build container và ba kiểm thử HTTP đạt. So sánh màu và vị trí toàn diện với Microsoft Word chưa thực hiện.

## Khung viền đoạn văn — 02/12/2026

- Đọc và vẽ bốn cạnh `pBdr`, gồm màu, kiểu nét, độ dày và khoảng cách; tính thêm không gian viền trên khi đo đoạn, chia footnote và xác định vị trí dòng trong ô bảng. Test kiểm tra bốn đường viền và chiều cao đoạn.
- Đối chiếu trực quan trang 4 tài liệu nhiều tính năng: khung xanh đã đủ bốn cạnh và đoạn nền vàng bên dưới gần vị trí của bản LibreOffice cùng font. Những trường hợp khung trải nhiều trang, ghép viền giữa các đoạn, viền trang trí và Microsoft Word vẫn cần kiểm tra sâu hơn. Shape trên trang 8 vẫn chưa hiển thị.
- `go test -race -count=1 ./...`, `go vet ./...`, build container và ba kiểm thử HTTP đều đạt.

## Shape VML cơ bản — 02/12/2026

- Đọc các shape VML trong nhánh dự phòng `AlternateContent` và vẽ hình chữ nhật, tam giác cân, hình thoi, mũi tên phải; đọc vị trí, kích thước pt/in, màu tô RGB và trạng thái viền. Kiểm thử xác nhận hình chữ nhật màu được xuất trong PDF.
- Đối chiếu trực quan trang 8 cho thấy bốn hình trên xuất hiện tại vị trí gần bản LibreOffice. Hình mặt cười, hình góc bo, bóng đổ, màu theme, độ dày viền chính xác, phần lớn hình học VML/DrawingML và các kiểu neo/bao chữ chưa hỗ trợ đầy đủ; mũi tên đang dùng hình học xấp xỉ. Cần tiếp tục kiểm tra phân trang và ảnh neo kết hợp shape.
- `go test -race -count=1 ./...`, `go vet ./...`, build container và ba kiểm thử HTTP đạt. PDF tham chiếu chỉ dùng khi phát triển; API không phụ thuộc LibreOffice.

## Shape bo góc và mặt cười — 02/12/2026

- Đọc preset `round2SameRect` kết hợp VML và shape mặt cười VML; vẽ hình bằng đường cong PDF. Các kiểm thử xác nhận hình cong có màu xuất hiện trong PDF. Trang 8 tài liệu thử hiện hiển thị đủ sáu shape từng bị bỏ mất.
- Hình học mặt cười và bán kính bo hiện là xấp xỉ; bóng đổ và tham số chỉnh hình vẫn chưa áp dụng. Đối chiếu trực quan với LibreOffice cho thấy các shape ở gần vị trí mong muốn, nhưng chưa chứng minh tương đương Word hoặc bao phủ các hình khác.
- `go test -race -count=1 ./...`, `go vet ./...`, build container và ba kiểm thử HTTP đạt.

## Phân trang shape neo — 02/12/2026

- Sửa shape VML được vẽ ở trang cũ khi dòng neo bị đẩy sang trang tiếp theo. Test kiểm tra shape và chữ neo nằm cùng trang; test khác giữ shape trước ngắt trang tường minh ở đúng trang trước.
- Sau sửa, ảnh raster trang 8 của tài liệu nhiều tính năng trùng byte với ảnh trước thay đổi, xác nhận sáu shape của mẫu không bị mất. Các trường hợp thứ tự shape/ngắt trang phức tạp, neo khác đoạn và bao chữ vẫn cần tiếp tục kiểm tra.
- `go test -race -count=1 ./...`, `go vet ./...`, build container và ba kiểm thử HTTP đạt trên mã cuối.

## Viền và nền shape VML — 02/12/2026

- Đọc `strokeweight` đơn vị pt và thuộc tính `filled`/`stroked`; hình có thể chỉ vẽ viền, chỉ tô nền hoặc ẩn cả hai. Test xác nhận hình chữ nhật không tô với viền đỏ 2,5 pt có đúng lệnh trong PDF.
- Các kiểu nét, màu theme, độ trong suốt, đơn vị khác pt của độ dày nét và bóng đổ vẫn chưa hỗ trợ đầy đủ. Shape đường thẳng cũ có cách vẽ riêng và chưa áp dụng các thuộc tính mới này.
- `go test -race -count=1 ./...`, `go vet ./...`, build container và ba kiểm thử HTTP đều đạt.

## Nhiều shape trong một run — 02/12/2026

- Parser đọc tất cả phần tử `pict` trong một run thay vì chỉ phần tử đầu tiên; mỗi nhánh `AlternateContent` dùng preset của chính nó. Test xác nhận hai hình khác màu cùng hiển thị và hai nhánh khác preset không bị nhầm hình học.
- Chưa xử lý đầy đủ nhiều shape bên trong cùng một `pict`, nhóm shape, lựa chọn nhánh tương thích và thứ tự shape so với văn bản/ngắt trang phức tạp.
- `go test -race -count=1 ./...`, `go vet ./...`, build container và ba kiểm thử HTTP đạt.

## Ảnh trong AlternateContent — 02/12/2026

- Đọc ảnh DrawingML trong nhánh `Choice` của `AlternateContent`, giữ vị trí của ảnh giữa các run văn bản; kiểm thử DOCX có ảnh và nhánh VML dự phòng xác nhận PDF chứa một ảnh. Các shape WordprocessingShape vẫn dùng nhánh VML hiện có.
- Chưa triển khai đầy đủ thuật toán chọn `Choice` theo `Requires`, ảnh chỉ có fallback VML, ảnh fill trong shape hoặc các nhánh thay thế phức tạp. Vị trí ảnh neo áp dụng cơ chế ảnh neo hiện có và cần thêm đối chiếu tài liệu thực.
- `go test -race -count=1 ./...`, `go vet ./...`, build container và ba kiểm thử HTTP đạt.

## Ảnh VML — 02/12/2026

- Đọc ảnh `pict/shape/imagedata` trực tiếp hoặc từ nhánh fallback, cùng kích thước pt/in; giữ thứ tự với văn bản. Nếu có ảnh DrawingML trong Choice thì chỉ dùng ảnh đó. Hỗ trợ cơ bản ảnh VML vị trí tuyệt đối thông qua cơ chế ảnh neo hiện có.
- Test parser và chuyển đổi DOCX tối giản xác nhận ảnh VML được nhúng; test ảnh hai nhánh xác nhận không bị lặp. Chưa đối chiếu ảnh neo VML với Word; bao chữ, crop, xoay, đơn vị khác và các kiểu định vị VML phức tạp chưa đầy đủ, ảnh tuyệt đối hiện được xử lý như không bao chữ.
- `go test -race -count=1 ./...`, `go vet ./...`, build container và ba kiểm thử HTTP đạt.

## Cắt ảnh DrawingML — 02/12/2026

- Đọc `srcRect` và dùng vùng clipping trong PDF để giữ phần ảnh sau khi cắt, với cả ảnh inline và ảnh neo. Hai test xác nhận kích thước vùng nhìn thấy và tỷ lệ ảnh được điều chỉnh tương ứng.
- Chưa đối chiếu trực quan với Microsoft Word hoặc tài liệu ảnh cắt thực tế; crop VML, xoay, lật, hiệu ứng ảnh và hình crop không phải chữ nhật chưa hỗ trợ. Nếu tổng tỷ lệ cắt không tạo vùng hợp lệ, engine hiện vẽ ảnh nguyên thay vì báo lỗi.
- `go test -race -count=1 ./...`, `go vet ./...`, build container và ba kiểm thử HTTP đạt; các kiểm thử HTTP hiện chưa bao phủ ảnh cắt.

## Đối chiếu ảnh cắt qua API — 02/12/2026

- Tạo biến thể tài liệu nhiều tính năng có `srcRect` cắt cả bốn cạnh và so với bản LibreOffice cùng font. Ở 100 dpi, khung ảnh hai PDF cùng tọa độ ngang và lệch tối đa một pixel theo chiều dọc. Nội dung ảnh nhìn thấy khớp trong kiểm tra mask trắng với dung sai một pixel: thiếu 0/1566 điểm, thừa 1/1573 điểm.
- `tests/crop_http.py` tạo biến thể DOCX trong thư mục tạm và đối chiếu ảnh qua API với mask tham chiếu được lưu trong `tests/fixtures/`. Test đạt với server Go và Poppler trong container. Đối chứng ảnh không cắt cho 826/1566 điểm thiếu và 375/986 điểm thừa, vượt ngưỡng 2%. Đây là một ảnh inline; ảnh neo, vùng cắt âm, màu sắc, xoay và đối chiếu Word vẫn cần kiểm tra.
- Không sửa engine trong lần này; các kiểm thử race, vet và build gần nhất được ghi ở mục trước.

## Cắt ảnh VML — 02/12/2026

- Đọc `cropleft`, `croptop`, `cropright`, `cropbottom` của `imagedata`; chấp nhận dạng thập phân, phần trăm và fixed-point có hậu tố `f`, sau đó dùng cùng cơ chế clipping ảnh DrawingML. Kiểm thử parser và chuyển đổi DOCX xác nhận tỷ lệ và kết quả PDF.
- Theo [Microsoft VML CropLeft](https://learn.microsoft.com/en-us/windows/win32/vml/msdn-online-vml-cropleft-attribute), giá trị biểu thị tỷ lệ cắt; [Microsoft Open XML interoperability notes](https://learn.microsoft.com/en-us/openspecs/office_standards/ms-oi29500/eba6e767-1fa1-43e3-b8ae-7ea30c1f4972) mô tả kiểu số Office dùng cho thuộc tính này.
- Với DOCX thử cắt bốn cạnh dạng fixed-point, bản LibreOffice và Go có cùng mật độ ảnh; so sánh mask trắng trong vùng ảnh tại 100 dpi không có điểm không khớp sau dung sai một pixel. LibreOffice trong container không áp dụng dạng thập phân/phần trăm trong mẫu tương tự, nên chưa dùng nó để xác nhận các dạng đó. Cả hai ảnh thử khác nhau về viền VML mặc định; nền âm, viền, neo và đối chiếu Word vẫn cần hoàn thiện.
- `go test -race -count=1 ./...`, `go vet ./...`, build container và bốn kiểm thử HTTP đạt trên mã engine; kiểm thử chuyển đổi VML được mở rộng và chạy lại riêng sau đó. Lượt chạy HTTP đồng thời ban đầu nhận 503 do vượt giới hạn bốn tác vụ; chạy lại tuần tự đạt.

## Viền ảnh VML — 02/12/2026

- Vẽ viền của shape chứa ảnh sau khi vẽ/cắt ảnh, hỗ trợ `stroked`, màu RGB và `strokeweight`; mặc định viền đen 0,75 pt. Test kiểm tra viền đỏ 2 pt, mặc định và tắt viền.
- Bản PDF ảnh VML thử giờ có viền đen như bản LibreOffice; một số pixel biên lệch khoảng một pixel tại 100 dpi. Các kiểu nét, màu tên/theme, độ trong suốt và đối chiếu Microsoft Word vẫn cần hoàn thiện.
- `go test -race -count=1 ./...`, `go vet ./...`, build container và bốn kiểm thử HTTP đều đạt.

## Trường PAGE sau ngắt trang — 02/12/2026

- Sửa trường `PAGE` trong đoạn hiển thị số trang cũ khi đoạn chuyển trang sau lúc dàn dòng. Giá trị được cập nhật theo trang đang vẽ và tính lại độ rộng trước khi căn dòng. Hai test bao phủ ngắt tường minh trong cùng đoạn và ngắt tự động trước dòng đầu.
- Khi số trang mới rộng hơn và không còn vừa trên dòng đã dàn, engine chưa dàn lại toàn bộ đoạn; các trường số khác, section đánh số lại và tương tác tab cần kiểm tra riêng.
- `go test -race -count=1 ./...`, `go vet ./...`, build container và bốn kiểm thử HTTP đều đạt.

## Số trang theo section — 02/12/2026

- Đọc `pgNumType/start` và `fmt`; cập nhật trường PAGE trong nội dung, header/footer theo số và định dạng của section, hỗ trợ các định dạng đã có trong `formatNumber`. Nếu section không khai báo định dạng, dùng decimal theo [ghi chú tương thích của Microsoft](https://learn.microsoft.com/en-us/openspecs/office_standards/ms-oi29500/a3bbd188-7d1e-400c-9ea7-1d8f96eb62c4); số bắt đầu không rò sang section tiếp theo.
- Với DOCX thử 15 trang, các mốc 7, 18, i, 2, 3 ở header/footer trùng với LibreOffice. Test kiểm tra bắt đầu lại và số La Mã trong header/nội dung. Section liên tục trên cùng trang, định dạng số chưa có trong `formatNumber`, trường có format switch và số chương vẫn cần kiểm tra và hỗ trợ.
- `go test -race -count=1 ./...`, `go vet ./...`, build container và bốn kiểm thử HTTP đạt trên mã cuối. Chưa đối chiếu trực tiếp với Microsoft Word.

## Format switch của PAGE — 02/12/2026

- Đọc switch `\* ROMAN/roman`, `ALPHABETIC/alphabetic` và `Arabic` của trường PAGE đơn giản hoặc phức hợp, dùng định dạng này thay cho section. Kiểm thử xác nhận La Mã hoa/thường trong PDF và phân tích các switch; cú pháp được đối chiếu với [Microsoft: Format field results](https://support.microsoft.com/en-us/word/format-field-results).
- Chưa áp dụng các switch này cho NUMPAGES; các switch văn bản/số khác và trường lồng phức tạp chưa đầy đủ. Chưa đối chiếu trực tiếp với Word.
- `go test -race -count=1 ./...`, `go vet ./...`, build container và bốn kiểm thử HTTP đạt.

## Format switch của NUMPAGES — 02/12/2026

- Thay placeholder tổng trang bằng giá trị số được đo đúng; khi tài liệu dùng NUMPAGES, dàn lại nếu tổng trang thay đổi để bố cục và số hiển thị hội tụ cùng phân trang footnote. Switch La Mã, chữ cái và Arabic dùng chung bộ phân tích với PAGE. Test DOCX hai trang xác nhận `II` và `2` cùng xuất hiện.
- Nếu phân trang không hội tụ sau 32 lượt, API trả lỗi rõ ràng. Các switch khác, trường lồng phức tạp và đối chiếu Word còn cần thực hiện; tài liệu có NUMPAGES có thể cần thêm lượt dàn trang.
- `go test -race -count=1 ./...`, `go vet ./...`, build container và bốn kiểm thử HTTP đều đạt trên mã cuối.

## Section nhiều cột bằng nhau — 02/12/2026

- Đọc số cột, khoảng cách và tùy chọn đường phân cách; dàn nội dung qua cột kế tiếp trước khi sang trang. Có kiểm thử đoạn văn, bảng trải cột, chuyển cột giữa các đoạn và chiều dài đường phân cách khi cuối section có đoạn rỗng.
- Trang 13 tài liệu nhiều tính năng được giới hạn đúng trong cột trái, có đường phân cách và tương đồng trực quan với LibreOffice cùng font. Kiểm thử HTTP mới kiểm tra giới hạn ngang của chữ trên trang này.
- Chưa hỗ trợ đầy đủ cột không bằng nhau, ngắt cột tường minh, cân bằng cột cuối section, ảnh neo/footnote phức tạp và mọi trường hợp section liên tục. PDF tài liệu thực nên được đối chiếu thêm, đặc biệt khi cột chứa bảng lớn hoặc thay đổi kích thước trang.
- `go test -race -count=1 ./...`, `go vet ./...`, build container và bốn kiểm thử HTTP đạt trên engine cuối; sau đó mở rộng kiểm thử HTTP trang 13 và chạy lại thành công.

## Ngắt cột tường minh — 02/12/2026

- Đọc `w:br type="column"` và chuyển sang cột kế tiếp; khi ở cột cuối, bắt đầu trang mới. Test kiểm tra vị trí sau ngắt ở cột thứ hai và trở về cột thứ nhất của trang tiếp theo.
- Trong footnote, ngắt cột hiện được xử lý như ngắt trang; ngắt cột trong ô bảng và tương tác với section liên tục/độ rộng cột khác nhau chưa được hỗ trợ đầy đủ. Chưa đối chiếu trường hợp này với Microsoft Word.
- `go test -race -count=1 ./...`, `go vet ./...`, build container và bốn kiểm thử HTTP đều đạt.

## Mốc ảnh neo VML — 02/12/2026

- Đọc mốc ngang/dọc theo trang hoặc lề, một số kiểu căn và `z-index` âm của ảnh VML; mốc mặc định vẫn theo cột/đoạn. Các thuộc tính được đối chiếu với [tài liệu vị trí ngang VML của Microsoft](https://learn.microsoft.com/en-us/windows/win32/vml/msdn-online-vml-mso-position-horizontal-relative-attribute) và [vị trí dọc VML](https://learn.microsoft.com/en-us/windows/win32/vml/msdn-online-vml-mso-position-vertical-relative-attribute).
- Test parser và tọa độ PDF xác nhận ảnh neo theo trang tại (100, 80) pt. DOCX thử có ảnh cắt, neo theo trang và nằm sau chữ cho vị trí/chồng lớp tương đồng trực quan với LibreOffice. Neo ký tự, inside/outside theo trang chẵn lẻ, bao chữ, xoay, thứ tự nhiều ảnh và Microsoft Word còn cần kiểm tra.
- `go vet ./...`, build container và bốn kiểm thử HTTP đạt; lượt `go test -race -count=1 ./...` chạy riêng đạt. Lượt race chạy đồng thời trước đó bị kết thúc mã 143, không có thông báo nguyên nhân.

## Header/footer trang đầu và trang chẵn — 02/12/2026

- Đọc `titlePg`, `evenAndOddHeaders` và các tham chiếu header/footer loại `first`, `even`, `default`; kế thừa tham chiếu giữa các section và chọn theo trang đầu hoặc số trang chẵn. Test gồm cả parser DOCX, ba loại header/footer và tính chẵn lẻ khi section bắt đầu lại từ số 2.
- Với DOCX thử ba loại header, mốc header của ba trang đầu khớp LibreOffice. Section liên tục bắt đầu giữa trang, first/even header phức tạp, bảng trong header/footer và đối chiếu Microsoft Word vẫn cần kiểm tra thêm.
- Sau khi bổ sung đã phát hiện kiểm thử bookmark hồi quy bị lỗi do thay nguồn header mặc định ở section đầu; đã sửa và chạy lại. `go test -race -count=1 ./...`, `go vet ./...`, build container và bốn kiểm thử HTTP đều đạt trên mã cuối.

## Bảng trong header/footer — 02/12/2026

- Giữ cấu trúc bảng thay vì làm phẳng các đoạn trong ô; vẽ ô, nền, viền và ảnh dùng quan hệ riêng của header/footer. Footer có bảng được đo chiều cao trước khi neo từ mép dưới. Các biến thể default/first/even dùng cùng cơ chế.
- Test bao gồm bảng header hai ô có nền, ảnh với relationship của header và vị trí bảng footer. Trong DOCX thử, hai mốc chữ bảng header lệch ngang khoảng 0,4 pt và lệch đỉnh khoảng 0,19 pt so với LibreOffice cùng font. Header/footer bảng nhiều hàng lồng phức tạp, ảnh nổi và đối chiếu Word vẫn cần kiểm tra.
- `go test -race -count=1 ./...`, `go vet ./...`, build container và bốn kiểm thử HTTP đều đạt.

## Lật ảnh — 02/12/2026

- Đọc `flipH`/`flipV` của DrawingML và `flip:x/y` của ảnh VML; áp dụng phép lật quanh tâm khung ảnh cho cả inline và ảnh neo. Khi kết hợp crop và lật, đổi cạnh crop tương ứng để giữ đúng phần ảnh nhìn thấy.
- Kiểm thử xác nhận lật ngang, parser lật dọc và hai trục, cùng crop lệch kết hợp lật. Với DOCX thử crop bốn cạnh và lật ngang, so sánh vùng ảnh với LibreOffice ở 100 dpi sau dung sai một pixel: thiếu 2/1916 điểm và thừa 12/1955 điểm. Lật dọc thực tế, ảnh VML neo, xoay và đối chiếu Microsoft Word còn cần kiểm tra thêm.
- `go test -race -count=1 ./...`, `go vet ./...`, build container và bốn kiểm thử HTTP đạt trên engine cuối; sau đó thêm test parser các trục và chạy lại nhóm test liên quan.

## Đối chiếu lật ảnh dọc — 02/12/2026

- Đối chiếu DOCX thử crop bốn cạnh và lật dọc phát hiện ảnh bị dịch khoảng 21 pixel so với LibreOffice. Đã sửa cách kết hợp crop với trục dọc; test đơn vị đã được xác nhận thất bại khi khôi phục lỗi và đạt sau sửa.
- Bổ sung hai chế độ kiểm thử HTTP crop kèm lật ngang/dọc so với mask LibreOffice. Ở 100 dpi và dung sai một pixel: lật ngang thiếu 2/1916 điểm, thừa 13/1962; lật dọc thiếu 14/1582, thừa 2/1573. Đây là ảnh inline cụ thể, chưa chứng minh ảnh neo, mọi kiểu crop hoặc tương đương Microsoft Word.
- `go test -race -count=1 ./...`, `go vet ./...`, build container, bốn kiểm thử HTTP gốc và hai chế độ lật đều đạt.

## Xoay ảnh — 02/12/2026

- Đọc góc xoay DrawingML và VML, xoay ảnh quanh tâm; ảnh inline dành chiều rộng/chiều cao theo khung bao sau xoay để dàn chữ và ngắt trang. Test kiểm tra phép xoay và kích thước khung bao 90 độ.
- Với ảnh thử crop bốn cạnh và xoay 90 độ, vị trí ảnh và đoạn phía dưới gần bản LibreOffice. Trong mask trắng của vùng ảnh tại 72 dpi với dung sai một pixel, thiếu 1/904 điểm và thừa 52/1061 điểm; chưa khớp hoàn toàn. Cần kiểm tra thêm góc khác, kết hợp lật, ảnh neo/hyperlink và Word.
- `go vet ./...`, build container, bốn kiểm thử HTTP gốc và hai chế độ crop+lật đạt; `go test -race -count=1 ./...` chạy riêng đạt. Lượt race song song ban đầu bị kết thúc mã 143, không có thông báo nguyên nhân.

## Trường số trang có kết quả chia nhiều run — 02/12/2026

- Sửa `PAGE` và `NUMPAGES` dạng complex và simple: kết quả lưu sẵn chia thành nhiều run chỉ tạo một giá trị động; các trường khác giữ các mảnh nội dung đã lưu. Test PDF tái hiện lỗi số trang lặp trước khi sửa; test parser kiểm tra cả hai trường số trang và trường thông thường.
- `go test -race -count=1 ./...` và `go vet ./...` đạt. Chưa đối chiếu trường lồng nhau phức tạp với Microsoft Word. Bản `/tmp/new-agreement.pdf` đã được sao chép sang `/mnt/d/new-agreement.pdf`, SHA-256 hai bản trùng nhau; đây là bản PDF đã có sẵn, không phải bản tạo lại sau sửa lỗi số trang.

## Trường số trang đơn giản không có kết quả lưu sẵn — 02/12/2026

- `fldSimple` chứa `PAGE` hoặc `NUMPAGES` không còn bị bỏ trống khi không có kết quả cache. Giá trị động giữ style của run đầu tiên nếu có; trường khác không bị tạo nội dung giả. Có test parser cho style và test PDF với số trang La Mã cùng tổng số trang; test parser đã được xác nhận lỗi trước khi sửa.
- `go test -race -count=1 ./...`, `go vet ./...`, và các kiểm thử HTTP agreement, agreement visual, feature, crop đều đạt. So sánh ảnh mẫu tại ngưỡng test: trang 1 thiếu 847/38822 và thừa 751/38765 điểm; trang 2 thiếu 13/36275 và thừa 3/36316 điểm. Đây là so sánh với ảnh tham chiếu hiện có, chưa chứng minh khớp hoàn toàn Microsoft Word. Trường lồng nhau phức tạp vẫn cần kiểm tra.

## Chiều cao hàng bảng có viền — 02/12/2026

- Thử các biến thể bảng phí với viền 0, 0,5 và 2 pt trên LibreOffice cho thấy độ dày viền ảnh hưởng đến vị trí các hàng. Engine nay dành thêm nửa độ dày viền ngang phía trên và dưới cho hàng tự động; hàng có chiều cao `exact` vẫn giữ chiều cao khai báo. Đoạn này là mô hình xấp xỉ cho bảng viền liền, không phải kết luận đã khớp mọi trường hợp Word; cần kiểm tra xung đột viền giữa hai ô, viền kép, gộp dọc và bảng phân trang.
- Với `mau-bien-ban-thoa-thuan.docx`, kiểm thử mask 100 dpi, dung sai hai pixel: trang 1 giảm từ thiếu 847/38822 và thừa 751/38765 điểm xuống thiếu 0/38822 và thừa 0/38773; trang 2 thiếu 13/36275 và thừa 3/36316. Ngưỡng kiểm thử đã siết từ 3% xuống 1,5%. Đây là đối chiếu với LibreOffice cùng font, không chứng minh tương đương Microsoft Word.
- `go test -race -count=1 ./...`, `go vet ./...`, build container `scratch`, và kiểm thử HTTP agreement, agreement visual, feature, crop đều đạt. Chưa tạo lại PDF đã sao chép trước đó sang `/mnt/d/`.

## Điểm dừng để tiếp tục — 02/12/2026

**Goal đang tạm dừng theo yêu cầu người dùng.** Phạm vi vẫn là xây dựng engine/API Go DOCX → PDF độc lập LibreOffice và engine Rust khi chạy, ưu tiên giữ bố cục `examples/mau-bien-ban-thoa-thuan.docx`; XLSX/PPTX để phase sau. Các mục trước ghi chi tiết tính năng, giới hạn và bằng chứng kiểm thử. Repository có các thay đổi và fixture chưa commit; không xóa hoặc ghi đè chúng khi tiếp tục.

- **Kiểm thử hiện đang thất bại:** `go test -run '^TestTableRowBorderAllowanceAccountsForOpposingCellBorders$' -v`. Test vừa thêm ở cuối `render_test.go` kiểm tra viền đáy 4 pt của ô gộp hai cột ở hàng trên phải được tính vào cả hai hàng kề nhau; hàng dưới hiện được tính 0 thay vì 2 pt. Đây là test tái hiện lỗi, chưa có sửa tương ứng trong engine. Do đó các kết quả test đạt ở mục ngay trước chỉ áp dụng cho trạng thái trước khi thêm test này; toàn bộ suite hiện chưa xanh.
- **Bước tiếp theo:** sửa `tableRowBorderAllowance` trong `render.go` để tính viền chung từ cả hai phía của cạnh giữa hai hàng, xét vùng cột chồng nhau và ô `gridSpan`; dùng quy tắc `resolveCellBorder` nhất quán với đường viền được vẽ. Xem xét viền `nil`/`none`, các ô có viền khác nhau và `vMerge` để tránh tính cạnh không được vẽ. Kiểm thử lại trường hợp trên, các cạnh ngoài khác độ dày, hàng `exact`/`atLeast`, chia hàng qua trang và bảng lồng. So sánh trực quan các biến thể tài liệu với bản tham chiếu; không suy diễn kết quả LibreOffice là chứng minh tương đương Word.
- Sau khi sửa: chạy `go test -race -count=1 ./...`, `go vet ./...`, build container và các kiểm thử HTTP được ghi ở trên; kiểm tra lại mask hai trang của tài liệu mẫu. Kiểm tra lại trường lồng nhau, ảnh neo/bao chữ, section phức tạp và các giới hạn DOCX khác theo các mục trước; bổ sung corpus/đối chiếu Microsoft Word để đánh giá yêu cầu giữ layout và format.
- `/mnt/d/new-agreement.pdf` là bản được chép trước các thay đổi gần nhất; không coi là kết quả của mã hiện tại. Nếu cần cập nhật bản đó, tạo PDF mới từ mã đã kiểm thử và xác nhận nội dung trước khi sao chép. Các ảnh tham chiếu fixture trong `tests/fixtures/` nằm trong worktree; các file và container tạm ở `/tmp` hoặc Podman có thể không còn ở phiên sau.

## Tiếp tục — 03/12/2026

- Sửa phép tính chiều cao hàng để xét viền chung từ cả hai hàng theo vùng cột giao nhau và quy tắc giải quyết viền dùng khi vẽ; không tính cạnh bên trong ô gộp dọc liên tục. Kiểm thử `TestTableRowBorderAllowanceAccountsForOpposingCellBorders` đã tái hiện lỗi trước khi sửa và đạt sau sửa.
- `go test -race -count=1 ./...`, `go vet ./...`, build Go, kiểm thử HTTP agreement, agreement visual, feature và ba biến thể crop đều đạt. PDF mẫu trong `examples/` được tạo lại từ engine hiện tại. Đối chiếu mẫu với fixture LibreOffice đạt ngưỡng; chưa chứng minh tương đương Microsoft Word hoặc mọi tài liệu DOCX. Vẫn cần kiểm tra thêm ô gộp dọc và bảng phức tạp, cùng các giới hạn khác được ghi ở trên.

## Biên ô gộp dọc — 03/12/2026

- Đồng bộ phép tính chiều cao với xác định ô gộp khi vẽ: chuỗi `continue` chỉ được bỏ viền trong nếu có `restart` cùng cột và span xuyên suốt. Trước khi sửa, hai `continue` không có `restart` đã làm mất phần chừa chiều cao cho viền vẫn được vẽ. Có kiểm thử hồi quy cho chuỗi không hợp lệ và chuỗi gộp hợp lệ ba hàng.
- `go test -count=1 ./...`, `go vet ./...`, kiểm thử HTTP agreement, agreement visual và feature đạt; PDF mẫu được tạo lại từ mã hiện tại. Các trường hợp ô gộp phức tạp và độ tương đồng với Word vẫn cần kiểm tra thêm.

## Viền đáy kế thừa của ô gộp — 03/12/2026

- Phép tính chiều cao hàng cuối nay tính viền đáy kế thừa từ ô bắt đầu gộp, giống đường viền renderer vẽ; khai báo riêng của ô tiếp nối vẫn được ưu tiên. Kiểm thử hồi quy thất bại trước sửa và đạt sau sửa, bao gồm cả ghi đè `nil`.
- `go vet`, build Go, kiểm thử HTTP agreement, agreement visual và feature đạt; PDF mẫu đã tạo lại. Việc tính viền và phân trang vẫn là xấp xỉ và chưa được đối chiếu đầy đủ với Word.

## Kiểm tra bổ sung — 03/12/2026

- Bổ sung kiểm thử HTTP giới hạn toàn bộ request khi trường multipart bổ sung vượt giới hạn; API trả 413 như mong đợi. `go test -count=1 ./...` và `go vet ./...` đạt.
- Chuyển lại `docx_feature_test.docx` bằng engine hiện tại và LibreOffice trong container tham chiếu: cả hai có 15 trang. Quan sát trang 8 cho thấy engine vẽ các hình nhưng chưa tái hiện bóng đổ như bản LibreOffice; kiểm tra này chưa đánh giá các trang còn lại hoặc chứng minh tương đương Word. Không xem đây là kiểm thử định lượng hay đối chiếu font đã xác nhận.

## Bóng đổ hình VML — 03/12/2026

- Đọc bóng đổ VML cho các hình cơ bản đang hỗ trợ, gồm độ lệch (pt, in, mm, cm), opacity và màu RGB, sau đó vẽ trước hình với độ trong suốt PDF. Hình không tô màu dùng viền bóng. Bổ sung kiểm thử thứ tự vẽ, opacity, độ lệch và tắt bóng.
- Trang 8 của fixture giờ hiển thị bóng của bốn hình có bóng; so sánh trực quan cho thấy bóng vẫn có cạnh cứng so với bóng nhòe của LibreOffice. Chưa hỗ trợ blur, nhiều kiểu bóng, màu theo tên ngoài đen hoặc đầy đủ DrawingML; chưa đối chiếu với Word. Kiểm thử HTTP agreement, agreement visual và feature đạt trước khi điều chỉnh trường hợp hình không tô màu; cần tiếp tục đối chiếu và kiểm thử với nhiều tài liệu.

## Màu bóng và đoạn chỉ có hình — 03/12/2026

- Sửa bóng VML có tên màu thông dụng (ví dụ `red`) trước đây luôn thành đen; dùng bảng tên màu hiện có trong `golang.org/x/image` và giữ hỗ trợ RGB. Kiểm thử tái hiện lỗi trước sửa và đạt sau sửa.
- Thêm kiểm thử đoạn chỉ có hình; hình đã được render. Nhận định ban đầu rằng hình bị mất là sai vì helper đọc luồng PDF chỉ chọn trang có toán tử vẽ chữ.
- `go vet`, build Go và các kiểm thử HTTP agreement, agreement visual và feature đạt. PDF mẫu đã tạo lại. Bóng nhòe, màu theme và nhiều hiệu ứng khác vẫn chưa được hỗ trợ đầy đủ.

## Màu nền và viền hình VML — 03/12/2026

- Sửa nền và viền hình VML có tên màu thông dụng: trước đây `red` bị vẽ trắng và `blue` bị vẽ đen. Dùng chung bộ phân giải màu với bóng; test PDF kiểm tra màu nền đỏ và viền xanh đã thất bại trước sửa và đạt sau sửa. Viền ảnh VML vẫn cần kiểm tra riêng với tên màu.
- `go test -count=1 ./...`, `go vet ./...`, kiểm thử HTTP agreement, agreement visual và feature đạt; PDF mẫu tạo lại. Màu theme và bóng nhòe vẫn chưa được hỗ trợ đầy đủ.

## Màu viền ảnh VML — 03/12/2026

- Viền ảnh VML nay dùng cùng bộ phân giải tên màu và RGB với hình. Kiểm thử PDF xác nhận `red` thất bại trước sửa và đạt sau sửa, trong khi `#FF0000` tiếp tục đạt.
- `go test -count=1 ./...`, `go vet ./...` và các kiểm thử HTTP agreement, agreement visual, feature đạt; PDF mẫu được tạo lại. Màu theme và các hiệu ứng Word phức tạp vẫn cần hỗ trợ và kiểm chứng thêm.

## Thuộc tính đường kẻ VML — 03/12/2026

- Đường kẻ VML nay dùng màu và độ dày được khai báo, không vẽ nếu `stroked="f"`; trước đây luôn vẽ đường đen 0,5 pt. Đơn vị độ dày dùng chung bộ đọc VML (pt, in, mm, cm); giá trị không khai báo giữ mặc định cũ. Hai kiểm thử PDF tái hiện lỗi trước sửa và đạt sau sửa.
- `go test -count=1 ./...`, `go vet ./...`, các kiểm thử HTTP agreement, agreement visual và feature đạt; PDF mẫu được tạo lại. Nét đứt, đầu mũi tên, bóng đường kẻ và các hiệu ứng Word khác vẫn cần kiểm tra và hỗ trợ.

## Nét đứt VML — 03/12/2026

- Đọc `stroke dashstyle`, hỗ trợ các tên nét đứt thông dụng và dãy số chẵn, nhân độ dài theo độ dày viền như [tài liệu Microsoft](https://learn.microsoft.com/en-us/windows/win32/vml/msdn-online-vml-dashstyle-attribute); áp dụng cho đường và viền hình, sau đó khôi phục nét liền. Kiểm thử PDF kiểm tra kiểu `dash` và mẫu số tự chọn. Dấu chấm ngắn dùng xấp xỉ; end cap và mọi kiểu viền chưa được tái hiện đầy đủ.
- `go test -count=1 ./...`, `go vet ./...`, các kiểm thử HTTP agreement, agreement visual và feature đạt; PDF mẫu được tạo lại. Chưa đối chiếu nét đứt với Microsoft Word.

## Đầu nét và dấu chấm VML — 03/12/2026

- Đọc `stroke endcap` và áp dụng đầu nét `round`/`square`, khôi phục về đầu phẳng sau khi vẽ; với đầu tròn, chấm ngắn dùng đoạn bằng 0 để PDF tạo dấu chấm tròn, theo [mô tả VML](https://learn.microsoft.com/en-us/windows/win32/vml/msdn-online-vml-dashstyle-attribute). Test PDF kiểm tra đầu tròn, mẫu dấu chấm và khôi phục trạng thái.
- `go test -count=1 ./...`, `go vet ./...` và kiểm thử HTTP agreement, agreement visual, feature đạt; PDF mẫu tạo lại. Chưa so sánh đầu nét với Microsoft Word, và các hiệu ứng nét khác vẫn có giới hạn.
