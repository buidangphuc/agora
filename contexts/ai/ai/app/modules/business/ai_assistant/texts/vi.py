from typing import Final

from app.modules.business.ai_assistant.texts.keys import ReplyKey, TextKey

TEXTS: Final[dict[TextKey, str]] = {
    TextKey.SEARCH_UNAVAILABLE: "Dạ xin lỗi bạn, hiện mình chưa tra cứu được kho sản phẩm nên chưa gợi ý được sản phẩm cụ thể. Bạn thử lại sau ít phút hoặc mô tả thêm nhu cầu để mình tư vấn nhé!",
    TextKey.ASSISTANT_NO_PRODUCT: "Dạ chào bạn! Hiện tại mình chưa tìm thấy sản phẩm chính xác cho yêu cầu \"{query}\". Bạn có thể thử tìm với các từ khóa phổ biến như 'áo thun', 'tai nghe', 'giày sneaker', hoặc 'bình giữ nhiệt' nha!",
    TextKey.ASSISTANT_PRODUCTS: 'Dạ chào bạn! Dựa trên tìm kiếm "{query}", AI Assistant tìm thấy {count} sản phẩm phù hợp. Nổi bật nhất là **{title}** với giá **{price:,.0f}đ**{rating}. Bạn tham khảo các thẻ sản phẩm bên dưới để xem chi tiết nhé!',
    TextKey.ASSISTANT_RATING: ", đánh giá {rating}",
    TextKey.SAFE_PRICE: "Mình chưa chắc chắn về giá chính xác của sản phẩm này. Bạn vui lòng xem giá hiện tại trên trang sản phẩm nhé.",
    TextKey.SAFE_STOCK: "Mình chưa xác nhận được tình trạng còn hàng. Bạn vui lòng kiểm tra trên trang sản phẩm hoặc nhắn người bán nhé.",
    TextKey.SAFE_RETURNS: "Để chắc chắn về điều kiện đổi trả, bạn vui lòng xem trang Chính sách đổi trả hoặc liên hệ người bán nhé.",
    TextKey.SAFE_COD: "Để biết sản phẩm có hỗ trợ thanh toán khi nhận hàng (COD) không, bạn vui lòng xem ở bước thanh toán nhé.",
    TextKey.ASPECT_QUALITY: "Chất lượng sản phẩm",
    TextKey.ASPECT_DELIVERY: "Giao hàng & đóng gói",
    TextKey.ASPECT_PRICE: "Giá cả",
    TextKey.ASPECT_SERVICE: "Dịch vụ & hỗ trợ",
    TextKey.ASPECT_DESIGN: "Mẫu mã & thiết kế",
    TextKey.ASPECT_AS_DESCRIBED: "Đúng mô tả",
    TextKey.REVIEWS_NONE: "Chưa có đánh giá nào cho sản phẩm này.",
    TextKey.REVIEWS_SOME_PRAISE: "Được khách hàng đánh giá tích cực",
    TextKey.REVIEWS_SOME_COMPLAINT: "Một số khách hàng chưa hài lòng",
    TextKey.REVIEWS_UNRATED: "chưa được chấm điểm",
    TextKey.REVIEWS_POSITIVE: "được đánh giá rất tích cực",
    TextKey.REVIEWS_NEGATIVE: "nhận nhiều phản hồi chưa hài lòng",
    TextKey.REVIEWS_MIXED: "nhận ý kiến trái chiều",
    TextKey.REVIEWS_NEUTRAL: "được đánh giá ở mức trung bình",
    TextKey.REVIEWS_SUMMARY: "Dựa trên {count} đánh giá (điểm trung bình {average:.1f}/5), sản phẩm {verdict}.",
    TextKey.REVIEWS_TOP_PRAISE: "Điểm được khen nhiều nhất: {aspect}.",
    TextKey.REVIEWS_TOP_COMPLAINT: "Điểm cần cải thiện: {aspect}.",
}

