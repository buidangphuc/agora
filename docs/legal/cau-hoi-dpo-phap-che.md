# Câu hỏi gửi bộ phận pháp chế và người phụ trách bảo vệ dữ liệu cá nhân

Dự án: sàn thương mại điện tử Agora. Ngày viết: 25/12/2026.

## Phần 1. Tóm tắt

### Agora là gì

Agora là một sàn mua bán trực tuyến đang được xây dựng. Người mua xem sản phẩm, đặt hàng, thanh toán, trò chuyện với người bán và viết đánh giá. Người bán đăng sản phẩm, giao hàng và rút tiền bán hàng. Quản trị viên duyệt giấy tờ người bán, xử lý khiếu nại và khóa tài khoản vi phạm.

**Agora chưa mở cho công chúng và chưa có người dùng thật.** Mọi dữ liệu đang có là dữ liệu thử. Vì vậy các câu trả lời dưới đây có thể thay đổi cách hệ thống hoạt động trước khi dữ liệu của bất kỳ ai được thu thập.

### Chúng tôi cần gì

- Mỗi câu hỏi nêu: hệ thống hiện làm gì, các lựa chọn, đề xuất của chúng tôi, và chúng tôi làm gì trong lúc chờ. Cuối mỗi câu có ô **Trả lời** để trống.
- Phần 2 dành cho bộ phận pháp chế (mã PL). Phần 3 dành cho người phụ trách bảo vệ dữ liệu cá nhân (mã DL). Phần 4 là các bảng tra cứu.
- Đề xuất của chúng tôi chỉ là đề xuất về cách làm. Chúng tôi không khẳng định đề xuất đó đúng luật.
- Các nhận định pháp lý trong ghi chú nội bộ của chúng tôi chưa được người có chuyên môn kiểm tra. Ví dụ: ghi chú có nói phải đáp ứng yêu cầu của người dùng trong 72 giờ. Xin đừng coi con số đó là đã được xác nhận.

### Câu nào cần trả lời trước

| Mức | Ý nghĩa | Câu hỏi |
|---|---|---|
| **A** | Theo chúng tôi, không nên mở cho công chúng khi chưa có câu trả lời | PL-1, PL-2, PL-3, PL-4, DL-1, DL-3, DL-5, DL-10, DL-16 |
| **B** | Cần trước khi bật một chức năng cụ thể, hiện chưa bật | PL-5, PL-6, PL-7, PL-8 (dùng xu để trả tiền); DL-13 (dấu hiệu gian lận mới); DL-14 (gửi email thật); DL-17 (Google Analytics); DL-18 (trợ lý dùng mô hình ngôn ngữ thật) |
| **C** | Nên có trước khi mở; nếu chưa có, chúng tôi giữ cách làm hiện tại | DL-2, DL-4, DL-6, DL-7, DL-8, DL-9, DL-11, DL-12, DL-15, DL-19, DL-20, DL-21, DL-22, DL-23 |

Nếu anh/chị thấy một câu ở mức B hoặc C phải lên mức A, xin ghi vào ô trả lời của câu đó.

### Một số từ dùng trong tài liệu

| Từ | Nghĩa |
|---|---|
| Mã tài khoản | Chuỗi ký tự ngẫu nhiên hệ thống gán cho mỗi tài khoản. Tự nó không chứa tên hay số điện thoại, nhưng nối được các dữ liệu của cùng một người. |
| Mã khách | Chuỗi ngẫu nhiên lưu trong trình duyệt, dùng để nhận ra cùng một trình duyệt ở lần vào sau. |
| Mã phiên truy cập | Chuỗi ngẫu nhiên cho một lần mở thẻ (tab) trình duyệt, mất khi đóng thẻ đó. |
| Dấu băm | Chuỗi tính ra từ mã tài khoản bằng một khóa bí mật. Người không có khóa không tính ngược lại được. Người có khóa thì kiểm tra được một mã tài khoản cho trước có khớp hay không. |
| Cookie | Mẩu dữ liệu nhỏ trang web lưu trong trình duyệt. |
| Kho số liệu | Nơi lưu các lượt xem, nhấp, tìm kiếm và số liệu đơn hàng để làm báo cáo. |
| Xác minh danh tính (KYC) | Người bán gửi ảnh giấy tờ để được xác minh trước khi rút tiền. |
| Xu | Điểm thưởng của Agora. |

## Phần 2. Câu hỏi cho bộ phận pháp chế

### PL-1. Luật áp dụng và thời hạn đáp ứng yêu cầu của người dùng (mức A)

**Hiện nay**

- Người dùng tự tải dữ liệu của mình trên trang tài khoản và nhận tệp ngay (nội dung tệp: xem DL-15).
- Người dùng tự yêu cầu xóa tài khoản bằng cách nhập mật khẩu. Có 48 giờ để đổi ý. Hết 48 giờ, hệ thống tự xóa, chậm nhất khoảng một giờ sau.
- Yêu cầu xóa bị từ chối khi còn đơn hàng chưa xong, còn yêu cầu trả hàng đang mở, ví người bán còn tiền, hoặc còn yêu cầu rút tiền đang chờ.
- Nếu một trong các lý do đó phát sinh trong 48 giờ chờ, việc xóa được hoãn đến khi lý do hết. Thời gian hoãn không có giới hạn và hệ thống không báo cho người dùng biết là đang hoãn.
- Ví đang âm (người bán nợ sàn) hiện không chặn việc xóa.

**Câu hỏi**

1. Văn bản nào áp dụng cho Agora: Nghị định 13/2023/NĐ-CP, luật bảo vệ dữ liệu cá nhân năm 2026 (ghi chú của chúng tôi có nhắc cả hai, chưa được kiểm tra), hay văn bản khác?
2. Thời hạn để đáp ứng từng loại yêu cầu của người dùng (xem, sửa, xóa, rút lại đồng ý) là bao lâu, tính từ lúc nào?
3. Có được hoãn việc xóa vì còn đơn hàng, còn tiền hoặc còn nợ không? Nếu được, hoãn tối đa bao lâu và phải báo gì cho người dùng?

**Lựa chọn**

- (a) Giữ 48 giờ chờ và hoãn không giới hạn như hiện nay. Không phải sửa gì.
- (b) Giữ 48 giờ chờ, báo cho người dùng khi việc xóa bị hoãn và nêu lý do. Phải làm thêm thông báo.
- (c) Đặt một hạn cuối cho việc xóa dù còn nghĩa vụ. Phải quyết định xử lý thế nào với đơn hàng, tiền và nợ còn lại.

**Đề xuất:** (b), với thời hạn do anh/chị cho biết. **Trong lúc chờ:** giữ (a), chưa mở cho công chúng.

**Trả lời:**

&nbsp;

### PL-2. Bảy văn bản pháp lý, thông tin đơn vị vận hành và lời đồng ý khi gửi giấy tờ (mức A)

**Hiện nay**

- Trang web có sẵn bảy trang, nhưng phần nội dung chỉ ghi "Nội dung do bộ phận pháp chế cung cấp": Điều khoản sử dụng; Chính sách bảo mật; Quy chế hoạt động; Chính sách đổi trả và hoàn tiền; Hàng cấm kinh doanh; Giải quyết khiếu nại; Điều khoản người bán.
- Chân trang có bốn ô trống: tên đơn vị vận hành, mã số doanh nghiệp, địa chỉ, đăng ký với Bộ Công Thương.
- Khi đăng ký, người dùng đánh dấu đồng ý Điều khoản sử dụng và Chính sách bảo mật. Hệ thống lưu lần đồng ý kèm số phiên bản và thời gian. Khi có phiên bản mới, người dùng phải đồng ý lại.
- Khi gửi giấy tờ xác minh, người bán đánh dấu câu "Tôi đồng ý cho phép Agora xử lý giấy tờ để xác minh danh tính". Câu này do chúng tôi tự viết. Màn hình bắt buộc đánh dấu, nhưng **hệ thống không lưu lại việc đồng ý này**.

**Thông tin cho người soạn**

- Cookie và dữ liệu lưu trong trình duyệt: bảng 4.3 và 4.4.
- Google Analytics (dịch vụ thống kê của Google, hiện chưa bật) dùng để đo nguồn truy cập, hành trình mua hàng và doanh thu theo kênh: xem DL-17.
- Các mốc thời gian hệ thống đang áp dụng, mà văn bản cần khớp hoặc yêu cầu sửa:

