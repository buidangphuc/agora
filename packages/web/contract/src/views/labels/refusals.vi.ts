import type { RefusalTable } from "./refusals";

export const refusalsVi: RefusalTable = {
  "ai/ASSISTANT_MESSAGE_LENGTH": [
    "Tin nhắn dài quá {max} ký tự. Hãy rút ngắn rồi gửi lại.",
    "Tin nhắn quá dài. Hãy rút ngắn rồi gửi lại.",
  ],
  "chat/CHAT_MESSAGE_EMPTY": "Tin nhắn đang trống. Hãy nhập nội dung rồi gửi.",
  "chat/CHAT_MESSAGE_LENGTH": [
    "Tin nhắn dài quá {max} ký tự. Hãy chia thành nhiều tin.",
    "Tin nhắn quá dài. Hãy chia thành nhiều tin.",
  ],
  "chat/CHAT_OWN_SHOP":
    "Đây là shop của bạn nên không thể nhắn tin cho chính mình.",
  "chat/CHAT_PAYLOAD_REFUSED":
    "Nội dung đính kèm không gửi được. Hãy tải lại trang và gửi lại.",
  "chat/CHAT_SELLER_NOT_OF_LISTING":
    "Sản phẩm này không thuộc shop đang nhắn. Hãy mở lại cuộc trò chuyện từ trang sản phẩm.",
  "engagement/ANSWER_TOO_LONG": [
    "Câu trả lời dài quá {limit} ký tự. Hãy rút ngắn rồi gửi lại.",
    "Câu trả lời quá dài. Hãy rút ngắn rồi gửi lại.",
  ],
  "engagement/AWARD_INVALID": {
    admin: [
      {
        when: ["award_fixed", "true"],
        text: "Số tiền hoàn phải đúng {award_limit:money}. Hãy sửa lại số tiền.",
      },
      {
        when: ["award_fixed", "false"],
        text: "Số tiền hoàn phải lớn hơn 0 và không quá {award_limit:money}. Hãy sửa lại số tiền.",
      },
      "Số tiền hoàn không hợp lệ. Hãy tải lại trang và nhập lại.",
    ],
  },
  "engagement/COLLECTION_NAME_TOO_LONG": [
    "Tên bộ sưu tập dài quá {limit} ký tự. Hãy rút ngắn rồi gửi lại.",
    "Tên bộ sưu tập quá dài. Hãy rút ngắn rồi gửi lại.",
  ],
  "engagement/DISPUTE_CLOSED": {
    admin: "Khiếu nại này đã đóng. Hãy tải lại trang để xem kết quả.",
  },
  "engagement/DISPUTE_NOTE_REQUIRED": 'Hãy mô tả vấn đề khi chọn lý do "Khác".',
  "engagement/DISPUTE_NOTE_TOO_LONG": [
    "Nội dung khiếu nại dài quá {limit} ký tự. Hãy rút ngắn rồi gửi lại.",
    "Nội dung khiếu nại quá dài. Hãy rút ngắn rồi gửi lại.",
  ],
  "engagement/DISPUTE_NOT_ALLOWED":
    "Khoản này không còn khiếu nại được. Hãy tải lại trang để xem trạng thái mới.",
  "engagement/DISPUTE_OPEN": "Khoản này đã có khiếu nại đang xử lý.",
  "engagement/DISPUTE_STATE_CHANGED": {
    admin: "Khiếu nại vừa đổi trạng thái. Hãy tải lại trang rồi xử lý lại.",
  },
  "engagement/DISPUTE_TRANSITION_NOT_ALLOWED": {
    admin:
      "Trạng thái hiện tại của khiếu nại không cho phép thao tác này. Hãy tải lại trang.",
  },
  "engagement/EVIDENCE_TOO_MANY": [
    "Chỉ được gửi tối đa {limit} ảnh bằng chứng. Hãy bỏ bớt ảnh.",
    "Quá nhiều ảnh bằng chứng. Hãy bỏ bớt ảnh.",
  ],
  "engagement/MODERATION_NOTE_REQUIRED": {
    admin: 'Hãy nhập ghi chú cho lý do "Khác".',
  },
  "engagement/MODERATION_NOTE_TOO_LONG": {
    admin: [
      "Ghi chú dài quá {limit} ký tự. Hãy rút ngắn rồi gửi lại.",
      "Ghi chú quá dài. Hãy rút ngắn rồi gửi lại.",
    ],
  },
  "engagement/PICTURE_NOT_UPLOADED":
    "Ảnh chưa tải lên xong. Hãy tải lại ảnh rồi gửi.",
  "engagement/PICTURE_NOT_YOURS":
    "Không dùng được ảnh này. Hãy chọn và tải ảnh lên lại.",
  "engagement/PICTURE_OBJECT_MISMATCH":
    "Ảnh tải lên không khớp tệp đã chọn. Hãy tải ảnh lên lại.",
  "engagement/PICTURE_SIZE": [
    "Ảnh lớn quá {max_bytes:mb}. Hãy chọn ảnh nhỏ hơn.",
    "Ảnh quá lớn. Hãy chọn ảnh nhỏ hơn.",
  ],
  "engagement/PICTURE_TYPE_NOT_ALLOWED":
    "Chỉ nhận ảnh JPEG, PNG hoặc WebP. Hãy chọn ảnh khác.",
  "engagement/PICTURE_UPLOAD_LIMIT": [
    "Bạn đã tải lên đủ {limit} ảnh cho phép. Hãy thử lại sau.",
    "Bạn đã tải lên quá nhiều ảnh. Hãy thử lại sau.",
  ],
  "engagement/QA_TEXT_REFUSED":
    "Nội dung có thông tin liên hệ hoặc từ ngữ không được phép. Hãy sửa rồi gửi lại.",
  "engagement/QUESTION_TOO_LONG": [
    "Câu hỏi dài quá {limit} ký tự. Hãy rút ngắn rồi gửi lại.",
    "Câu hỏi quá dài. Hãy rút ngắn rồi gửi lại.",
  ],
  "engagement/REPLY_TOO_LONG": [
    "Phản hồi dài quá {limit} ký tự. Hãy rút ngắn rồi gửi lại.",
    "Phản hồi quá dài. Hãy rút ngắn rồi gửi lại.",
  ],
  "engagement/REPORT_CAP_REACHED": [
    "Bạn đang có {limit} báo cáo chờ xử lý. Hãy gửi thêm sau khi các báo cáo đó được xử lý.",
    "Bạn đang có quá nhiều báo cáo chờ xử lý. Hãy gửi thêm sau khi các báo cáo đó được xử lý.",
  ],
  "engagement/REPORT_CLOSED": {
    admin: "Báo cáo này đã được xử lý. Hãy tải lại trang.",
  },
  "engagement/REPORT_NOTE_REQUIRED": 'Hãy mô tả vấn đề khi chọn lý do "Khác".',
  "engagement/REPORT_NOTE_TOO_LONG": [
    "Ghi chú báo cáo dài quá {limit} ký tự. Hãy rút ngắn rồi gửi lại.",
    "Ghi chú báo cáo quá dài. Hãy rút ngắn rồi gửi lại.",
  ],
  "engagement/REPORT_OWN_LISTING":
    "Bạn không thể báo cáo sản phẩm của chính mình.",
  "engagement/REPORT_RESOLUTION_TOO_LONG": {
    admin: [
      "Nội dung xử lý báo cáo dài quá {limit} ký tự. Hãy rút ngắn rồi gửi lại.",
      "Nội dung xử lý báo cáo quá dài. Hãy rút ngắn rồi gửi lại.",
    ],
  },
  "engagement/RESOLUTION_TOO_LONG": {
    admin: [
      "Nội dung giải quyết dài quá {limit} ký tự. Hãy rút ngắn rồi gửi lại.",
      "Nội dung giải quyết quá dài. Hãy rút ngắn rồi gửi lại.",
    ],
  },
  "engagement/REVIEW_COMMENT_TOO_LONG": [
    "Nội dung đánh giá dài quá {limit} ký tự. Hãy rút ngắn rồi gửi lại.",
    "Nội dung đánh giá quá dài. Hãy rút ngắn rồi gửi lại.",
  ],
  "engagement/REVIEW_EXISTS": "Bạn đã đánh giá sản phẩm này cho đơn này rồi.",
  "engagement/REVIEW_NOT_ELIGIBLE":
    "Bạn chỉ đánh giá được sản phẩm đã mua và đã nhận hàng.",
  "engagement/REVIEW_PICTURES_TOO_MANY": [
    "Chỉ được gửi tối đa {limit} ảnh đánh giá. Hãy bỏ bớt ảnh.",
    "Quá nhiều ảnh đánh giá. Hãy bỏ bớt ảnh.",
  ],
  "engagement/REVIEW_REPLY_EXISTS":
    "Đánh giá này đã được phản hồi. Hãy tải lại trang.",
  "engagement/REVIEW_TEXT_REFUSED":
    "Nội dung có thông tin liên hệ hoặc từ ngữ không được phép. Hãy sửa rồi gửi lại.",
  "eval/AUDIENCE_REQUIRED": { admin: "Hãy chọn nhóm người chấm." },
  "eval/BATCH_RATIO_RANGE": {
    admin: [
      "Tỷ lệ phải từ 0 đến {max}. Hãy nhập lại.",
      "Tỷ lệ nằm ngoài khoảng cho phép. Hãy nhập lại.",
    ],
  },
  "eval/BATCH_SIZE_RANGE": {
    admin: [
      "Số mục trong lô phải từ {min} đến {max}.",
      "Số mục trong lô nằm ngoài khoảng cho phép. Hãy nhập lại.",
    ],
  },
  "eval/CRITERION_UNKNOWN": {
    admin: "Tiêu chí chấm không còn tồn tại. Hãy tải lại trang và chọn lại.",
  },
  "eval/CRITIQUE_LENGTH": {
    admin: [
      "Nhận xét dài quá {max} ký tự. Hãy rút ngắn.",
      "Nhận xét quá dài. Hãy rút ngắn.",
    ],
  },
  "eval/CRITIQUE_REQUIRED": { admin: "Hãy nhập nhận xét." },
  "eval/DAY_FORM": { admin: "Ngày chưa đúng định dạng. Hãy chọn lại ngày." },
  "eval/DAY_ORDER": {
    admin: "Ngày bắt đầu phải trước hoặc trùng ngày kết thúc.",
  },
  "eval/EDITED_ANSWER_LENGTH": {
    admin: [
      "Câu trả lời đã sửa dài quá {max} ký tự. Hãy rút ngắn.",
      "Câu trả lời đã sửa quá dài. Hãy rút ngắn.",
    ],
  },
  "eval/FEATURE_UNKNOWN": {
    admin:
      "Tính năng đã chọn không còn tồn tại. Hãy tải lại trang và chọn lại.",
  },
  "eval/JUDGE_UNKNOWN": {
    admin: "Không tìm thấy bộ chấm đã chọn. Hãy tải lại trang và chọn lại.",
  },
  "eval/REJECT_NOTE_LENGTH": {
    admin: [
      "Ghi chú từ chối dài quá {max} ký tự. Hãy rút ngắn.",
      "Ghi chú từ chối quá dài. Hãy rút ngắn.",
    ],
  },
  "eval/REJECT_NOTE_REQUIRED": { admin: 'Hãy nhập ghi chú cho lý do "Khác".' },
  "eval/REJECT_REASON_NOT_ALLOWED": {
    admin: "Chỉ chọn lý do từ chối khi từ chối câu trả lời.",
  },
  "eval/REJECT_REASON_REQUIRED": { admin: "Hãy chọn lý do từ chối." },
  "eval/REVIEW_ITEM_RESOLVED": {
    admin: "Mục này đã được xử lý. Hãy tải lại trang.",
  },
  "eval/TASK_ANSWERED": {
    admin: "Bạn đã chấm mục này rồi. Hãy tải lại trang để lấy mục tiếp theo.",
  },
  "eval/VERDICT_REQUIRED": { admin: "Hãy chọn kết quả chấm." },
  "identity.platform/USER_ERASED": {
    admin: "Tài khoản này đã bị xóa. Hãy tải lại trang.",
  },
  "identity/ACCOUNT_EXISTS": {
    admin:
      "Số điện thoại hoặc email này đã có tài khoản. Hãy dùng số hoặc email khác.",
  },
  "identity/ACCOUNT_LOCKED": "Tài khoản đã bị khóa. Vui lòng liên hệ hỗ trợ.",
  "identity/ACCOUNT_NOT_ACTIVE":
    "Tài khoản không còn hoạt động nên không mở được kênh này. Vui lòng liên hệ hỗ trợ.",
  "identity/CURRENT_PASSWORD_WRONG":
    "Mật khẩu hiện tại không đúng. Hãy nhập lại.",
  "identity/DISPLAY_NAME_INVALID": [
    "Tên hiển thị dài tối đa {limit} ký tự và không chứa ký tự điều khiển.",
    "Tên hiển thị không hợp lệ. Hãy nhập lại.",
  ],
  "identity/EMAIL_INVALID": "Địa chỉ email không hợp lệ. Hãy nhập lại.",
  "identity/EMAIL_TAKEN":
    "Email này đã được dùng cho tài khoản khác. Hãy dùng email khác.",
  "identity/EMPLOYMENT_ENDED": {
    admin:
      "Nhân viên này đã nghỉ việc nên không thao tác được. Hãy tải lại trang.",
  },
  "identity/EMPLOYMENT_NOT_ENDED": {
    admin: "Nhân viên này vẫn đang làm việc. Hãy kết thúc làm việc trước.",
  },
  "identity/GROUP_DESCRIPTION_TOO_LONG": {
    admin: [
      "Mô tả nhóm dài quá {limit} ký tự. Hãy rút ngắn.",
      "Mô tả nhóm quá dài. Hãy rút ngắn.",
    ],
  },
  "identity/GROUP_LIMIT": {
    admin: [
      "Mỗi nhân viên thuộc tối đa {limit} nhóm. Hãy bỏ chọn bớt nhóm.",
      "Nhân viên này được chọn quá nhiều nhóm. Hãy bỏ chọn bớt nhóm.",
    ],
  },
  "identity/GROUP_NAME_INVALID": {
    admin: [
      "Tên nhóm cần có và dài tối đa {limit} ký tự.",
      "Tên nhóm không hợp lệ. Hãy nhập lại.",
    ],
  },
  "identity/GROUP_NAME_TAKEN": {
    admin: "Đã có nhóm trùng tên. Hãy đặt tên khác.",
  },
  "identity/GROUP_UNKNOWN": {
    admin: "Nhóm không còn tồn tại. Hãy tải lại trang.",
  },
  "identity/HANDOFF_LIMIT": [
    "Bạn chuyển kênh quá {limit} lần trong thời gian ngắn. Hãy đợi vài phút rồi thử lại.",
    "Bạn chuyển kênh quá nhiều lần. Hãy đợi vài phút rồi thử lại.",
  ],
  "identity/LAST_OWNER": {
    admin: "Đây là chủ sở hữu cuối cùng. Hãy chỉ định chủ sở hữu khác trước.",
  },
  "identity/LOGIN_BACKOFF": [
    "Bạn thử sai nhiều lần. Hãy thử lại sau {retry_at:time}.",
    "Bạn thử sai nhiều lần, vui lòng đợi vài giây rồi thử lại.",
  ],
  "identity/MAIL_LIMIT": [
    "Bạn đã yêu cầu gửi email quá nhiều lần. Hãy thử lại sau {retry_at:time}.",
    "Bạn vừa yêu cầu gửi email. Hãy đợi một lúc rồi thử lại.",
  ],
  "identity/NOT_ACTIVE_OWNER": {
    admin:
      "Chỉ chủ sở hữu đang hoạt động được làm việc này. Hãy nhờ một chủ sở hữu.",
  },
  "identity/NO_PENDING_DELETION":
    "Không có yêu cầu xóa tài khoản nào đang chờ. Hãy tải lại trang.",
  "identity/NO_PENDING_EMAIL": "Không có email nào đang chờ xác nhận.",
  "identity/OPEN_ORDERS": "Chưa thể xóa tài khoản: còn đơn hàng chưa hoàn tất.",
  "identity/OPEN_REFUNDS":
    "Chưa thể xóa tài khoản: còn khoản hoàn tiền chưa xong.",
  "identity/OPEN_RETURNS":
    "Chưa thể xóa tài khoản: còn yêu cầu trả hàng chưa xử lý xong.",
  "identity/OWNER_NOT_ELIGIBLE": {
    admin:
      "Tài khoản này chưa đủ điều kiện làm chủ sở hữu. Hãy chọn tài khoản khác.",
  },
  "identity/OWNER_SHOPS": {
    admin:
      "Tài khoản này có mua hoặc bán hàng nên không chuyển thành nhân viên được.",
  },
  "identity/OWN_PASSWORD_RESET": {
    admin:
      "Bạn không thể tự đặt lại mật khẩu của mình ở đây. Hãy dùng mục đổi mật khẩu.",
  },
  "identity/OWN_STATUS": {
    admin: "Bạn không thể tự đổi trạng thái tài khoản của mình.",
  },
  "identity/PASSWORD_CHANGE_REQUIRED": {
    admin: "Bạn cần đổi mật khẩu trước khi tiếp tục.",
  },
  "identity/PASSWORD_LENGTH_INVALID": [
    "Mật khẩu phải từ {min} đến {max} ký tự. Hãy nhập lại.",
    "Độ dài mật khẩu không hợp lệ. Hãy nhập lại.",
  ],
  "identity/PASSWORD_UNCHANGED": "Mật khẩu mới phải khác mật khẩu hiện tại.",
  "identity/PENDING_PAYOUTS":
    "Chưa thể xóa tài khoản: còn lệnh rút tiền đang chờ.",
  "identity/PHONE_INVALID":
    "Vui lòng nhập số điện thoại di động Việt Nam hợp lệ.",
  "identity/PHONE_TAKEN":
    "Số điện thoại này đã được dùng cho tài khoản khác. Hãy dùng số khác.",
  "identity/PRIVACY_POLICY_OUTDATED":
    "Điều khoản đã được cập nhật. Vui lòng tải lại trang và đồng ý lại.",
  "identity/RECIPIENT_NAME_INVALID": [
    "Tên người nhận cần có và dài tối đa {limit} ký tự.",
    "Tên người nhận không hợp lệ. Hãy nhập lại.",
  ],
  "identity/RESET_QUEUE_FULL":
    "Hệ thống đang có nhiều yêu cầu đặt lại mật khẩu. Hãy thử lại sau ít phút.",
  "identity/ROLE_NOT_ELIGIBLE":
    "Tài khoản này không dùng được kênh người bán. Hãy đăng nhập bằng tài khoản khác.",
  "identity/STAFF_ERASED": {
    admin: "Tài khoản nhân viên này đã bị xóa. Hãy tải lại trang.",
  },
  "identity/STAFF_IS_OWNER": {
    admin: "Người này đang là chủ sở hữu. Hãy bỏ quyền chủ sở hữu trước.",
  },
  "identity/STAFF_NAME_INVALID": {
    admin: [
      "Tên nhân viên cần có và dài tối đa {limit} ký tự.",
      "Tên nhân viên không hợp lệ. Hãy nhập lại.",
    ],
  },
  "identity/STATUS_NOTE_TOO_LONG": {
    admin: [
      "Ghi chú dài quá {limit} ký tự. Hãy rút ngắn.",
      "Ghi chú quá dài. Hãy rút ngắn.",
    ],
  },
  "identity/STREET_INVALID": [
    "Địa chỉ đường cần có và dài tối đa {limit} ký tự.",
    "Địa chỉ đường không hợp lệ. Hãy nhập lại.",
  ],
  "identity/TERMS_OUTDATED":
    "Điều khoản đã được cập nhật. Vui lòng tải lại trang và đồng ý lại.",
  "identity/WALLET_BALANCE": "Chưa thể xóa tài khoản: còn số dư trong ví.",
  "identity/WALLET_DEBT":
    "Chưa thể xóa tài khoản: ví đang nợ tiền hoàn cho người mua.",
  "identity/WORK_ACCOUNT_NOT_DELETABLE":
    "Tài khoản công việc không tự xóa được. Hãy liên hệ quản trị viên.",
  "identity/WORK_ACCOUNT_TARGET": {
    admin: "Đây là tài khoản công việc. Hãy xử lý ở trang nhân viên.",
  },
  "listing/BRAND_OTHER_TOO_LONG": [
    "Tên thương hiệu dài quá {max} ký tự. Hãy rút ngắn.",
    "Tên thương hiệu quá dài. Hãy rút ngắn.",
  ],
  "listing/BRAND_UNKNOWN":
    "Thương hiệu đã chọn không còn trong danh sách. Hãy chọn lại.",
  "listing/BUNDLE_LISTING_COUNT": [
    "Một combo cần từ {min} đến {max} sản phẩm.",
    "Số sản phẩm trong combo chưa phù hợp. Hãy chọn lại.",
  ],
  "listing/BUNDLE_LISTING_HAS_VARIANTS":
    "Combo chưa nhận sản phẩm có phân loại. Hãy chọn sản phẩm khác.",
  "listing/BUNDLE_LISTING_REPEATED":
    "Combo có sản phẩm bị chọn hai lần. Hãy bỏ bớt.",
  "listing/BUNDLE_PRICE_OUT_OF_RANGE": [
    "Giá combo phải thấp hơn {below:money}. Hãy nhập lại giá.",
    "Giá combo nằm ngoài khoảng cho phép. Hãy nhập giá thấp hơn tổng giá lẻ.",
  ],
  "listing/BUNDLE_SCREEN_UNAVAILABLE":
    "Chưa kiểm tra được nội dung combo. Hãy thử lại sau ít phút.",
  "listing/BUNDLE_TITLE_LENGTH": [
    "Tên combo phải từ {min} đến {max} ký tự.",
    "Độ dài tên combo chưa phù hợp. Hãy nhập lại.",
  ],
  "listing/BUNDLE_TITLE_REFUSED":
    "Tên combo có nội dung không được phép. Hãy đặt tên khác.",
  "listing/CATEGORY_UNKNOWN":
    "Danh mục đã chọn không còn tồn tại. Hãy chọn lại.",
  "listing/CURRENCY_NOT_SUPPORTED": [
    "Chỉ nhận giá bằng đồng Việt Nam. Hãy tải lại trang và nhập lại giá.",
  ],
  "listing/DESCRIPTION_TOO_LONG": [
    "Mô tả dài quá {max} ký tự. Hãy rút ngắn.",
    "Mô tả quá dài. Hãy rút ngắn.",
  ],
  "listing/FEATURED_TOO_MANY": [
    "Chỉ ghim được tối đa {max} sản phẩm nổi bật. Hãy bỏ bớt.",
    "Quá nhiều sản phẩm nổi bật. Hãy bỏ bớt.",
  ],
  "listing/IMAGE_SIZE_OUT_OF_RANGE": [
    "Ảnh phải nhỏ hơn hoặc bằng {max:mb}. Hãy chọn ảnh khác.",
    "Kích thước ảnh không phù hợp. Hãy chọn ảnh khác.",
  ],
  "listing/LISTING_CHANGED":
    "Tin đăng vừa được thay đổi ở nơi khác. Hãy tải lại trang rồi sửa lại.",
  "listing/LISTING_LOCKED":
    "Tin đăng đang bị khóa hoặc tạm ẩn nên chưa sửa hoặc xóa được.",
  "listing/MODERATION_NOT_ALLOWED": {
    admin:
      "Trạng thái hiện tại của tin đăng không cho phép thao tác này. Hãy tải lại trang.",
  },
  "listing/ORIGIN_COUNTRY_INVALID":
    "Xuất xứ không hợp lệ. Hãy chọn lại quốc gia.",
  "listing/PLAN_FEATURED_LIMIT": [
    "Gói hiện tại chỉ ghim được {limit} sản phẩm nổi bật. Hãy bỏ bớt hoặc nâng cấp gói.",
    "Gói hiện tại đã đủ sản phẩm nổi bật. Hãy bỏ bớt hoặc nâng cấp gói.",
  ],
  "listing/PLAN_LISTING_LIMIT": [
    "Gói hiện tại chỉ đăng được {limit} sản phẩm. Hãy ẩn bớt hoặc nâng cấp gói.",
    "Gói hiện tại đã đủ số sản phẩm. Hãy ẩn bớt hoặc nâng cấp gói.",
  ],
  "listing/PRICE_OUT_OF_RANGE": [
    "Giá phải từ {min:money} đến {max:money}. Hãy nhập lại.",
    "Giá nằm ngoài khoảng cho phép. Hãy nhập lại.",
  ],
  "listing/SHOP_NOT_SELLING":
    "Cửa hàng đang không hoạt động nên chưa thể đăng bán. Bạn có thể lưu bản nháp.",
  "listing/SHOP_REQUIRED": "Bạn cần mở gian hàng trước khi đăng sản phẩm.",
  "listing/SKU_INVALID": [
    "SKU chỉ gồm chữ không dấu, số và . _ -, tối đa {max} ký tự.",
    "SKU không hợp lệ. Hãy dùng chữ không dấu, số và . _ -.",
  ],
  "listing/SKU_TAKEN": [
    "SKU {sku:text} đã được dùng cho phân loại khác. Hãy đặt mã khác.",
    "SKU này đã được dùng. Hãy đặt mã khác.",
  ],
  "listing/STOCK_BELOW_ZERO":
    "Tồn kho không thể âm vì có đơn vừa giữ hàng. Hãy tải lại trang và nhập lại số lượng.",
  "listing/TITLE_LENGTH": [
    "Tên sản phẩm phải từ {min} đến {max} ký tự.",
    "Độ dài tên sản phẩm chưa phù hợp. Hãy nhập lại.",
  ],
  "listing/VARIANT_IMAGE_INVALID":
    "Ảnh phân loại không dùng được. Hãy tải ảnh lên lại.",
  "listing/VARIANT_PRICE_OUT_OF_RANGE": [
    "Giá phân loại phải từ {min:money} đến {max:money}. Hãy nhập lại.",
    "Giá phân loại nằm ngoài khoảng cho phép. Hãy nhập lại.",
  ],
  "listing/VARIANT_RESERVED":
    "Phân loại đang được đơn hàng giữ nên chưa xóa hoặc đổi được. Hãy thử lại sau khi đơn hoàn tất.",
  "listing/VARIANT_TEXT_INVALID": [
    "Tên phân loại cần có, được phép và dài tối đa {max} ký tự.",
    "Tên phân loại không hợp lệ. Hãy nhập lại.",
  ],
  "listing/WEIGHT_OUT_OF_RANGE": [
    "Cân nặng phải từ {min} đến {max} gram.",
    "Cân nặng nằm ngoài khoảng cho phép. Hãy nhập lại.",
  ],
  "logistics/PARCEL_MOVES_COUNT": [
    "Mỗi lần cập nhật từ {min} đến {max} kiện. Hãy chọn lại.",
    "Số kiện đã chọn không phù hợp. Hãy chọn lại.",
  ],
  "logistics/PARCEL_NOTE_LENGTH": [
    "Ghi chú dài quá {max} ký tự. Hãy rút ngắn.",
    "Ghi chú quá dài. Hãy rút ngắn.",
  ],
  "notification/MONEY_NOTICES_MANDATORY":
    "Thông báo về tiền luôn được gửi, không thể tắt.",
  "order/ADDRESS_CHANGED":
    "Địa chỉ giao hàng đã thay đổi. Trang đã được cập nhật, vui lòng kiểm tra lại địa chỉ rồi đặt hàng.",
  "order/ADDRESS_NOT_FOUND":
    "Không tìm thấy địa chỉ giao hàng. Vui lòng chọn hoặc thêm địa chỉ để tiếp tục.",
  "order/ADDRESS_UNAVAILABLE":
    "Hệ thống đang bận, đơn hàng chưa được đặt. Vui lòng thử lại sau giây lát.",
  "order/BUNDLE_NOT_FOUND": "Combo không còn được bán. Hãy chọn sản phẩm khác.",
  "order/BUNDLE_OUT_OF_STOCK": [
    {
      when: ["quantity_left", "0"],
      text: "Combo đã hết hàng. Hãy bỏ combo khỏi đơn.",
    },
    "Combo chỉ còn {quantity_left} bộ. Hãy giảm số lượng.",
    "Combo không còn đủ hàng. Hãy giảm số lượng.",
  ],
  "order/BUNDLE_QUANTITY_INVALID": [
    "Số lượng combo phải từ {min} đến {max}.",
    "Số lượng combo không hợp lệ. Hãy nhập lại.",
  ],
  "order/BUNDLE_UNAVAILABLE":
    "Combo tạm thời không mua được. Hãy mua từng sản phẩm.",
  "order/CANCEL_ORDER_INSTEAD": {
    admin:
      "Đơn chưa gửi và khoản hoàn này không để lại gì để giao. Hãy hủy đơn, hoặc nhập số tiền nhỏ hơn.",
  },
  "order/CART_EMPTY": "Giỏ hàng không còn sản phẩm nào để đặt.",
  "order/CART_ITEM_NOT_FOUND": "Sản phẩm không còn trong giỏ hàng.",
  "order/CHECKOUT_DISABLED":
    "Chức năng đặt hàng đang tạm ngưng. Vui lòng thử lại sau.",
  "order/CHECKOUT_IN_PROGRESS":
    "Đơn hàng đang được đặt. Đợi một chút rồi xem ở mục Đơn hàng.",
  "order/CLAIMED_WITHOUT_GOODS":
    "Đơn này đã có yêu cầu hoàn tiền không trả hàng, nên bạn không thể gửi thêm yêu cầu trả hàng.",
  "order/COD_FLAG_NOT_OPEN": {
    admin: "Cảnh báo này đã được xử lý. Hãy tải lại trang.",
  },
  "order/DISPUTE_HOLD_NOT_CLOSABLE": {
    admin:
      "Chỉ đóng được khoản giữ chưa có khiếu nại sau 24 giờ. Hãy tải lại trang.",
  },
  "order/FLASH_BUYER_LIMIT": [
    {
      when: ["allowed", "0"],
      text: "Bạn đã mua đủ số sản phẩm giá flash sale cho mỗi người. Vui lòng bỏ sản phẩm này khỏi giỏ hàng.",
    },
    "Bạn chỉ còn mua được {allowed} sản phẩm với giá flash sale. Vui lòng giảm số lượng trong giỏ hàng.",
    "Số lượng vượt quá giới hạn flash sale cho mỗi người. Vui lòng giảm số lượng trong giỏ hàng.",
  ],
  "order/GOODS_BACK_RECORDED":
    "Bạn đã báo số lượng bán lại cho yêu cầu này. Muốn thay đổi, hãy sửa tồn kho của sản phẩm.",
  "order/LISTING_NOT_FOUND": "Sản phẩm không còn được bán.",
  "order/NOTE_TOO_LONG": [
    "Ghi chú dài quá {max} ký tự. Hãy rút ngắn.",
    "Ghi chú quá dài. Hãy rút ngắn.",
  ],
  "order/NOTHING_TO_RETURN":
    "Với lựa chọn này không còn số tiền nào có thể hoàn.",
  "order/ORDER_NOT_DELIVERED":
    "Đơn hàng chưa được giao đến bạn. Hãy thử lại sau khi nhận được hàng.",
  "order/ORDER_NOT_REFUNDABLE": {
    admin: "Người mua chưa trả tiền cho đơn này, hoặc đơn đã hủy.",
  },
  "order/ORDER_NOT_RETURNABLE":
    "Đơn hàng ở trạng thái hiện tại không thể trả hàng.",
  "order/ORDER_STATUS_NOT_ALLOWED":
    "Trạng thái hiện tại của đơn hàng không cho phép thao tác này. Hãy tải lại trang.",
  "order/OUT_OF_STOCK":
    "Có sản phẩm không còn đủ hàng. Vui lòng kiểm tra lại giỏ hàng.",
  "order/OWN_LISTING": "Bạn không thể mua sản phẩm của chính mình.",
  "order/PRICE_CHANGED":
    "Giá một số sản phẩm trong giỏ đã thay đổi. Giỏ hàng đã được cập nhật, vui lòng kiểm tra tổng tiền mới rồi đặt hàng lại.",
  "order/PROMOTION_UNAVAILABLE":
    "Hệ thống đang bận, đơn hàng chưa được đặt. Vui lòng thử lại sau giây lát.",
  "order/QUERY_TOO_LONG": [
    "Từ khóa tìm kiếm dài quá {max} ký tự. Hãy rút ngắn.",
    "Từ khóa tìm kiếm quá dài. Hãy rút ngắn.",
  ],
  "order/REFUND_ABOVE_REST": {
    admin: [
      "Chỉ còn hoàn được {goods_left:money} tiền hàng và {shipping_left:money} phí ship. Hãy sửa lại số tiền.",
      "Số tiền hoàn vượt quá phần còn lại. Hãy tải lại trang và nhập lại.",
    ],
  },
  "order/REFUND_AMOUNT_INVALID": [
    "Số tiền hoàn tối đa còn lại là {amount_left:money}. Hãy nhập lại.",
    "Số tiền hoàn không hợp lệ hoặc vượt quá số tiền còn có thể hoàn.",
  ],
  "order/REFUND_ID_TAKEN": {
    admin:
      "Yêu cầu này đã được ghi nhận với số tiền hoặc người chịu khác. Hãy đóng biểu mẫu và kiểm tra lại.",
  },
  "order/REQUEST_KEY_TAKEN":
    "Yêu cầu này đã được gửi với nội dung khác. Hãy tải lại trang để xem.",
  "order/RESERVATION_LOST":
    "Sản phẩm không còn được giữ cho bạn. Vui lòng đặt hàng lại.",
  "order/RETURN_ORDER_CANCELLED":
    "Đơn đã bị hủy nên không còn trả hàng được. Hãy tải lại trang.",
  "order/RETURN_STATUS_NOT_ALLOWED":
    "Yêu cầu đã đổi trạng thái, không thể thực hiện thao tác này. Hãy tải lại trang.",
  "order/RETURN_UNITS_TAKEN": [
    {
      when: ["quantity_left", "0"],
      text: "Sản phẩm này đã nằm trong yêu cầu khác hoặc đã được trả. Hãy bỏ sản phẩm này.",
    },
    "Có sản phẩm chỉ còn trả được {quantity_left} cái. Hãy giảm số lượng.",
    "Một số sản phẩm đã nằm trong yêu cầu khác hoặc đã được trả. Hãy kiểm tra lại số lượng.",
  ],
  "order/RETURN_WINDOW_CLOSED": [
    "Đã hết thời hạn trả hàng ({window_seconds:days} ngày kể từ khi đơn hoàn thành, đến {ends_at:date}).",
    "Đã hết thời hạn trả hàng ({window_seconds:days} ngày kể từ khi đơn hoàn thành).",
    "Đã hết thời hạn trả hàng.",
  ],
  "order/SHIP_FROM_UNKNOWN": {
    buyer:
      "Một sản phẩm trong giỏ hiện chưa thể giao. Vui lòng bỏ sản phẩm đó rồi thử lại.",
    seller:
      "Chưa xác định được nơi gửi của đơn hàng này. Vui lòng liên hệ Agora.",
    admin:
      "Chưa xác định được nơi gửi của đơn hàng này. Vui lòng liên hệ kỹ thuật.",
  },
  "order/SHOP_VOUCHER_PER_SELLER":
    "Mỗi shop chỉ dùng được một mã của shop. Hãy bỏ bớt mã.",
  "order/TOO_MANY_LINES": [
    "Một lần đặt tối đa {max} sản phẩm khác nhau. Hãy bỏ bớt.",
    "Giỏ có quá nhiều sản phẩm cho một lần đặt. Hãy bỏ bớt.",
  ],
  "order/TRACKING_CODE_IN_USE":
    "Mã vận đơn này đã dùng cho đơn khác. Hãy kiểm tra và nhập lại.",
  "order/UNDO_NOT_REPEATABLE": {
    admin: "Không gửi lại được khoản hoàn này. Hãy báo kỹ thuật.",
  },
  "order/VARIANT_REQUIRED":
    "Hãy chọn phân loại của sản phẩm trước khi thêm vào giỏ hoặc đặt hàng.",
  "order/VARIANT_UNKNOWN":
    "Phân loại đã chọn không còn bán. Hãy bỏ sản phẩm rồi chọn lại.",
  "order/VOUCHER_CODE_REPEATED":
    "Một mã giảm giá được nhập hai lần. Hãy bỏ mã trùng.",
  "order/VOUCHER_COMBINATION_INVALID":
    "Các mã giảm giá này không dùng chung được. Hãy bỏ bớt mã.",
  "order/VOUCHER_REJECTED": [
    {
      when: ["voucher_refusal", "VOUCHER_REFUSAL_UNAVAILABLE"],
      text: "{voucher_refusal:voucher}",
    },
    {
      when: ["voucher_refusal", "VOUCHER_REFUSAL_RESERVATION_RELEASED"],
      text: "{voucher_refusal:voucher}",
    },
    "{voucher_refusal:voucher} Hãy bỏ mã hoặc chọn mã khác.",
    "Mã giảm giá không còn áp dụng được. Vui lòng bỏ mã hoặc chọn mã khác.",
  ],
  "order/XU_AMOUNT_CHANGED":
    "Số xu của bạn hoặc giá đơn vừa thay đổi. Hãy kiểm tra lại đơn hàng.",
  "order/XU_FIRST_PURCHASE_NEEDED":
    "Bạn dùng được xu sau khi hoàn thành một đơn hàng có trả bằng tiền.",
  "order/XU_SHORT":
    "Số xu của bạn hoặc giá đơn vừa thay đổi. Hãy kiểm tra lại đơn hàng.",
  "payment/ADJUSTMENT_ABOVE_DEBT": {
    admin: [
      "Không thể xóa nhiều hơn khoản nợ hiện tại ({debt:money}). Hãy nhập lại.",
      "Không thể xóa nhiều hơn khoản nợ hiện tại.",
    ],
  },
  "payment/ADJUSTMENT_ALREADY_MADE": {
    admin:
      "Bút toán hoặc sai lệch này đã được điều chỉnh, hoặc đơn đã được điều chỉnh sau lần đối soát gần nhất. Hãy xem Điều chỉnh ví của người bán này.",
  },
  "payment/ADJUSTMENT_BALANCE_CHANGED": {
    admin: [
      "Số dư ví đã đổi, hiện là {balance:money}. Hãy xem các điều chỉnh gần đây trước khi xác nhận lại.",
      "Số dư ví đã đổi sau khi mở biểu mẫu. Hãy xem số dư mới và các điều chỉnh gần đây trước khi xác nhận lại.",
    ],
  },
  "payment/ADJUSTMENT_BOOKING_MISSING": {
    admin:
      "Khoản này chưa được ghi vào ví. Hãy gửi lại sự kiện, không điều chỉnh ví.",
  },
  "payment/ADJUSTMENT_KEY_TAKEN": {
    admin: "Lần gửi này trùng với một điều chỉnh khác. Hãy mở lại biểu mẫu.",
  },
  "payment/ADJUSTMENT_OTHER_ITEM_OPEN": {
    admin:
      "Đơn này còn sai lệch khác chưa sửa. Hãy sửa sai lệch đó trước, rồi chạy lại đối soát.",
  },
  "payment/ADJUSTMENT_PAYOUT_OPEN": {
    admin:
      "Người bán còn yêu cầu rút tiền chưa xong. Hãy xử lý yêu cầu đó trước.",
  },
  "payment/ADJUSTMENT_SELLER_ERASED": {
    admin: "Người bán đã xóa tài khoản, không thể cộng tiền.",
  },
  "payment/ADJUSTMENT_TARGET_UNKNOWN": {
    admin:
      "Không tìm thấy người bán hoặc bút toán này, hoặc sai lệch chưa được hai lần đối soát xác nhận.",
  },
  "payment/BANK_NOT_SUPPORTED": "Ngân hàng này chưa được hỗ trợ.",
  "payment/BANK_REFERENCE_TAKEN": {
    admin:
      "Mã giao dịch ngân hàng này đã được ghi cho khoản khác. Hãy kiểm tra lại sao kê.",
  },
  "payment/CHECKOUT_MIXED": "Các đơn này không thể thanh toán cùng nhau.",
  "payment/FUNDS_ON_HOLD": [
    "Số tiền này đang được giữ nên chưa thể rút. Hiện rút được {withdrawable:money}. Xem lý do ở mục Đang giữ.",
    "Số tiền này đang được giữ nên chưa thể rút. Xem lý do ở mục Đang giữ.",
  ],
  "payment/INSUFFICIENT_BALANCE": [
    "Số dư chỉ còn {balance:money}, không đủ để rút số tiền này.",
    "Số dư không đủ để rút số tiền này.",
  ],
  "payment/ORDER_NOT_AWAITING_PAYMENT": "Đơn này không còn chờ thanh toán.",
  "payment/PAYMENT_DEADLINE_PASSED": [
    "Đơn đã hết hạn thanh toán lúc {payment_due_at:time}. Hãy đặt lại đơn.",
    "Đơn đã hết hạn thanh toán.",
  ],
  "payment/PAYMENT_METHOD_DISABLED":
    "Phương thức thanh toán của đơn hàng hiện không khả dụng.",
  "payment/PAYOUT_ACCOUNT_ERASED": {
    admin: "Tài khoản nhận tiền đã bị xóa, chỉ có thể từ chối.",
    seller: "Tài khoản nhận tiền đã bị xóa. Hãy nhập lại thông tin tài khoản.",
  },
  "payment/PAYOUT_ACCOUNT_NAME_INVALID": [
    "Tên chủ tài khoản viết in hoa không dấu, tối đa {max_length} ký tự.",
    "Tên chủ tài khoản viết in hoa không dấu. Hãy nhập lại.",
  ],
  "payment/PAYOUT_ACCOUNT_NUMBER_INVALID": [
    "Số tài khoản gồm {min_digits} đến {max_digits} chữ số.",
    "Số tài khoản không hợp lệ. Hãy nhập lại.",
  ],
  "payment/PAYOUT_KEY_TAKEN":
    "Yêu cầu này đã được gửi với số tiền khác. Hãy tải lại trang và kiểm tra lịch sử rút tiền.",
  "payment/PAYOUT_MONEY_IS_BACK": {
    admin:
      "Khoản này đã được ghi là không thành công. Tiền đã trở lại ví người bán, hoặc nằm ở Agora nếu lúc đó người bán đã xóa tài khoản. Nếu bạn đã chuyển tiền và tiền đã trở lại ví, hãy điều chỉnh ví để trừ lại số tiền này.",
  },
  "payment/PAYOUT_NOT_BOOKED": {
    admin: "Yêu cầu rút tiền này chưa được ghi sổ. Hãy báo kỹ thuật.",
  },
  "payment/PAYOUT_STATE_CHANGED": {
    admin: "Yêu cầu này đã đổi trạng thái. Hãy tải lại danh sách.",
  },
  "payment/REFUND_ALREADY_PAID": {
    admin:
      "Đơn vị thanh toán đã trả hoặc đang trả khoản này. Không trả thủ công.",
  },
  "payment/REFUND_NOT_FAILED": {
    admin:
      "Khoản hoàn tiền này không ở trạng thái thất bại. Hãy tải lại trang.",
  },
  "payment/SELLER_BALANCE_SHORT": {
    admin: [
      "Số dư ví là {balance:money} nhưng không đủ bù phần đang bị giữ. Hãy xem ví người bán trước khi từ chối.",
      "Số dư có thể rút không đủ (tiền đã hoàn hoặc đang bị giữ). Hãy xem ví người bán trước khi từ chối.",
    ],
  },
  "payment/SELLER_BANNED": {
    seller: "Tài khoản đã bị khoá nên không thể rút tiền.",
    admin:
      "Người bán đang bị khoá. Hãy tải lại danh sách và kiểm tra trước khi giải ngân.",
  },
  "payment/SELLER_VERIFICATION_REQUIRED": "Cần xác minh danh tính để rút tiền.",
  "promotion.platform/AD_BID_TOO_HIGH": [
    "Giá thầu tối đa là {max_bid:money}. Hãy nhập thấp hơn.",
    "Giá thầu quá cao. Hãy nhập thấp hơn.",
  ],
  "promotion.platform/AD_BID_TOO_LOW": [
    "Giá thầu tối thiểu là {min_bid:money}. Hãy nhập cao hơn.",
    "Giá thầu quá thấp. Hãy nhập cao hơn.",
  ],
  "promotion.platform/AD_BUDGET_BELOW_BID": [
    "Ngân sách phải từ {bid:money} (bằng giá thầu) trở lên.",
    "Ngân sách không được thấp hơn giá thầu.",
  ],
  "promotion.platform/AD_BUDGET_SPENT": [
    "Đã chi {spent:money} trên {budget:money}, không đủ cho một lượt {bid:money}. Hãy tăng ngân sách.",
    "Ngân sách quảng cáo đã hết. Hãy tăng ngân sách.",
  ],
  "promotion.platform/AD_BUDGET_TOO_HIGH": [
    "Ngân sách tối đa là {max_budget:money}. Hãy nhập thấp hơn.",
    "Ngân sách quá cao. Hãy nhập thấp hơn.",
  ],
  "promotion.platform/AD_CAMPAIGN_ENDED":
    "Chiến dịch quảng cáo đã kết thúc. Hãy tạo chiến dịch mới.",
  "promotion.platform/AUDIT_UNAVAILABLE": {
    admin:
      "Hệ thống kiểm toán đang tạm ngưng nên chưa có thay đổi nào. Vui lòng thử lại sau.",
  },
  "promotion.platform/CAMPAIGN_CANCELLED":
    "Chiến dịch đã bị hủy. Hãy tải lại trang.",
  "promotion.platform/CAMPAIGN_ENDED": {
    admin: "Chiến dịch đã kết thúc. Hãy tải lại trang.",
  },
  "promotion.platform/CAMPAIGN_KEY_TAKEN": {
    admin:
      "Yêu cầu tạo này đã được dùng với nội dung khác. Tải lại trang để tạo yêu cầu mới.",
  },
  "promotion.platform/CAMPAIGN_NOT_SCHEDULED":
    "Flash sale đã bắt đầu hoặc đã hủy nên không sửa hay hủy được. Hãy tải lại trang.",
  "promotion.platform/FLASH_SALE_BUYER_LIMIT_INVALID":
    "Giới hạn mỗi người mua không hợp lệ. Hãy nhập số nguyên dương.",
  "promotion.platform/FLASH_SALE_END_IN_PAST":
    "Thời gian kết thúc đã qua. Hãy chọn thời điểm trong tương lai.",
  "promotion.platform/FLASH_SALE_LISTING_NOT_FOUND":
    "Không tìm thấy sản phẩm cho flash sale. Hãy chọn sản phẩm khác.",
  "promotion.platform/FLASH_SALE_LISTING_REQUIRED":
    "Hãy chọn sản phẩm cho flash sale.",
  "promotion.platform/FLASH_SALE_PERIOD_INVALID":
    "Thời gian kết thúc phải sau thời gian bắt đầu.",
  "promotion.platform/FLASH_SALE_PRICE_INVALID":
    "Giá flash sale không hợp lệ. Hãy nhập lại.",
  "promotion.platform/FLASH_SALE_PRICE_NOT_BELOW_LISTING": [
    "Giá flash sale phải thấp hơn giá đang bán {listing_price:money}. Hãy nhập thấp hơn.",
    "Giá flash sale phải thấp hơn giá đang bán. Hãy nhập thấp hơn.",
  ],
  "promotion.platform/FLASH_SALE_STOCK_CAP_INVALID":
    "Số lượng flash sale không hợp lệ. Hãy nhập số nguyên dương.",
  "promotion.platform/FLASH_SALE_VARIANT_UNKNOWN":
    "Phân loại không thuộc sản phẩm đã chọn. Hãy chọn lại.",
  "promotion.platform/LISTING_NOT_FOUND":
    "Không tìm thấy sản phẩm. Hãy tải lại trang và chọn lại.",
  "promotion.platform/LISTING_NOT_OWNED":
    "Sản phẩm này không thuộc shop của bạn. Hãy chọn sản phẩm khác.",
  "promotion.platform/LISTING_UNAVAILABLE": {
    admin:
      "Chưa kiểm tra được tin đăng vì dịch vụ tin đăng đang tạm ngưng. Vui lòng thử lại sau.",
  },
  "promotion.platform/NO_PAID_PLAN":
    "Bạn chưa có gói trả phí nên không có gì để hủy.",
  "promotion.platform/SUBSCRIPTION_BALANCE_SHORT": [
    "Số dư ví không đủ để trả phí gói {price:money}. Hãy đợi tiền bán về ví.",
    "Số dư ví không đủ để trả phí gói.",
  ],
  "promotion.platform/VOUCHER_BOUND": {
    admin: "Mã này được cấp riêng cho một người nên không thao tác được.",
  },
  "promotion.platform/VOUCHER_BOUND_TO_YOU":
    "Mã này đã được cấp riêng cho bạn, không cần lưu thêm.",
  "promotion.platform/VOUCHER_CODE_INVALID": [
    "Mã gồm {min_length} đến {max_length} ký tự, chỉ chữ không dấu và số.",
    "Mã không hợp lệ. Chỉ dùng chữ không dấu và số.",
  ],
  "promotion.platform/VOUCHER_CODE_TAKEN":
    "Mã này đã được dùng cho voucher khác. Hãy đổi mã khác.",
  "promotion.platform/VOUCHER_DISCOUNT_TYPE_REQUIRED":
    "Hãy chọn kiểu giảm giá.",
  "promotion.platform/VOUCHER_DISCOUNT_VALUE_INVALID":
    "Mức giảm không hợp lệ. Hãy nhập lại.",
  "promotion.platform/VOUCHER_ENDED":
    "Mã giảm giá đã kết thúc. Hãy chọn mã khác.",
  "promotion.platform/VOUCHER_END_IN_PAST": {
    admin: "Thời gian kết thúc đã qua. Hãy chọn thời điểm trong tương lai.",
  },
  "promotion.platform/VOUCHER_INACTIVE": {
    buyer: "Mã giảm giá đã ngừng áp dụng. Hãy chọn mã khác.",
    admin: "Voucher đã ngừng áp dụng. Hãy tải lại trang.",
  },
  "promotion.platform/VOUCHER_MAX_DISCOUNT_INVALID":
    "Mức giảm tối đa không hợp lệ. Hãy nhập lại.",
  "promotion.platform/VOUCHER_MIN_SPEND_INVALID":
    "Giá trị đơn tối thiểu không hợp lệ. Hãy nhập lại.",
  "promotion.platform/VOUCHER_NEW_USER_RULES_FIXED": {
    admin:
      "Không đổi được điều kiện của mã dành cho người mới. Hãy tạo mã mới.",
  },
  "promotion.platform/VOUCHER_NOTHING_TO_CHANGE": {
    admin: "Không có gì thay đổi. Hãy sửa ít nhất một trường.",
  },
  "promotion.platform/VOUCHER_OF_SHOP": {
    admin: "Đây là mã của shop nên không thao tác được ở đây.",
  },
  "promotion.platform/VOUCHER_PERCENT_ABOVE_MAX": [
    "Giảm tối đa {max}%. Hãy nhập thấp hơn.",
    "Phần trăm giảm quá cao. Hãy nhập thấp hơn.",
  ],
  "promotion.platform/VOUCHER_PERIOD_INVALID":
    "Thời gian kết thúc phải sau thời gian bắt đầu.",
  "promotion.platform/VOUCHER_PER_USER_LIMIT_INVALID": [
    "Mỗi người dùng được từ 1 đến {max} lượt.",
    "Số lượt mỗi người không hợp lệ. Hãy nhập lại.",
  ],
  "promotion.platform/VOUCHER_QUOTA_BELOW_CURRENT": {
    admin: [
      "Số lượt chỉ được tăng. Hiện là {quota}, đã dùng {used}. Hãy nhập cao hơn {quota}.",
      "Số lượt chỉ được tăng, không được giảm. Hãy tải lại trang và nhập cao hơn.",
    ],
  },
  "promotion.platform/VOUCHER_QUOTA_INVALID":
    "Số lượt dùng không hợp lệ. Hãy nhập lại.",
  "promotion.platform/VOUCHER_QUOTA_UNLIMITED": {
    admin: "Mã này không giới hạn lượt nên không đổi số lượt được.",
  },
  "promotion.platform/VOUCHER_SAVE_LIMIT": [
    "Bạn đã lưu đủ {limit} mã. Hãy bỏ bớt mã đã lưu.",
    "Bạn đã lưu quá nhiều mã. Hãy bỏ bớt mã đã lưu.",
  ],
  "promotion.platform/VOUCHER_STILL_RUNNING": {
    admin:
      "Chỉ xoá được voucher đã ngừng hoặc đã kết thúc. Tải lại trang để xem trạng thái.",
  },
  "referral/ALREADY_PURCHASED":
    "Chỉ tài khoản chưa có đơn hoàn thành mới nhập được mã giới thiệu.",
  "referral/ALREADY_REDEEMED": "Bạn đã nhập mã giới thiệu trước đó.",
  "referral/INVITE_LINK_NOT_DELETABLE": "Không xóa được liên kết mời bạn bè.",
  "referral/NOT_ELIGIBLE": [
    "Chỉ tài khoản mở chưa quá {max_account_age_seconds:days} ngày mới nhập được mã giới thiệu.",
    "Tài khoản này không còn nhập được mã giới thiệu.",
  ],
  "referral/REFERRER_CAPPED":
    "Mã giới thiệu này đã đạt giới hạn phần thưởng. Hãy dùng mã khác.",
  "referral/REGISTRATION_PENDING":
    "Tài khoản vừa tạo đang được xử lý. Hãy thử lại sau ít phút.",
  "referral/REWARD_NOT_HELD": {
    admin: "Phần thưởng này không còn chờ duyệt. Hãy tải lại trang.",
  },
  "referral/SELF_REFERRAL": "Bạn không thể dùng mã giới thiệu của chính mình.",
  "search/SAVED_SEARCH_TOO_LONG": [
    "Từ khóa lưu dài quá {max} ký tự. Hãy rút ngắn.",
    "Từ khóa lưu quá dài. Hãy rút ngắn.",
  ],
  "shop/BANNER_NOT_OF_SHOP":
    "Ảnh bìa này không dùng được cho shop. Hãy tải ảnh lên lại.",
  "shop/BANNER_SIZE": [
    "Ảnh bìa phải nhỏ hơn hoặc bằng {max_bytes:mb}. Hãy chọn ảnh khác.",
    "Ảnh bìa quá lớn. Hãy chọn ảnh khác.",
  ],
  "shop/BANNER_TYPE": "Ảnh bìa phải là JPEG, PNG hoặc WebP. Hãy chọn ảnh khác.",
  "shop/PROVINCE_UNKNOWN": "Tỉnh, thành đã chọn không hợp lệ. Hãy chọn lại.",
  "shop/SHOP_CHANGED":
    "Gian hàng vừa được thay đổi ở nơi khác. Hãy tải lại trang rồi sửa lại.",
  "shop/SHOP_NAME_CHARACTERS":
    "Tên shop có ký tự không được phép. Hãy đặt tên khác.",
  "shop/SHOP_NAME_LENGTH": [
    "Tên shop phải từ {min} đến {max} ký tự.",
    "Độ dài tên shop chưa phù hợp. Hãy nhập lại.",
  ],
  "shop/SHOP_NAME_REFUSED":
    "Tên shop có nội dung không được phép. Hãy đặt tên khác.",
  "shop/SHOP_TAGLINE_CHARACTERS":
    "Khẩu hiệu có ký tự không được phép. Hãy sửa lại.",
  "shop/SHOP_TAGLINE_LENGTH": [
    "Khẩu hiệu dài quá {max} ký tự. Hãy rút ngắn.",
    "Khẩu hiệu quá dài. Hãy rút ngắn.",
  ],
  "shop/SHOP_TAGLINE_REFUSED":
    "Khẩu hiệu có nội dung không được phép. Hãy sửa lại.",
  "shop/SLUG_INVALID": [
    "Đường dẫn shop gồm {min} đến {max} ký tự: chữ thường không dấu, số và dấu gạch.",
    "Đường dẫn shop không hợp lệ. Dùng chữ thường không dấu, số và dấu gạch.",
  ],
  "shop/SLUG_LIKE_ID":
    "Đường dẫn shop giống một mã hệ thống. Hãy chọn đường dẫn khác.",
  "shop/SLUG_RESERVED":
    "Đường dẫn này được giữ riêng. Hãy chọn đường dẫn khác.",
  "shop/SLUG_TAKEN":
    "Đường dẫn này đã có shop khác dùng. Hãy chọn đường dẫn khác.",
  "shop/SUSPEND_NOTE_CHARACTERS": {
    admin: "Ghi chú có ký tự không được phép. Hãy sửa lại.",
  },
  "shop/SUSPEND_NOTE_LENGTH": {
    admin: [
      "Ghi chú dài quá {max} ký tự. Hãy rút ngắn.",
      "Ghi chú quá dài. Hãy rút ngắn.",
    ],
  },
  "shop/SUSPEND_NOTE_REQUIRED": { admin: 'Hãy nhập ghi chú cho lý do "Khác".' },
  "shop/SUSPEND_REASON_REQUIRED": {
    admin: "Hãy chọn lý do tạm ngưng gian hàng.",
  },
  "shop/WARD_NOT_IN_PROVINCE":
    "Phường, xã không thuộc tỉnh, thành đã chọn. Hãy chọn lại.",
  "verification/DOCUMENT_CHANGED": {
    admin: "Người bán vừa đổi giấy tờ. Hãy tải lại trang và xem lại.",
  },
  "verification/DOCUMENT_LIMIT": [
    "Chỉ gửi được tối đa {limit} giấy tờ. Hãy bỏ bớt.",
    "Quá nhiều giấy tờ. Hãy bỏ bớt.",
  ],
  "verification/DOCUMENT_MISMATCH": {
    seller: "Tệp tải lên không khớp thông tin đã khai. Hãy tải lại tệp.",
    admin:
      "Tệp của hồ sơ không khớp thông tin đã khai. Hãy từ chối và yêu cầu nộp lại.",
  },
  "verification/DOCUMENT_NOT_UPLOADED": {
    seller: "Giấy tờ chưa tải lên xong. Hãy tải lại tệp rồi gửi.",
    admin: "Hồ sơ thiếu tệp giấy tờ. Hãy từ chối và yêu cầu nộp lại.",
  },
  "verification/OWN_SUBMISSION": {
    admin: "Bạn không được tự duyệt hồ sơ của mình. Hãy nhờ nhân viên khác.",
  },
  "verification/SUBMISSION_ALREADY_REVIEWED": {
    admin: "Hồ sơ này đã được duyệt hoặc từ chối. Hãy tải lại danh sách.",
  },
  "verification/UPLOAD_GRANT_EXPIRED":
    "Phiên tải tệp đã hết hạn. Hãy chọn và tải tệp lại.",
  "verification/UPLOAD_GRANT_INVALID": "Không nhận được tệp. Hãy tải tệp lại.",
  "verification/UPLOAD_GRANT_LIMIT": [
    "Bạn đã tải lên đủ {limit} lần cho phép. Hãy thử lại sau.",
    "Bạn đã tải tệp quá nhiều lần. Hãy thử lại sau.",
  ],
  "verification/UPLOAD_SIZE_INVALID": [
    "Tệp phải nhỏ hơn hoặc bằng {limit:mb}. Hãy chọn tệp khác.",
    "Kích thước tệp không phù hợp. Hãy chọn tệp khác.",
  ],
  "verification/UPLOAD_TYPE_INVALID":
    "Loại tệp không được nhận. Hãy chọn ảnh hoặc PDF.",
};
