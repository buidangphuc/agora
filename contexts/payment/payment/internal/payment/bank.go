package payment

import "slices"

var payoutBanks = []string{"ACB", "BIDV", "CTG", "MB", "STB", "TCB", "TPB", "VBA", "VCB", "VPB"}

func PayoutBankCodes() []string { return slices.Clone(payoutBanks) }

func KnownBank(code string) bool { return slices.Contains(payoutBanks, code) }