| Việc | Hiện nay |
|---|---|
| Đơn trả tiền trực tuyến chưa thanh toán | Tự hủy sau 24 giờ |
| Đơn đã giao cho vận chuyển, người mua không xác nhận | Tự hoàn tất sau 7 ngày |
| Thời hạn yêu cầu trả hàng | 15 ngày kể từ khi đơn hoàn tất |
| Người bán không trả lời yêu cầu trả hàng | Tự chấp nhận sau 3 ngày |
| Hoàn tiền cho đơn trả tiền trực tuyến | Tự hoàn sau 3 ngày kể từ khi yêu cầu trả hàng được chấp nhận |
| Hoàn tiền cho đơn trả tiền mặt khi nhận hàng | Sàn không giữ khoản tiền này. Người bán tự trả ngoài hệ thống rồi đánh dấu đã trả. Người mua bấm "Đã nhận tiền" để xác nhận, hoặc "Chưa nhận được tiền" để khiếu nại lên Agora. |
| Khiếu nại lên Agora | Mở được khi người bán từ chối yêu cầu trả hàng, hoặc khi người mua chưa nhận được tiền mặt mà người bán phải trả |

**Cần từ anh/chị**

1. Nội dung bảy văn bản.
2. Bốn thông tin của đơn vị vận hành.
3. Lời đồng ý khi gửi giấy tờ xác minh, và cho biết có phải lưu bằng chứng đồng ý không.

**Lựa chọn về bằng chứng đồng ý:** (a) chỉ bắt buộc đánh dấu như hiện nay; (b) lưu nội dung, phiên bản và thời gian đồng ý như với Điều khoản sử dụng. Lựa chọn (b) cần sửa hệ thống một phần nhỏ.

**Đề xuất:** (b). **Trong lúc chờ:** giữ các ô trống, chưa mở cho công chúng.

**Trả lời:**

&nbsp;

### PL-3. Danh sách hàng cấm (mức A)

**Hiện nay:** Khi người bán đăng hoặc sửa tin, hệ thống so tiêu đề và mô tả với một danh sách từ. Tin có từ trong danh sách không bị xóa mà chuyển cho quản trị viên xem trước khi hiển thị. Danh sách chỉ có bảy mục do chúng tôi tự đặt: thuốc lá, ma túy, vũ khí, súng đạn, thuốc nổ, pháo nổ, chất cấm. Trang "Hàng cấm kinh doanh" đang để trống.

**Câu hỏi:** Danh sách đầy đủ hàng cấm và hàng kinh doanh có điều kiện là gì? Nhóm nào phải chặn ngay, nhóm nào được bán khi có giấy phép?

**Lựa chọn**

- (a) Một danh sách chung: mọi tin khớp đều chờ quản trị viên duyệt, như cách hiện nay.
- (b) Hai danh sách: nhóm cấm bị từ chối ngay, nhóm có điều kiện chờ duyệt. Phải làm thêm phần từ chối ngay và phần nộp giấy phép.

**Đề xuất:** (a) khi mở, với danh sách của anh/chị dùng chung cho cả bộ lọc và trang web. **Trong lúc chờ:** dùng bảy mục trên.

**Trả lời:**

&nbsp;

### PL-4. Thời hạn lưu dữ liệu giao dịch sau khi xóa tài khoản (mức A)

**Hiện nay:** Khi một tài khoản bị xóa, các dữ liệu sau vẫn còn, vẫn gắn mã tài khoản ban đầu và **không có thời hạn xóa**:

| Dữ liệu | Còn lại gì |
|---|---|
| Đơn hàng, yêu cầu trả hàng | Sản phẩm, số tiền, thời gian, mã người mua và người bán. Họ tên, số điện thoại, địa chỉ và lý do trả hàng đã bị thay bằng chữ "Đã xóa". |
| Thanh toán, hoàn tiền, sổ ví người bán | Số tiền, thời gian, mã tài khoản, lý do hoàn tiền, mã giao dịch ngân hàng của khoản hoàn bằng tay. Ghi chú của nhân viên trên khoản hoàn tiền của người mua đã xóa bị xóa. |
| Yêu cầu rút tiền | Số tiền, trạng thái, ngân hàng nào, mã chuyển khoản do hệ thống tạo, lý do từ chối hoặc không thành công (chọn từ danh sách có sẵn). Số tài khoản và tên chủ tài khoản ngân hàng đã bị xóa. |
| Điều chỉnh ví, khoản nợ của người bán | Số tiền, lý do, thời gian, mã tài khoản, mã đơn hàng. Không có mã giao dịch ngân hàng và không có ghi chú của nhân viên. |
| Danh sách tài khoản đã xóa của phần thanh toán | Mã tài khoản và thời điểm xóa, để không báo tin cho người đã xóa tài khoản và không cộng tiền vào ví của họ |
| Lịch sử đồng ý | Đồng ý hoặc từ chối việc gì, phiên bản nào, lúc nào |
| Tin nhắn | Cuộc trò chuyện và thời gian; nội dung và tên người gửi của người đã xóa đã bị thay |
| Giới thiệu bạn bè | Ai mời ai, mã mời, phần thưởng, đơn hàng liên quan. Ghi chú của quản trị viên khi duyệt thưởng bị xóa cùng tài khoản liên quan. |

**Câu hỏi**

1. Từng loại trên phải giữ, hoặc được giữ, tối đa bao nhiêu năm? Tính từ ngày giao dịch hay ngày xóa tài khoản?
2. Trong thời gian đó có được giữ mã tài khoản ban đầu không, hay phải thay bằng mã khác?
3. Tin nhắn và quan hệ giới thiệu bạn bè có được coi là chứng từ không? Nếu không, có được giữ sau khi xóa tài khoản không?
4. Ngân hàng có thể trả lại một khoản rút tiền sau khi người bán đã xóa tài khoản. Hiện số tiền đó nằm ở Agora, trong danh sách "Tiền trả về không có chủ", và không chi được. Agora phải giữ bao lâu, có phải tìm người nhận không, và sau đó được xử lý thế nào?

**Lựa chọn**

- (a) Giữ không thời hạn như hiện nay.
- (b) Mỗi loại có một thời hạn, hết hạn thì tự xóa. Phải làm thêm công việc xóa định kỳ cho từng loại.
- (c) Như (b), nhưng với tin nhắn và giới thiệu bạn bè thì xóa hoặc thay mã ngay khi xóa tài khoản.

**Đề xuất:** (b), số năm do anh/chị quyết định. Chúng tôi không tự đề xuất con số. **Trong lúc chờ:** giữ (a); tiền trả về không có chủ vẫn để riêng, không chi và không tính là doanh thu.

**Trả lời:**

&nbsp;

### PL-5. Thể lệ chương trình xu (mức B: trước khi cho dùng xu để trả tiền)

**Hiện nay:** Người mua điểm danh mỗi ngày nhận 200 xu. Mời bạn thành công nhận 10.000 xu. Cả hai cộng vào một số dư, và mỗi khoản có hạn dùng 12 tháng (PL-6). Xu **chưa dùng được** vào việc gì.

**Dự định đã được chủ dự án quyết định, đang xây dựng**

- 1 xu trừ được 1 đồng khi thanh toán. Sàn trả phần này, người bán vẫn nhận đủ tiền. Xu không đổi được thành tiền mặt.
- Chỉ tài khoản đã có ít nhất một đơn hoàn tất, trong đó có phần trả bằng tiền, mới được dùng xu.
- Khi hủy hoặc trả hàng, phần trả bằng xu được hoàn bằng xu, phần trả bằng tiền được hoàn bằng tiền.

**Câu hỏi**

1. Chương trình này cần thể lệ gì, và có phải thông báo hoặc đăng ký khuyến mại với cơ quan nhà nước không?
2. Xin cung cấp nội dung thể lệ để đăng trên trang web.
3. Có giới hạn nào về giá trị thưởng hoặc tỷ lệ giảm giá mà cách tính trên phải tuân theo không? Dự định hiện tại không giới hạn phần xu trong một đơn, nên có thể có đơn 0 đồng.

**Lựa chọn:** (a) theo dự định trên; (b) thêm giới hạn phần xu trong mỗi đơn hoặc giá trị thưởng mỗi người, nếu quy định đòi hỏi.

**Đề xuất:** (a), nếu anh/chị xác nhận được. **Trong lúc chờ:** không cho người dùng thật dùng xu để trả tiền.

**Trả lời:**

&nbsp;

### PL-6. Xu hết hạn sau 12 tháng và mất khi xóa tài khoản (mức B)

**Hiện nay:** Mỗi khoản xu hết hạn vào cuối ngày, 12 tháng sau ngày nhận. Trang "Xu của tôi" hiện ngày và số xu hết hạn gần nhất. Hệ thống không gửi thông báo trước khi hết hạn. Khi xóa tài khoản, số xu còn lại mất, và trang xóa tài khoản báo rõ số xu sẽ mất.

