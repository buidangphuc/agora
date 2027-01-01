// Package staffperm is the catalogue of the permissions of staff, the same list as
// contracts/testdata/staff-permissions.json.
package staffperm

import "slices"

const (
	AuditView        = "audit.view"
	CampaignEdit     = "campaign.edit"
	CampaignView     = "campaign.view"
	CodFlagDecide    = "cod_flag.decide"
	CodFlagView      = "cod_flag.view"
	DisputeDecide    = "dispute.decide"
	DisputeView      = "dispute.view"
	EvalAdmin        = "eval.admin"
	EvalLabel        = "eval.label"
	InsightView      = "insight.view"
	KycDecide        = "kyc.decide"
	KycOpenDocument  = "kyc.open_document"
	KycView          = "kyc.view"
	ModerationDecide = "moderation.decide"
	ModerationView   = "moderation.view"
	OrderEdit        = "order.edit"
	OrderForceCancel = "order.force_cancel"
	OrderView        = "order.view"
	PaymentRefund    = "payment.refund"
	PaymentView      = "payment.view"
	PayoutDecide     = "payout.decide"
	PayoutView       = "payout.view"
	PlanView         = "plan.view"
	ReferralDecide   = "referral.decide"
	ReferralView     = "referral.view"
	RefundDecide     = "refund.decide"
	RefundView       = "refund.view"
	ReportDecide     = "report.decide"
	ReportView       = "report.view"
	ReturnDecide     = "return.decide"
	ReturnView       = "return.view"
	ReviewHide       = "review.hide"
	ReviewView       = "review.view"
	ShipmentEdit     = "shipment.edit"
	ShipmentView     = "shipment.view"
	ShopSuspend      = "shop.suspend"
	ShopView         = "shop.view"
	StaffManage      = "staff.manage"
	UserSetStatus    = "user.set_status"
	UserView         = "user.view"
	VoucherEdit      = "voucher.edit"
	VoucherView      = "voucher.view"
	WalletAdjust     = "wallet.adjust"
	WalletView       = "wallet.view"
	XuView           = "xu.view"
)

const (
	AreaAI         = "ai"
	AreaFinance    = "finance"
	AreaInsight    = "insight"
	AreaKyc        = "kyc"
	AreaModeration = "moderation"
	AreaOrder      = "order"
	AreaPlan       = "plan"
	AreaPromotion  = "promotion"
	AreaShipping   = "shipping"
	AreaShop       = "shop"
	AreaSupport    = "support"
	AreaSystem     = "system"
	AreaUser       = "user"
)

// Permission is one entry of the catalogue.
type Permission struct {
	Name      string
	Area      string
	Sensitive bool
	OwnerOnly bool
	View      string
}

var catalogue = []Permission{
	{Name: AuditView, Area: AreaSystem, Sensitive: true},
	{Name: CampaignEdit, Area: AreaPromotion, View: CampaignView},
	{Name: CampaignView, Area: AreaPromotion},
	{Name: CodFlagDecide, Area: AreaOrder, View: CodFlagView},
	{Name: CodFlagView, Area: AreaOrder},
	{Name: DisputeDecide, Area: AreaSupport, Sensitive: true, View: DisputeView},
	{Name: DisputeView, Area: AreaSupport},
	{Name: EvalAdmin, Area: AreaAI},
	{Name: EvalLabel, Area: AreaAI},
	{Name: InsightView, Area: AreaInsight},
	{Name: KycDecide, Area: AreaKyc, View: KycView},
	{Name: KycOpenDocument, Area: AreaKyc, Sensitive: true, View: KycView},
	{Name: KycView, Area: AreaKyc},
	{Name: ModerationDecide, Area: AreaModeration, View: ModerationView},
	{Name: ModerationView, Area: AreaModeration},
	{Name: OrderEdit, Area: AreaOrder, View: OrderView},
	{Name: OrderForceCancel, Area: AreaOrder, View: OrderView},
	{Name: OrderView, Area: AreaOrder},
	{Name: PaymentRefund, Area: AreaFinance, Sensitive: true, View: PaymentView},
	{Name: PaymentView, Area: AreaFinance},
	{Name: PayoutDecide, Area: AreaFinance, Sensitive: true, View: PayoutView},
	{Name: PayoutView, Area: AreaFinance},
	{Name: PlanView, Area: AreaPlan},
	{Name: ReferralDecide, Area: AreaPromotion, Sensitive: true, View: ReferralView},
	{Name: ReferralView, Area: AreaPromotion},
	{Name: RefundDecide, Area: AreaFinance, Sensitive: true, View: RefundView},
	{Name: RefundView, Area: AreaFinance},
	{Name: ReportDecide, Area: AreaModeration, View: ReportView},
	{Name: ReportView, Area: AreaModeration},
	{Name: ReturnDecide, Area: AreaOrder, Sensitive: true, View: ReturnView},
	{Name: ReturnView, Area: AreaOrder},
	{Name: ReviewHide, Area: AreaModeration, View: ReviewView},
	{Name: ReviewView, Area: AreaModeration},
	{Name: ShipmentEdit, Area: AreaShipping, View: ShipmentView},
	{Name: ShipmentView, Area: AreaShipping},
	{Name: ShopSuspend, Area: AreaShop, Sensitive: true, View: ShopView},
	{Name: ShopView, Area: AreaShop},
	{Name: StaffManage, Area: AreaSystem, OwnerOnly: true},
	{Name: UserSetStatus, Area: AreaUser, Sensitive: true, View: UserView},
	{Name: UserView, Area: AreaUser},
	{Name: VoucherEdit, Area: AreaPromotion, View: VoucherView},
	{Name: VoucherView, Area: AreaPromotion},
	{Name: WalletAdjust, Area: AreaFinance, Sensitive: true, View: WalletView},
	{Name: WalletView, Area: AreaFinance},
	{Name: XuView, Area: AreaFinance},
}

// Permissions returns the catalogue, sorted by name.
func Permissions() []Permission { return slices.Clone(catalogue) }

// All returns the names of the catalogue, sorted.
func All() []string {
	names := make([]string, len(catalogue))
	for i, p := range catalogue {
		names[i] = p.Name
	}
	return names
}

func find(name string) (Permission, bool) {
	i := slices.IndexFunc(catalogue, func(p Permission) bool { return p.Name == name })
	if i < 0 {
		return Permission{}, false
	}
	return catalogue[i], true
}

// Known reports whether name is in the catalogue.
func Known(name string) bool {
	_, ok := find(name)
	return ok
}

// Grantable reports whether a group may hold name.
func Grantable(name string) bool {
	p, ok := find(name)
	return ok && !p.OwnerOnly
}

// ViewOf returns the permission that name needs, or "".
func ViewOf(name string) string {
	p, _ := find(name)
	return p.View
}
