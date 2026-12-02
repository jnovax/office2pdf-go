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

Dự án `/home/lamnh/projects/office2pdf` hiện **không phải Git repository**. Không tự xóa hoặc ghi đè các thay đổi hiện có khi tiếp tục.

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