**Dự định:** Khi dùng xu, khoản cũ được dùng trước. Nếu xu đã hết hạn trong lúc đơn hàng đang xử lý rồi đơn bị hủy, xu được trả lại một lần với hạn 30 ngày.

**Câu hỏi:** Có được đặt thời hạn 12 tháng không? Có phải báo trước khi xu sắp hết hạn không, trước bao lâu và bằng cách nào? Người dùng mất xu khi tự xóa tài khoản có được không, hay phải cho dùng hết hoặc bồi hoàn?

**Lựa chọn**

- (a) Hiện ngày hết hạn trên trang tài khoản và cảnh báo khi xóa tài khoản, như hiện nay.
- (b) Như (a), thêm thông báo chủ động trước ngày hết hạn. Phải làm thêm thông báo.

**Đề xuất:** (a). **Trong lúc chờ:** chưa áp dụng thời hạn cho người dùng thật.

**Trả lời:**

&nbsp;

### PL-7. Lưu lịch sử xu bao lâu (mức B)

**Hiện nay:** Có sổ ghi từng lần nhận xu và từng lần xu hết hạn, cùng số ngày điểm danh liên tiếp. Sổ không có thời hạn khi tài khoản còn hoạt động, và bị xóa cùng tài khoản. Hồ sơ phần thưởng giới thiệu bạn bè lưu riêng và không bị xóa (xem PL-4).

**Dự định:** Sổ ghi thêm từng lần dùng và hoàn xu. Phần xu đã dùng trong một đơn hàng vẫn còn trên đơn hàng đó.

**Câu hỏi:** Sổ xu có được coi là chứng từ phải lưu không? Nếu có thì lưu bao lâu, kể cả sau khi xóa tài khoản? Nếu không, sổ của tài khoản đang hoạt động có cần thời hạn không?

**Lựa chọn:** (a) xóa sổ cùng tài khoản, như hiện nay; (b) giữ sổ theo thời hạn của đơn hàng ở PL-4.

**Đề xuất:** (a), trừ khi sổ xu phải lưu như chứng từ. **Trong lúc chờ:** giữ cách làm hiện nay.

**Trả lời:**

&nbsp;

### PL-8. Thuế và chứng từ của phần giảm giá do sàn trả (mức B)

**Hiện nay:** Sàn có mã giảm giá do sàn tài trợ. Với đơn trả tiền trực tuyến, người mua trả số tiền đã giảm, còn ví người bán được cộng cả phần giảm đó. Hệ thống không xuất hóa đơn và không tính thuế cho phần này. Tiền trong hệ thống hiện là tiền thử.

**Dự định:** Xu dùng khi thanh toán cũng do sàn trả theo cách tương tự.

**Câu hỏi**

1. Phần sàn trả thay người mua được coi là gì về thuế: khuyến mại, giảm giá, hay khoản hỗ trợ người bán?
2. Hóa đơn của người bán ghi giá trước hay sau phần giảm này?
3. Sàn phải lưu hoặc xuất chứng từ gì? Có nghĩa vụ khấu trừ thuế của người bán hoặc của người nhận thưởng không?

**Lựa chọn:** phụ thuộc câu trả lời; hệ thống đã tách riêng phần mã giảm giá do sàn trả trên từng đơn, nên có thể lập báo cáo riêng.

**Đề xuất:** không có, chúng tôi cần ý kiến của anh/chị và kế toán. **Trong lúc chờ:** không dùng tiền thật.

**Trả lời:**

&nbsp;

## Phần 3. Câu hỏi cho người phụ trách bảo vệ dữ liệu cá nhân

### Nhóm 1. Đồng ý và theo dõi hành vi

#### DL-1. Dữ liệu của người đã từ chối hoặc chưa trả lời (mức A)

**Hiện nay**

- Lần đầu vào trang của người mua, một khung hỏi ba việc: phân tích, tiếp thị, cá nhân hóa. Các ô không đánh dấu sẵn. Có nút "Từ chối tất cả".
- Khi người dùng từ chối hoặc chưa trả lời, **hệ thống của Agora vẫn ghi các lượt xem, nhấp, tìm kiếm, thêm vào giỏ và các bước đặt hàng**, kèm ghi chú là không đồng ý. Dữ liệu này không gửi cho Google và không dùng để gợi ý riêng cho người đó, nhưng vẫn được cộng vào số liệu chung về độ phổ biến của sản phẩm.
- Mỗi lượt ghi gồm: trang đang xem, trang trước đó, sản phẩm, từ khóa tìm kiếm (email, số điện thoại và dãy số dài được che), mã khách, mã phiên truy cập, thời gian. Nếu người đó đang đăng nhập, bản ghi có cả **mã tài khoản**.
- Trình duyệt lưu mã khách không thời hạn và lưu mã phiên đến khi đóng thẻ trình duyệt. Hai mã này được tạo mà không hỏi, kể cả khi đã từ chối.
- Báo cáo cho quản trị viên tính cả các bản ghi này. Một số báo cáo theo dõi từng tài khoản rồi mới cộng lại, ví dụ tỷ lệ người quay lại sau 1, 7, 30 ngày. Lượt xem trước khi đăng nhập cũng được nối với tài khoản nếu cùng mã khách.

**Câu hỏi:** Có được tiếp tục thu thập như vậy khi người dùng từ chối hoặc chưa trả lời không? Nếu được, dữ liệu nào phải bỏ?

**Lựa chọn**

- (a) Giữ như hiện nay.
- (b) Vẫn đếm lượt xem và nhấp, nhưng không lưu mã tài khoản, mã khách và mã phiên của người chưa đồng ý; không tạo hai mã trong trình duyệt. Chúng tôi vẫn biết tổng số lượt, nhưng không còn biết số người và tỷ lệ quay lại của nhóm này.
- (c) Không ghi gì khi chưa đồng ý. Mọi báo cáo chỉ còn phản ánh nhóm đã đồng ý.

**Đề xuất:** (b). **Trong lúc chờ:** giữ (a) với dữ liệu thử, chưa mở cho công chúng.

**Trả lời:**

&nbsp;

#### DL-2. Rút lại đồng ý (mức C)

**Hiện nay:** Người dùng đổi lựa chọn bất cứ lúc nào qua liên kết "Cài đặt cookie". Lựa chọn mới áp dụng từ lúc đó. Dữ liệu đã thu trước đó **không bị xóa**, mà ở lại đến hết thời hạn 13 tháng hoặc đến khi xóa tài khoản. Khi rút đồng ý cá nhân hóa, các lần tính gợi ý sau đó không dùng dữ liệu cũ nữa. Khi rút đồng ý phân tích, đánh giá "hữu ích" hoặc "không hữu ích" của người đó về trợ lý mua sắm được xóa trong lần quét hằng ngày. Cookie do Google đặt (nếu đã bật) không bị chúng tôi xóa khỏi trình duyệt.

**Câu hỏi:** Chỉ ngừng dùng từ lúc rút lại đã đủ chưa, hay phải xóa dữ liệu thu trước đó và cookie của Google?

**Lựa chọn**

- (a) Giữ như hiện nay.
- (b) Giữ dữ liệu cũ nhưng gỡ mã tài khoản và mã khách, đồng thời xóa cookie của Google.
- (c) Xóa hẳn dữ liệu cũ. Báo cáo của các tháng trước sẽ thay đổi mỗi khi có người rút lại.

**Đề xuất:** (b). **Trong lúc chờ:** giữ (a).

**Trả lời:**

&nbsp;

#### DL-3. Cookie và dữ liệu trình duyệt được đặt mà không hỏi (mức A)

**Hiện nay:** Bảng 4.3 và 4.4 liệt kê toàn bộ. Ngoài cookie của Google, tất cả đều được đặt mà không hỏi. Có bốn nhóm:

- Đăng nhập: cookie phiên 1 giờ và cookie duy trì đăng nhập 30 ngày (người mua và người bán); 30 phút và 8 giờ (quản trị viên).
- Ghi nhớ lựa chọn: lựa chọn đồng ý 180 ngày; đã đóng lời chào hoặc danh sách việc cần làm 14 ngày; đã kiểm tra phiên bản điều khoản; thanh bên của trang người bán đang mở hay thu gọn.
- Mã mời của bạn bè: 7 ngày, đặt khi mở liên kết mời.
- Đo lường: tín hiệu vừa đăng nhập hoặc vừa đăng ký, 60 giây; mã khách, không thời hạn; mã phiên, đến khi đóng thẻ trình duyệt.

