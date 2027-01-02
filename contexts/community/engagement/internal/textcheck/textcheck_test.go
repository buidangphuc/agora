package textcheck_test

import (
	"testing"

	"golang.org/x/text/unicode/norm"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/textcheck"
)

func TestRefusedTexts(t *testing.T) {
	for _, text := range []string{
		"0912345678",
		"Gọi mình 0912345678 nhé",
		"Gọi 0912 345 678",
		"Gọi 0912.345.678.",
		"0912-345-678",
		"0 9 1 2 3 4 5 6 7 8",
		"0.9.1.2.3.4.5.6.7.8",
		"03 04 0912345678",
		"09 12 34 56 78",
		"(0912) 345 678",
		"+84 912 345 678",
		"+84912345678",
		"84912345678",
		"0084 912 345 678",
		"+84 (0)912 345 678",
		"Hotline 028 3822 1234",
		"zalo0912345678",
		"SĐT:0912345678",
		"sđt0912345678",
		"０９１２３４５６７８",
		"0912\u200b345\u200b678",
		"Xem https://example.com/a",
		"HTTP://EXAMPLE.COM",
		"www.shopkhac.vn",
		"vào shopkhac.com mua rẻ hơn",
		"shopkhac.com.vn",
		"bit.ly/abc",
		"shopkhac.store/ao-thun",
		"lan.nguyen+shop@gmail.com",
		"Shop như cặc",
		"ĐÉO mua nữa",
		"đồ lồn",
		norm.NFD.String("đồ lồn"),
		"what the fuck!",
	} {
		if !textcheck.Refused(text) {
			t.Errorf("accepted %q", text)
		}
	}
}

func TestAcceptedTexts(t *testing.T) {
	for _, text := range []string{
		"",
		"Hàng đẹp, giao nhanh, sẽ ủng hộ shop",
		"Giá 1.200.000đ là hợp lý",
		"Mua 2 cái hết 350.000 VND",
		"Giá 0đ, freeship",
		"Đơn 84.912.345.678đ",
		"Size 35 36 37 38 39 40 đều có",
		"Size 0 35 36 37 38 39",
		"Size 03 04 05 06 07 08 còn không",
		"Có màu 03 04 05 06 07 không",
		"Còn 0-3 4-6 7-9 10-12 tháng không?",
		"Sạc 220v.ac/dc được không",
		"Đơn DH0912345678 giao trễ",
		"Mã đơn 2026122500123456",
		"Mã 091234567890123",
		"Đơn a1b20912-3456-78ab-9c0d-123456789012",
		"Nhận lúc 09.12.2026 08:30",
		"Nhận ngày 09/12/2026 10 cái",
		"Cao 1m65 nặng 52kg mặc size M, 5/5 sao, 9.5/10",
		"Hàng đẹp.Shop giao nhanh",
		"Tốt.Mua lại.",
		"Lon nước còn nguyên, đi giao nhanh",
		"Áo màu lòng tôm, hộp bị lồi",
		"Dụng cụ tốt, độ dày ổn",
		"Đĩa sứ rất đẹp",
		"Scunthorpe, shiitake",
	} {
		if textcheck.Refused(text) {
			t.Errorf("refused %q", text)
		}
	}
}
