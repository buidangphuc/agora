package store

// ListingStatus is the stored status of a listing: the enumtext form of the contract enum.
type ListingStatus string

const (
	StatusDraft         ListingStatus = "draft"
	StatusPublished     ListingStatus = "published"
	StatusRejected      ListingStatus = "rejected"
	StatusPendingReview ListingStatus = "pending_review"
	StatusBanned        ListingStatus = "banned"
	StatusHeld          ListingStatus = "held"
)