**Câu hỏi:** Nhóm nào được coi là thật sự cần thiết để trang hoạt động nên không phải hỏi? Trang của người bán và quản trị viên hiện không có khung hỏi cookie; như vậy có được không?

**Lựa chọn**

- (a) Coi cả bốn nhóm là cần thiết.
- (b) Chỉ coi ba nhóm đầu là cần thiết. Nhóm đo lường chỉ được đặt sau khi đồng ý phân tích.
- (c) Như (b), và cookie mã mời cũng phải hỏi. Người chưa đồng ý mà đăng ký sau có thể không được tính là được mời.

**Đề xuất:** (b), khớp với đề xuất ở DL-1. **Trong lúc chờ:** giữ như hiện nay.

**Trả lời:**

&nbsp;

#### DL-4. Dùng thành phố của người mua để hiện phí giao hàng (mức C)

**Hiện nay:** Khi người mua đã đăng nhập mở một sản phẩm, trang đọc địa chỉ mặc định, lấy tên thành phố để tính và hiện phí giao hàng cùng ngày nhận dự kiến. Kết quả chỉ hiện cho chính người đó, không lưu thêm. Người chưa đăng nhập hoặc chưa có địa chỉ chỉ thấy khoảng phí chung.

**Câu hỏi:** Có cần thông báo riêng cho việc này không, hay một câu trong Chính sách bảo mật là đủ?

**Lựa chọn:** (a) một câu trong Chính sách bảo mật; (b) một dòng giải thích ngay cạnh phí giao hàng; (c) chỉ hiện khi người mua bấm xem.

**Đề xuất:** (a). **Trong lúc chờ:** giữ như hiện nay.

**Trả lời:**

&nbsp;

### Nhóm 2. Xóa dữ liệu

#### DL-5. Xóa tài khoản: từng nơi xử lý khác nhau (mức A)

**Hiện nay:** Sau 48 giờ chờ, hệ thống xử lý như sau.

| Cách xử lý | Dữ liệu |
|---|---|
| **Xóa hẳn** | Email, số điện thoại đăng nhập, tên hiển thị, mật khẩu, sổ địa chỉ, phiên đăng nhập, lịch sử đăng nhập; giỏ hàng; thông báo; sản phẩm yêu thích, bộ sưu tập, shop theo dõi, lịch sử xem, mã giảm giá đã lưu, điểm danh và xu; báo cáo vi phạm do người đó gửi; tìm kiếm đã lưu; giấy tờ xác minh; tin đăng và trang shop; mã mời; gợi ý sản phẩm; hội thoại tạm với trợ lý |
| **Thay mã tài khoản bằng một tên ngẫu nhiên** | Lượt xem, nhấp, tìm kiếm và số liệu đơn hàng trong kho số liệu |
| **Thay mã tài khoản bằng chữ chung "erased" (đã xóa)** | Đánh giá, câu hỏi, câu trả lời: **nội dung, số sao và liên kết ảnh vẫn hiển thị**. Khiếu nại: nếu người đó là bên khiếu nại thì lý do và bằng chứng bị xóa; phần kết luận do quản trị viên viết cũng bị xóa, kể cả khi người đó là bên bị khiếu nại. |
| **Xóa nội dung, giữ mã tài khoản ban đầu** | Ghi chú tự do của nhân viên về người đó trong khiếu nại, báo cáo tin đăng, duyệt thưởng, vận chuyển, hoàn tiền và nhật ký quản trị (mã người gửi báo cáo trong nhật ký: xem DL-19). Tin nhắn: nội dung và tên người gửi bị thay, cuộc trò chuyện còn. Đơn hàng, trả hàng, rút tiền: xem PL-4. |
| **Giữ nguyên mã tài khoản ban đầu** | Thanh toán, sổ ví, mã giảm giá và lần dùng, gói dịch vụ người bán, chiến dịch quảng cáo, lịch sử đồng ý, quan hệ giới thiệu và phần thưởng, nhật ký quản trị (DL-19). Hồ sơ tài khoản còn một bản ghi không có tên, gồm mã tài khoản, ngày tạo, phiên bản điều khoản người bán đã đồng ý. |

Ngoài ra:

- Sáu nơi giữ một **dấu băm** của tài khoản đã xóa, không thời hạn, để dữ liệu đến muộn không làm tài khoản xuất hiện trở lại.
- Phần tin đăng giữ **mã băm không có khóa** của tài khoản đã xóa trong 14 ngày rồi xóa, để một phiên đăng nhập còn hạn không tạo được tin đăng, gói sản phẩm hoặc trang shop mới. Vì không có khóa, người đã biết một mã tài khoản có thể kiểm tra mã đó có trong danh sách đã xóa hay không.
- Để người bán chỉ trả tiền một lần cho mỗi người nhấp vào một quảng cáo trong ngày, hệ thống lưu **mã băm không có khóa** của người nhấp cùng chiến dịch, tối đa 3 ngày. Mã này không bị xóa cùng tài khoản mà tự hết sau 3 ngày. Người đã biết một mã tài khoản có thể kiểm tra người đó đã nhấp hay chưa.
- Mã giảm giá và chương trình giảm giá chớp nhoáng của **shop đã xóa** được dừng cùng lúc với tài khoản, và người mua đã lưu mã giảm giá đó không còn thấy nó. Bản ghi vẫn giữ mã tài khoản của người bán; ai biết mã giảm giá vẫn tra ra được.
- Hiện chưa có **bản sao lưu** cơ sở dữ liệu nào. Chưa có môi trường nào chạy với dữ liệu thật.

**Câu hỏi**

1. Mỗi cách xử lý trên có được coi là xóa hoặc khử nhận dạng không? Đặc biệt là các dòng còn giữ mã tài khoản ban đầu.
2. Nội dung đánh giá, câu hỏi và câu trả lời có được giữ không, khi nội dung có thể tự nó chứa thông tin cá nhân?
3. Dấu băm được giữ bao lâu? Căn cứ để giữ là gì? Với mã băm không có khóa của phần tin đăng, 14 ngày có phù hợp không, và có cần dùng khóa bí mật không? Câu hỏi tương tự cho mã băm của lượt nhấp quảng cáo, giữ tối đa 3 ngày.

**Lựa chọn**

- (a) Giữ như hiện nay.
- (b) Thay mã tài khoản ban đầu bằng một mã ngẫu nhiên ở mọi nơi còn giữ, trừ dữ liệu mà pháp chế yêu cầu giữ (PL-4). Phải sửa nhiều phần, và sau đó không tra lại được giao dịch theo người.
- (c) Như (b), và ẩn hoặc xóa nội dung đánh giá, câu hỏi, câu trả lời của người đã xóa.

**Đề xuất:** (b) cho tin nhắn, mã giảm giá, gói dịch vụ, quảng cáo và giới thiệu bạn bè; phần tiền và đơn hàng theo PL-4; giữ nội dung đánh giá. **Trong lúc chờ:** giữ (a).

**Trả lời:**

&nbsp;

#### DL-6. Ảnh sản phẩm của người bán đã xóa tài khoản (mức C)

**Hiện nay:** Khi người bán xóa tài khoản, tin đăng và trang shop bị xóa, nhưng **tệp ảnh vẫn nằm trong kho lưu trữ**. Ai còn giữ địa chỉ của ảnh vẫn mở được. Đơn hàng cũ của người mua dùng lại ảnh này.

**Câu hỏi:** Có phải xóa ảnh không? Ảnh có thể chụp cả người, nhà hoặc số điện thoại.

**Lựa chọn**

- (a) Giữ ảnh.
- (b) Xóa ảnh khi xóa người bán. Đơn hàng cũ của người mua sẽ mất hình.
- (c) Xóa ảnh, nhưng giữ một ảnh nhỏ cho mỗi sản phẩm đã bán để người mua nhận ra đơn hàng.

**Đề xuất:** (b). **Trong lúc chờ:** giữ (a).

**Trả lời:**

&nbsp;

#### DL-7. Dữ liệu gợi ý có thể còn đến 48 giờ sau khi xóa (mức C)

**Hiện nay:** Khi xóa tài khoản, danh sách gợi ý của người đó bị xóa ngay. Riêng một số đặc điểm tóm tắt dùng để gợi ý (ví dụ nhóm hàng hay xem) được dọn trong lần tính hằng ngày kế tiếp. Nếu lần tính đó bị hệ thống tự dừng vì số liệu bất thường, các đặc điểm này còn tối đa 48 giờ kể từ lần ghi cuối rồi tự hết hạn.