REPLIES: Final[dict[ReplyKey, tuple[str, ...]]] = {
    ReplyKey.COPILOT_SHIPPING: (
        "Dạ chào bạn, thời gian giao hàng phụ thuộc vào khu vực nhận. Bạn cho shop xin địa chỉ nhận hàng để shop kiểm tra giúp bạn nhé ạ.",
        "Chào bạn, bạn gửi shop địa chỉ nhận hàng, shop sẽ xác nhận với đơn vị vận chuyển và báo lại bạn ạ.",
        "Dạ bạn có thể theo dõi lộ trình đơn hàng trên ứng dụng sau khi đặt nha. Bạn cho shop xin địa chỉ để shop hỗ trợ thêm ạ!",
    ),
    ReplyKey.COPILOT_PRICE: (
        "Dạ bạn xem giá hiện tại trên trang sản phẩm giúp shop nhé ạ. Nếu có thay đổi về giá, shop sẽ báo bạn sớm ạ.",
        "Chào bạn, bạn cho shop biết số lượng bạn cần, shop kiểm tra giá giúp bạn rồi phản hồi nhé!",
        "Dạ bạn nhắn shop số lượng cụ thể, shop xem xét hỗ trợ giá rồi báo lại bạn ạ.",
    ),
    ReplyKey.COPILOT_QUALITY: (
        "Dạ bạn cho shop xin ít thời gian xác nhận thông tin này rồi phản hồi bạn chính xác nhé ạ.",
        "Chào bạn, bạn xem mô tả và hình ảnh trên trang sản phẩm, điều gì bạn muốn hỏi thêm shop sẽ xác nhận giúp bạn ạ.",
        "Dạ bạn nhắn rõ điều bạn quan tâm về sản phẩm, shop sẽ kiểm tra và trả lời bạn sớm nhất ạ.",
    ),
    ReplyKey.COPILOT_SIZE: (
        "Dạ bạn cho shop xin thêm thông tin chiều cao và cân nặng để shop tư vấn chuẩn size nhất cho bạn nhé!",
        "Chào bạn, mẫu này form chuẩn regular/oversize thoải mái. Nếu bạn thích mặc rộng rãi một chút có thể tăng 1 size nha!",
        "Dạ bạn xem bảng quy đổi kích thước ở phần mô tả sản phẩm, hoặc nhắn tin số đo 3 vòng để shop chọn size vừa vặn nhất cho bạn ạ.",
    ),
    ReplyKey.COPILOT_GENERAL: (
        "Dạ chào bạn! Shop có thể hỗ trợ thông tin chi tiết gì cho bạn về sản phẩm này ạ?",
        "Dạ cảm ơn bạn đã quan tâm đến sản phẩm của shop. Bạn cần tư vấn thêm về tính năng, màu sắc hay khuyến mãi cứ nhắn shop nhé!",
        "Chào bạn! Bạn nhắn shop điều bạn quan tâm về sản phẩm, shop sẽ phản hồi bạn sớm nhé!",
    ),
    ReplyKey.COPILOT_STOCK_UNKNOWN: (
        "Dạ chào bạn, shop kiểm tra tình trạng sản phẩm rồi phản hồi bạn sớm nhé ạ.",
        "Chào bạn, bạn cho shop xin thêm size hoặc màu bạn quan tâm để shop kiểm tra giúp bạn ạ.",
        "Dạ bạn chờ shop một chút để xác nhận hàng trong kho rồi báo lại bạn nhé!",
    ),
    ReplyKey.COPILOT_STOCK_SOLD_OUT: (
        "Dạ chào bạn, sản phẩm này hiện đã hết hàng ạ. Shop xin lỗi vì sự bất tiện này.",
        "Chào bạn, mẫu này tạm hết hàng rồi ạ. Bạn để lại tin nhắn, shop sẽ báo khi có hàng trở lại nhé!",
        "Dạ sản phẩm này đang hết hàng, bạn xem thử các mẫu tương tự của shop nhé ạ.",
    ),
    ReplyKey.COPILOT_STOCK_AVAILABLE: (
        "Dạ chào bạn, sản phẩm này bên shop vẫn còn hàng ạ! Bạn đặt sớm để shop xử lý đơn cho bạn nhé.",
        "Chào bạn, shop còn hàng ạ. Bạn cần shop tư vấn thêm về size hay màu sắc không ạ?",
        "Dạ sản phẩm này shop còn hàng bạn nhé! Bạn chốt đơn để shop chuẩn bị hàng cho bạn ạ.",
    ),
    ReplyKey.FOLLOWUPS_FASHION: (
        "Sản phẩm này có những size và màu nào?",
        "Có mã freeship hoặc giảm giá thêm không shop?",
        "Chính sách đổi trả size như thế nào?",
    ),
    ReplyKey.FOLLOWUPS_TECH: (
        "Sản phẩm có được bảo hành chính hãng bao lâu?",
        "Có hỗ trợ kết nối cả iOS và Android không?",
        "Giao hàng nhanh trong ngày được không shop?",
    ),
    ReplyKey.FOLLOWUPS_COSMETICS: (
        "Sản phẩm này phù hợp cho loại da nào?",
        "Cách sử dụng mang lại hiệu quả tốt nhất?",
        "Cam kết hàng chính hãng 100% không shop?",
    ),
    ReplyKey.FOLLOWUPS_GENERAL: (
        "Shop có sẵn hàng để giao ngay không?",
        "Có được kiểm tra hàng trước khi thanh toán không?",
        "Tư vấn thêm cho mình các sản phẩm tương tự nhé!",
    ),
}
