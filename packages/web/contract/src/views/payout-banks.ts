export const PAYOUT_BANKS = [
  { value: "VCB", label: "Vietcombank" },
  { value: "CTG", label: "VietinBank" },
  { value: "BIDV", label: "BIDV" },
  { value: "VBA", label: "Agribank" },
  { value: "TCB", label: "Techcombank" },
  { value: "MB", label: "MB Bank" },
  { value: "ACB", label: "ACB" },
  { value: "VPB", label: "VPBank" },
  { value: "TPB", label: "TPBank" },
  { value: "STB", label: "Sacombank" },
];

const nameOf = (code: string): string | undefined =>
  PAYOUT_BANKS.find((bank) => bank.value === code)?.label;

export function isPayoutBank(code: string): boolean {
  return nameOf(code) !== undefined;
}

export function payoutBankName(code: string): string {
  return nameOf(code) ?? `Ngân hàng không xác định (${code})`;
}