**Câu hỏi:** Độ trễ tối đa 48 giờ này có chấp nhận được không?

**Lựa chọn:** (a) giữ như hiện nay; (b) xóa ngay khi xóa tài khoản, cần sửa một phần nhỏ.

**Đề xuất:** (a), nếu thời hạn ở PL-1 cho phép. **Trong lúc chờ:** giữ (a).

**Trả lời:**

&nbsp;

#### DL-8. Tệp dữ liệu dùng để huấn luyện hệ thống gợi ý (mức C)

**Hiện nay:** Mỗi ngày hệ thống lập các tệp từ dữ liệu của người **đã đồng ý cá nhân hóa**: ai quan tâm sản phẩm nào, mức độ bao nhiêu. Tệp mới không có người đã xóa tài khoản. **Tệp cũ vẫn giữ mã tài khoản ban đầu và không có thời hạn xóa.** Bản thân mô hình sau khi huấn luyện chỉ chứa dữ liệu về sản phẩm, không chứa mã người dùng.

**Câu hỏi:** Tệp cũ có được giữ sau khi người dùng xóa tài khoản hoặc rút đồng ý không? Nếu được thì bao lâu?

**Lựa chọn**

- (a) Giữ không thời hạn.
- (b) Tự xóa tệp quá một thời hạn anh/chị chọn. Đơn giản, nhưng dữ liệu của người đã xóa còn đến hết hạn đó.
- (c) Sửa mọi tệp cũ mỗi khi có người xóa tài khoản. Phức tạp, và không còn lặp lại được đúng kết quả cũ.

**Đề xuất:** (b). **Trong lúc chờ:** giữ (a) với dữ liệu thử.

**Trả lời:**

&nbsp;

#### DL-9. Đánh giá đã bị quản trị viên ẩn vẫn còn trong tệp huấn luyện cũ (mức C)

**Hiện nay:** Hệ thống gợi ý dùng số sao của đánh giá, không dùng nội dung chữ. Khi quản trị viên ẩn một đánh giá, các tệp lập sau đó không còn dùng đánh giá này. Tệp lập trước đó vẫn còn.

**Câu hỏi:** Có thể để số sao đó trong tệp cũ cho đến khi tệp bị xóa theo DL-8 không?

**Lựa chọn:** (a) để đến lần lập tệp kế tiếp, tệp cũ theo DL-8; (b) sửa cả tệp cũ.

**Đề xuất:** (a). **Trong lúc chờ:** giữ (a).

**Trả lời:**

&nbsp;

### Nhóm 3. Thời hạn lưu và căn cứ lưu

#### DL-10. Thời hạn lưu của từng loại dữ liệu (mức A)

**Hiện nay:** Bảng 4.2 ghi thời hạn đang áp dụng. Các con số do chúng tôi tự chọn. Một số loại **chưa có thời hạn**, trong đó gói dịch vụ người bán đã hết hạn: chúng tôi từng dự kiến 12 tháng.

**Câu hỏi**

1. Từng thời hạn trong bảng 4.2 có phù hợp không? Nếu không, xin ghi con số thay thế.
2. Các dòng "chưa có thời hạn" cần thời hạn bao lâu?

**Lựa chọn:** (a) giữ các con số hiện có và thêm thời hạn cho các dòng còn thiếu; (b) thay bằng con số của anh/chị. Đổi con số đã có là việc nhỏ. Thêm thời hạn mới cho một loại dữ liệu là việc lớn hơn.

**Đề xuất:** (a). **Trong lúc chờ:** giữ như bảng 4.2.

**Trả lời:**

&nbsp;

#### DL-11. Bản ghi lỗi có thể chứa dữ liệu cá nhân (mức C)

**Hiện nay:** Các phần của hệ thống gửi thông tin cho nhau. Bản ghi nào không xử lý được thì chuyển sang một nơi riêng để kỹ thuật xem lại, và tự xóa sau 7 ngày. Bản ghi được giữ gần như nguyên trạng, nên có thể có mã người mua, đơn hàng hoặc lượt xem. Mã của Google được gỡ nếu người dùng không đồng ý. Riêng thông tin chưa gửi đi được thì nằm lại trong cơ sở dữ liệu đến khi có người xử lý, không có thời hạn.

**Câu hỏi:** Giữ như vậy trong 7 ngày có được không? Có cần thời hạn cho loại chưa gửi đi được không?

**Lựa chọn:** (a) giữ như hiện nay; (b) che mã người dùng trước khi lưu, khi đó khó sửa lỗi và khó gửi lại hơn; (c) rút ngắn 7 ngày.

**Đề xuất:** (a). **Trong lúc chờ:** giữ (a).

**Trả lời:**

&nbsp;

#### DL-12. Dữ liệu giới thiệu bạn bè và mã giảm giá cá nhân (mức C)

**Hiện nay:** Để trả thưởng đúng và hạn chế gian lận, hệ thống lưu: ai mời ai, mã mời đã dùng, phần thưởng, và mã giảm giá cá nhân thuộc về ai. Hệ thống cũng lưu ngày đăng ký và ngày hoàn tất đơn đầu tiên của **mọi** tài khoản, kể cả người không được ai mời.

Phần thưởng có dấu hiệu bất thường (xem DL-13) bị giữ lại. Quản trị viên xem mã tài khoản của người mời và người được mời, đơn hàng, shop, giá trị đơn và dấu hiệu, rồi quyết định trả hoặc hủy và có thể viết ghi chú.

Mã mời cũng đi kèm thông tin đăng ký gửi giữa các phần của hệ thống. Có giới hạn: chỉ tính khi nhập mã trong 7 ngày đầu, tối đa 5 thưởng mỗi ngày và 50 thưởng cho cả đời tài khoản. Sau khi một trong hai người xóa tài khoản, quan hệ mời và phần thưởng vẫn còn. Link mời của người đã xóa cũng còn, kèm mã mời, dù mã không dùng được nữa; qua quan hệ mời, mã này vẫn dẫn về mã tài khoản cũ.

**Câu hỏi:** Căn cứ nào cho phép lưu các dữ liệu này để chống gian lận? Người mời thấy số người đã mời và từng khoản thưởng, không thấy tên, nhưng có thể đoán ra ai đã mua hàng. Có phải báo trước cho người được mời không? Link mời của người đã xóa tài khoản có phải xóa không?

**Lựa chọn:** (a) giữ và nêu rõ trong Chính sách bảo mật; (b) như (a) và thêm một câu ngay trên màn hình đăng ký có mã mời; (c) chỉ giữ đến khi thưởng được trả, khi đó giới hạn trọn đời khó áp dụng.

**Đề xuất:** (b). **Trong lúc chờ:** giữ như hiện nay.

**Trả lời:**

&nbsp;

#### DL-13. Dùng địa chỉ hoặc thiết bị chung làm dấu hiệu gian lận (mức B: trước khi làm chức năng)

**Hiện nay:** Hệ thống **không** so sánh địa chỉ giao hàng, thiết bị, số điện thoại hay địa chỉ mạng (IP) giữa các tài khoản. Phần kiểm tra thưởng giới thiệu chỉ dùng bốn dấu hiệu từ dữ liệu đã có: mua ở shop của chính người mời; từ 3 người được mời trở lên cùng mua một shop; từ 5 người được mời trở lên đăng ký trong 24 giờ; giá trị đơn thấp hơn phần thưởng. Trường hợp nghi ngờ do quản trị viên quyết định.

**Câu hỏi:** Có được dùng việc hai tài khoản trùng địa chỉ giao hàng, thiết bị, số điện thoại hoặc địa chỉ mạng làm dấu hiệu nghi ngờ không? Người trong một gia đình cũng thường trùng các thông tin này.

**Lựa chọn**

- (a) Không dùng.
- (b) Chỉ dùng câu trả lời "có trùng" hoặc "không trùng"; không hiển thị giá trị cho quản trị viên và không tự động phạt.
- (c) Cho quản trị viên xem cả giá trị trùng.

**Đề xuất:** (b). **Trong lúc chờ:** giữ (a).

**Trả lời:**

&nbsp;

#### DL-14. Số điện thoại và email của tài khoản (mức B: trước khi gửi email thật)

**Hiện nay:** Màn hình đăng ký yêu cầu số điện thoại di động và email; tên hiển thị thì tùy chọn. Người dùng đăng nhập bằng số điện thoại hoặc bằng email đã xác nhận. **Số điện thoại không được kiểm tra** xem có đúng là của người đăng ký không. Email dùng cho đăng nhập, xác nhận địa chỉ (liên kết có hạn 24 giờ) và đặt lại mật khẩu (liên kết có hạn 15 phút). Chưa kết nối dịch vụ gửi email thật: thư thử được lưu trong hệ thống 24 giờ rồi xóa. Số điện thoại, email và tên hiển thị bị xóa khi xóa tài khoản và có trong tệp tải dữ liệu.

