export type ConfirmOutcome = "confirmed" | "invalid" | "taken" | "failed";

export const REFUSED_TEXT: Record<
  Exclude<ConfirmOutcome, "confirmed">,
  string
> = {
  invalid:
    "Link xác nhận không còn hiệu lực. Hãy yêu cầu link mới trong trang bảo mật tài khoản.",
  taken:
    "Email này đã được một tài khoản khác xác nhận. Hãy đổi sang email khác trong trang bảo mật tài khoản.",
  failed: "Chưa xác nhận được email. Vui lòng thử lại.",
};