**Câu hỏi**

1. Căn cứ nào cho việc bắt buộc cả số điện thoại và email, và phải viết gì trong Chính sách bảo mật?
2. Khi chọn dịch vụ gửi email, nhất là dịch vụ đặt ở nước ngoài, cần điều kiện gì?
3. Có phải xác nhận số điện thoại là của người đăng ký không? Nếu ai đó đăng ký bằng số của người khác thì xử lý thế nào?

**Lựa chọn:** (a) chỉ dùng số điện thoại và email cho các việc trên, thư quảng cáo hoặc nhắc nhở phải hỏi đồng ý riêng; (b) như (a) nhưng email không bắt buộc, khi đó người không có email không tự lấy lại được mật khẩu; (c) như (a), và xác nhận số điện thoại bằng tin nhắn, cần thuê dịch vụ gửi tin.

**Đề xuất:** (a), và làm (c) nếu anh/chị yêu cầu. **Trong lúc chờ:** không gửi email thật.

**Trả lời:**

&nbsp;

#### DL-15. Người dùng tải dữ liệu của mình (mức C)

**Hiện nay**

- Tệp tải về có: thông tin tài khoản, số điện thoại, email, tên hiển thị, sổ địa chỉ, phiên đăng nhập, lịch sử đăng nhập, lịch sử đồng ý, trạng thái yêu cầu xóa.
- Tệp **không có**: đơn hàng, tin nhắn, đánh giá, lượt xem, giấy tờ xác minh, ví và rút tiền, giới thiệu bạn bè, xu.
- Việc tải không được ghi vào nhật ký quản trị. Nhật ký kỹ thuật chỉ có số lượng bản ghi, không có nội dung.
- Người đã đăng nhập tải được ngay, không phải nhập lại mật khẩu.

**Câu hỏi:** Có phải lưu bằng chứng mỗi lần người dùng tải dữ liệu không? Tệp có phải gồm cả các dữ liệu đang thiếu không?

**Lựa chọn:** (a) giữ như hiện nay; (b) ghi lại ai đã tải và lúc nào; (c) như (b) và bổ sung các dữ liệu còn thiếu, đây là việc lớn vì dữ liệu nằm ở nhiều phần.

**Đề xuất:** (b), và làm (c) nếu anh/chị yêu cầu. **Trong lúc chờ:** giữ (a).

**Trả lời:**

&nbsp;

### Nhóm 4. Giấy tờ xác minh danh tính

#### DL-16. Lưu giấy tờ của người bán (mức A)

**Hiện nay**

- Người bán gửi ảnh căn cước, hộ chiếu hoặc giấy phép kinh doanh. Quản trị viên xem và quyết định bằng tay. Không gửi cho bên thứ ba. Người bán phải được xác minh mới rút được tiền.
- Hồ sơ **được chấp nhận**: giữ suốt thời gian tài khoản tồn tại, xóa cùng tài khoản.
- Hồ sơ **bị từ chối hoặc đã được thay bằng hồ sơ mới**: tệp ảnh bị xóa sau 90 ngày. Thông tin về lần gửi (loại giấy tờ, kết quả, lý do từ chối, ngày) vẫn còn đến khi xóa tài khoản.
- Hồ sơ **chưa ai duyệt**: không có thời hạn.
- Mỗi lần quản trị viên mở giấy tờ, hệ thống ghi nhật ký trước rồi mới tạo liên kết xem, liên kết hết hạn sau 5 phút.

**Câu hỏi**

1. Sau khi xác minh xong, có cần tiếp tục giữ ảnh giấy tờ không, hay chỉ giữ kết quả?
2. Ngược lại, có nghĩa vụ nào buộc giữ giấy tờ **lâu hơn** thời gian tài khoản tồn tại không?
3. 90 ngày cho hồ sơ bị từ chối có phù hợp không? Hồ sơ chưa duyệt cần thời hạn không?

**Lựa chọn**

- (a) Giữ như hiện nay.
- (b) Xóa ảnh một thời gian sau khi chấp nhận, chỉ giữ kết quả, loại giấy tờ và ngày. Khi có tranh chấp sẽ không xem lại được giấy tờ.
- (c) Giữ thêm một thời gian sau khi xóa tài khoản, nếu luật yêu cầu.

**Đề xuất:** (a) cho đến khi có câu trả lời về nghĩa vụ lưu. **Trong lúc chờ:** không nhận giấy tờ thật.

**Trả lời:**

&nbsp;

### Nhóm 5. Gửi dữ liệu cho bên ngoài và ra nước ngoài

#### DL-17. Google Analytics (mức B: trước khi bật)

**Hiện nay:** Chưa bật; chưa có khóa kết nối nào. Khi bật, dữ liệu chỉ gửi cho Google nếu người mua **đồng ý phân tích**, và gồm:

- Từ trình duyệt: trang đang xem, sản phẩm, giá, từ khóa tìm kiếm đã che email và số điện thoại, mã do Google đặt trong trình duyệt. Nếu đã đăng nhập thì có thêm một mã thay cho mã tài khoản, luôn giống nhau cho cùng một người.
- Từ máy chủ của chúng tôi, khi đơn đã thanh toán: mã đơn, tổng tiền, sản phẩm, số lượng, thời gian, mã do Google đặt.

Nếu người mua đồng ý cả mục tiếp thị, hệ thống cũng cho phép Google dùng dữ liệu cho quảng cáo. Không gửi họ tên, email, số điện thoại, địa chỉ. Khung hỏi đồng ý hiện **không nêu tên Google** và không nói dữ liệu ra nước ngoài.

Khi người mua rút lại đồng ý, trình duyệt ngừng gửi ngay. Máy chủ chỉ biết khi nhận được lượt xem kế tiếp, nên một đơn thanh toán ngay sau lúc rút lại vẫn có thể được gửi. Khi xóa tài khoản, chúng tôi xóa phần liên kết với mã của Google ở phía mình, nhưng **không yêu cầu Google xóa** dữ liệu đã nhận.

**Câu hỏi**

1. Có được gửi các dữ liệu này cho Google ở ngoài Việt Nam không, và cần thủ tục gì trước?
2. Khung hỏi đồng ý phải ghi gì về Google và việc chuyển ra nước ngoài?
3. Độ trễ khi rút lại đồng ý có chấp nhận được không? Có phải yêu cầu Google xóa khi người dùng xóa tài khoản không?

**Lựa chọn**

- (a) Bật đủ như thiết kế.
- (b) Bật, nhưng không gửi mã thay cho mã tài khoản và không gửi đơn hàng từ máy chủ. Báo cáo doanh thu theo kênh sẽ kém đầy đủ.
- (c) Không dùng Google Analytics, chỉ dùng số liệu của Agora.

**Đề xuất:** (a), sau khi sửa lời hỏi đồng ý theo ý kiến của anh/chị. **Trong lúc chờ:** không bật.

**Trả lời:**

&nbsp;

#### DL-18. Trợ lý mua sắm và việc chấm chất lượng câu trả lời (mức B: trước khi dùng mô hình ngôn ngữ thật)

**Hiện nay**

- Trang có trợ lý trả lời câu hỏi mua sắm, và người bán có chức năng gợi ý câu trả lời cho tin nhắn của người mua. Hiện câu trả lời do phần mềm giả lập tạo ra, không gửi đi đâu. Khi dùng mô hình ngôn ngữ thật, câu hỏi hoặc tin nhắn của người mua sẽ được gửi cho nhà cung cấp mô hình. **Chưa chọn nhà cung cấp**, nên chưa biết dữ liệu có ra nước ngoài không.
- Trước khi gửi, hệ thống che email, số điện thoại, số thẻ và số giấy tờ. Số giấy tờ chỉ được che khi có từ như "CCCD" đứng trước. Tên người và địa chỉ không được che.
- Hội thoại dùng để trả lời tiếp được giữ 30 phút.
- Để kiểm tra chất lượng, câu hỏi và câu trả lời đã che được lưu vào một công cụ theo dõi do chúng tôi tự vận hành, gắn dấu băm thay cho mã tài khoản. Chúng tôi chưa đặt thời hạn xóa cho công cụ này, và việc xóa tài khoản chưa xóa hội thoại trong đó.
- Nhân viên có thể đọc và chấm điểm một số hội thoại. Điểm chấm trên hội thoại thật được giữ 90 ngày. Hệ thống tính độ tin cậy của từng người chấm và dùng một bí danh thay tên họ trong báo cáo.
- Người mua bấm "hữu ích" hoặc "không hữu ích": chỉ lưu khi đã đồng ý phân tích.

**Câu hỏi**

1. Cần thông báo hoặc xin đồng ý gì trước khi gửi câu hỏi và tin nhắn của người mua cho nhà cung cấp mô hình, trong nước hoặc nước ngoài?
2. Nhân viên có được đọc hội thoại thật để chấm điểm không? Người mua phải được báo thế nào?
3. Giữ hội thoại và điểm chấm bao lâu? 90 ngày có phù hợp không?
4. Việc chấm độ tin cậy của từng nhân viên cần thông báo gì cho họ?

**Lựa chọn**

- (a) Theo thiết kế trên, thêm thời hạn 90 ngày cho hội thoại trong công cụ theo dõi và xóa cả khi người dùng xóa tài khoản.
- (b) Chỉ chấm điểm trên hội thoại mẫu do chúng tôi viết. An toàn hơn, nhưng khó biết chất lượng thật.
- (c) Chỉ lưu và chấm hội thoại của người đã đồng ý riêng.

**Đề xuất:** (a). **Trong lúc chờ:** dùng phần mềm giả lập, chỉ chấm hội thoại mẫu.

**Trả lời:**

&nbsp;

### Nhóm 6. Nhân viên và người bán xem dữ liệu

#### DL-19. Nhật ký thao tác của quản trị viên (mức C)

**Hiện nay:** Các thao tác quan trọng của quản trị viên được ghi lại: ai làm, làm gì, với tài khoản hoặc đơn hàng nào, lúc nào. Ví dụ: khóa tài khoản, xem giấy tờ, hoàn tiền, ẩn đánh giá, xử lý khiếu nại. Một số bản ghi có **lý do viết tự do**, có thể nhắc đến thông tin cá nhân. Chỉ quản trị viên đọc được. Nhật ký **không bị xóa khi tài khoản liên quan bị xóa và không có thời hạn**; riêng phần viết tự do về tài khoản đó bị xóa, còn người làm, thao tác, đối tượng, thời gian và mã lý do vẫn giữ. Khi quản trị viên xử lý một báo cáo tin đăng, nhật ký lưu thêm mã tài khoản người gửi báo cáo, chỉ để xóa phần viết tự do khi người đó xóa tài khoản. Mã này không hiển thị cho ai, kể cả quản trị viên, được gỡ khi người gửi xóa tài khoản, và tự gỡ sau 2 năm, cùng thời hạn với báo cáo đã đóng. Sau thời hạn đó, xóa tài khoản người gửi không còn xóa được kết luận của báo cáo trong nhật ký.

**Câu hỏi:** Có được giữ nhật ký sau khi tài khoản bị xóa không, và trong bao lâu?

**Lựa chọn**

- (a) Giữ nguyên trong một thời hạn anh/chị chọn rồi xóa.
- (b) Như (a), nhưng bỏ phần lý do viết tự do khi tài khoản liên quan bị xóa.
- (c) Giữ không thời hạn như hiện nay.

**Đề xuất:** (a). **Trong lúc chờ:** giữ (b), không có thời hạn.

**Trả lời:**

&nbsp;

#### DL-20. Hồ sơ khóa tài khoản và khiếu nại (mức C)

**Hiện nay**

- Khi hạn chế, tạm khóa hoặc cấm một tài khoản, hệ thống lưu trạng thái, mã lý do và thời hạn trên tài khoản. Ghi chú tự do của quản trị viên nằm trong nhật ký (DL-19).
- Tài khoản bị tạm khóa tự mở lại khi hết hạn.
- Khiếu nại lưu: hai bên, lý do và bằng chứng của người khiếu nại, kết luận do quản trị viên viết.
- Khi xóa tài khoản, trạng thái và mã lý do khóa trên tài khoản bị xóa; nhật ký thì còn, nhưng ghi chú tự do về tài khoản đó bị xóa (mã người gửi báo cáo: xem DL-19). Khiếu nại được xử lý như ở DL-5.
- Người bị tạm khóa hoặc bị cấm không đăng nhập được, nên **không tự tải hoặc xóa dữ liệu của mình được**. Hiện chưa có cách khác để họ gửi yêu cầu.

**Câu hỏi:** Căn cứ và thời hạn cho các hồ sơ này là gì? Người bị khóa có quyền xem ghi chú của quản trị viên về mình không? Người bị khóa phải gửi yêu cầu tải hoặc xóa dữ liệu bằng cách nào?

**Lựa chọn:** (a) giữ như hiện nay; (b) thêm thời hạn cho khiếu nại đã xử lý xong; (c) như (b), và có một địa chỉ liên hệ để người bị khóa gửi yêu cầu, quản trị viên xử lý bằng tay.

**Đề xuất:** (c). **Trong lúc chờ:** giữ (a).

**Trả lời:**

&nbsp;

#### DL-21. Địa chỉ mạng, thiết bị và nhật ký kỹ thuật (mức C)

**Hiện nay**

- Mỗi phiên đăng nhập lưu địa chỉ mạng (IP) và tên trình duyệt hoặc thiết bị, để người dùng thấy ai đang đăng nhập và tự đăng xuất từ xa. Phiên được xóa 30 ngày sau khi kết thúc. Lịch sử đăng nhập, gồm cả lần sai mật khẩu, giữ 180 ngày.
- Để làm chậm việc đoán mật khẩu, hệ thống đếm số lần sai theo dấu băm của số điện thoại hoặc email đã nhập. Bộ đếm được xóa 24 giờ sau lần sai cuối, hoặc khi đăng nhập đúng.
- Nhật ký kỹ thuật dùng dấu băm thay cho mã tài khoản.
- Nhật ký kỹ thuật có ghi **câu hỏi của người mua cho trợ lý** và **tin nhắn của người mua** mà hệ thống dùng để gợi ý câu trả lời cho người bán, sau khi che email, số điện thoại, số thẻ và số giấy tờ.
- Khi quản trị viên tạo chương trình giảm giá chớp nhoáng, mã tài khoản của họ được giữ 24 giờ để tránh tạo trùng, và nằm trong nhật ký quản trị (DL-19).
- Chưa có thời hạn cho nhật ký kỹ thuật của môi trường thật. Công cụ xem nhật ký trên máy của người phát triển giữ 24 giờ.

**Câu hỏi:** Căn cứ và thời hạn cho từng loại trên là gì? Dấu băm có được coi là dữ liệu cá nhân không? Có được ghi câu hỏi và tin nhắn của người mua vào nhật ký kỹ thuật không?

**Lựa chọn:** (a) giữ như hiện nay và đặt một thời hạn cho nhật ký kỹ thuật; (b) như (a) và không ghi câu hỏi, tin nhắn của người mua nữa.

**Đề xuất:** (b). **Trong lúc chờ:** giữ như hiện nay.

**Trả lời:**

&nbsp;

#### DL-22. Báo cáo có nhóm rất ít người (mức C)

**Hiện nay:** Quản trị viên xem báo cáo theo nhóm, ví dụ tỷ lệ quay lại của những người đăng ký trong một tuần, hoặc kết quả thử nghiệm hai phiên bản. Báo cáo chỉ có con số, không có tên. Nhưng nhóm chỉ có một hoặc hai người vẫn hiển thị, nên có thể đoán ra hành vi của một người cụ thể.

**Câu hỏi:** Có cần số người tối thiểu để hiển thị một nhóm không? Nếu có thì bao nhiêu?

**Lựa chọn:** (a) không giới hạn; (b) ẩn nhóm có ít người hơn con số anh/chị chọn. Khi mới mở, nhiều ô sẽ bị ẩn.

**Đề xuất:** (b). **Trong lúc chờ:** giữ (a), vì chỉ có dữ liệu thử.

**Trả lời:**

&nbsp;

#### DL-23. Người bán in phiếu giao hàng (mức C)

**Hiện nay:** Người bán xem được họ tên, số điện thoại và địa chỉ giao hàng của người mua trên từng đơn của mình, kể cả đơn đã xong, và in được tối đa 50 phiếu một lần. Không có nhật ký về việc xem hoặc in. Không có hướng dẫn cho người bán về việc giữ và hủy phiếu.

**Câu hỏi:** Có cần quy định cho người bán về giữ và hủy phiếu không? Có phải ghi lại mỗi lần in không? Sau khi đơn xong một thời gian, có nên che thông tin người mua không?

**Lựa chọn**

- (a) Thêm quy định vào Điều khoản người bán.
- (b) Như (a), và ghi lại mỗi lần in: ai, bao nhiêu đơn, lúc nào.
- (c) Như (b), và che số điện thoại, địa chỉ sau một thời hạn kể từ khi đơn xong.

**Đề xuất:** (a) khi mở, (c) sau nếu anh/chị yêu cầu. **Trong lúc chờ:** giữ như hiện nay.

**Trả lời:**

&nbsp;

## Phần 4. Bảng tra cứu

### 4.1. Các loại dữ liệu cá nhân

| Của ai | Dữ liệu | Dùng để làm gì |
|---|---|---|
| Mọi tài khoản | Số điện thoại, email, tên hiển thị, mật khẩu (lưu dạng không đọc ngược được), vai trò | Đăng nhập, lấy lại mật khẩu |
| Mọi tài khoản | Địa chỉ mạng, thiết bị, thời điểm đăng nhập | Bảo mật tài khoản |
| Mọi tài khoản | Lịch sử đồng ý và phiên bản điều khoản | Chứng minh đã đồng ý |
| Người mua | Người nhận, số điện thoại, địa chỉ | Giao hàng, tính phí giao hàng |
| Người mua | Đơn hàng, thanh toán, trả hàng, mã giảm giá | Bán hàng, hoàn tiền |
| Người mua | Lượt xem, nhấp, tìm kiếm, yêu thích, theo dõi | Báo cáo; gợi ý sản phẩm nếu đồng ý |
| Người mua | Đánh giá, câu hỏi, khiếu nại, báo cáo vi phạm | Hiển thị công khai (đánh giá, câu hỏi); xử lý vi phạm |
| Người mua và người bán | Tin nhắn | Trò chuyện về đơn hàng |
| Người mua | Câu hỏi cho trợ lý | Trả lời, kiểm tra chất lượng |
| Người bán | Ảnh giấy tờ, kết quả xác minh | Cho phép rút tiền |
| Người bán | Tài khoản ngân hàng (nhân viên có quyền xem rút tiền đọc được đủ số cho đến khi khoản rút kết thúc), sổ ví | Chi trả tiền bán hàng |
| Người mời và người được mời | Quan hệ mời, phần thưởng | Trả thưởng, chống gian lận |
| Người mua | Điểm danh, số xu, sổ xu | Chương trình điểm thưởng |
| Người mua | Mã giảm giá đã lưu và thời điểm lưu | Hiện lại khi mua hàng |
| Người mua | Mã băm của lượt nhấp quảng cáo trong ngày | Không tính tiền người bán hai lần |

Cạnh đánh giá và tin nhắn mới là tên hiển thị do người dùng tự đặt. Người không đặt tên thì hiện "Người mua" hoặc "Người dùng".

### 4.2. Thời hạn lưu hiện nay

| Dữ liệu | Thời hạn khi tài khoản còn hoạt động |
|---|---|
| Lượt xem, nhấp, tìm kiếm trong kho số liệu | 13 tháng |
| Phiên truy cập nhập từ Google Analytics | 13 tháng |
| Bản ghi lỗi, kể cả bản ghi không đọc được | 7 ngày |
| Phiên đăng nhập | 30 ngày sau khi kết thúc |
| Lịch sử đăng nhập | 180 ngày |
| Thư xác nhận và đặt lại mật khẩu | 24 giờ sau khi liên kết hết hạn |
| Bộ đếm số lần đăng nhập sai | 24 giờ sau lần sai cuối |
| Báo cáo vi phạm đã xử lý | Sau 2 năm: gỡ mã người báo cáo và ghi chú của họ; phần còn lại giữ không thời hạn |
| Giữ chỗ mã giảm giá đã hủy hoặc hết hạn | 30 ngày |
| Giữ chỗ hàng giảm giá chớp nhoáng đã hủy hoặc hết hạn (không có mã người mua) | 30 ngày |
| Lượt hiển thị quảng cáo (không có mã người mua) | 30 ngày |
| Mã băm không có khóa của người nhấp quảng cáo | Tối đa 3 ngày |
| Ảnh giấy tờ bị từ chối hoặc đã thay | 90 ngày |
| Ảnh giấy tờ được chấp nhận | Đến khi xóa tài khoản |
| Liên kết giữa người mua và mã của Google | 30 ngày sau lần đồng ý gần nhất |
| Danh sách đơn đã gửi cho Google | 90 ngày |
| Hội thoại tạm với trợ lý | 30 phút |
| Điểm chấm trên hội thoại thật | 90 ngày |
| Đơn hàng, thanh toán, sổ ví, rút tiền | **Chưa có thời hạn** |
| Danh sách tài khoản đã xóa của phần thanh toán | **Chưa có thời hạn** |
| Lần dùng mã giảm giá, giữ hàng khi đặt đơn | **Chưa có thời hạn** |
| Mã giảm giá đã lưu (mã đã dừng hoặc hết hạn được gỡ ở lần lưu kế tiếp) | **Chưa có thời hạn** |
| Tin nhắn, thông báo, lịch sử xem sản phẩm | **Chưa có thời hạn** |
| Gói dịch vụ người bán đã hết hạn, chiến dịch quảng cáo | **Chưa có thời hạn** |
| Giới thiệu bạn bè, sổ xu, lịch sử đồng ý, khiếu nại | **Chưa có thời hạn** |
| Nhật ký quản trị | **Chưa có thời hạn** |
| Tệp huấn luyện hệ thống gợi ý | **Chưa có thời hạn** |
| Dấu băm của tài khoản đã xóa | **Chưa có thời hạn** |
| Mã băm không có khóa của người bán đã xóa (phần tin đăng) | 14 ngày |

### 4.3. Cookie

"Trang đọc được" nghĩa là mã chạy trong trang web đọc được cookie; nếu không, chỉ máy chủ đọc được.

| Tên | Ai đặt | Mục đích | Thời hạn | Trang đọc được | Có hỏi trước |
|---|---|---|---|---|---|
| `session` | Trang người mua | Phiên đăng nhập | 1 giờ | Không | Không |
| `agora_refresh` | Trang người mua | Duy trì đăng nhập | 30 ngày, gia hạn khi dùng | Không | Không |
| `seller_session` | Trang người bán | Phiên đăng nhập | 1 giờ | Không | Không |
| `seller_refresh` | Trang người bán | Duy trì đăng nhập | 30 ngày, gia hạn khi dùng | Không | Không |
| `admin_session` | Trang quản trị | Phiên đăng nhập | 30 phút | Không | Không |
| `admin_refresh` | Trang quản trị | Duy trì đăng nhập | 8 giờ, gia hạn khi dùng | Không | Không |
| `admin_session.mcp` | Trang quản trị | Nhắc quản trị viên phải đổi mật khẩu | 8 giờ | Không | Không |
| `work_nav_folded` | Trang người bán | Nhớ menu bên đang mở hay thu gọn | 1 năm | Có | Không |
| `agora_auth_evt` | Trang người mua và người bán | Báo vừa đăng nhập hoặc vừa đăng ký, để đếm | 60 giây | Có | Không |
| `agora_ref` | Trang người mua | Mã mời của bạn bè | 7 ngày, xóa khi đăng ký xong | Không | Không |
| `agora_consent` | Trang người mua | Nhớ lựa chọn đồng ý hoặc từ chối | 180 ngày | Có | Không |
| `agora_welcome_dismissed` | Trang người mua | Nhớ đã đóng lời chào | 14 ngày | Không | Không |
| `agora_checklist_dismissed` | Trang người mua | Nhớ đã đóng danh sách việc cần làm | 14 ngày | Không | Không |
| `_ga` và cookie khác của Google | Google | Nhận ra trình duyệt để thống kê | Do Google đặt | Có | Có. Hiện chưa bật. |

Khi trang chạy qua kết nối bảo mật, tên các cookie của trang người bán và trang quản trị dùng để đăng nhập có thêm tiền tố `__Host-`.

### 4.4. Dữ liệu lưu trong trình duyệt ngoài cookie

| Tên | Trang | Mục đích | Thời hạn | Có hỏi trước |
|---|---|---|---|---|
| `bds_anonymous_id` | Người mua | Mã khách, để nhận ra cùng một trình duyệt | Không thời hạn, đến khi người dùng xóa dữ liệu trình duyệt | Không |
| `bds_session_id` | Người mua | Mã phiên truy cập | Đến khi đóng thẻ trình duyệt | Không |
| `agora_legal_ok` | Người mua | Nhớ đã kiểm tra phiên bản điều khoản | Đến khi đóng thẻ trình duyệt | Không |
