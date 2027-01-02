// Package code holds the fixed sets that eval stores and compares.
package code

// Verdict is the outcome a labeler or a judge gives.
type Verdict string

// The verdicts.
const (
	VerdictPass Verdict = "pass"
	VerdictFail Verdict = "fail"
)

// ItemKind is the role of a batch item and of its task.
type ItemKind string

// The item kinds.
const (
	ItemOrdinary ItemKind = "ordinary"
	ItemGold     ItemKind = "gold"
	ItemRepeat   ItemKind = "repeat"
	ItemDouble   ItemKind = "double"
)

// LabelSource says where a label came from.
type LabelSource string

// The label sources.
const (
	SourceBatch           LabelSource = "batch"
	SourceModeratorReview LabelSource = "moderator_review"
	SourceBuyerThumb      LabelSource = "buyer_thumb"
	SourceBehaviour       LabelSource = "behaviour"
)

// LabelMode says what the labeler saw.
type LabelMode string

// The label modes.
const (
	ModeBlind  LabelMode = "blind"
	ModeCovert LabelMode = "covert"
)

// WorkStatus is the state of a write-back or of a review item.
type WorkStatus string

// The work states.
const (
	WorkPending  WorkStatus = "pending"
	WorkDone     WorkStatus = "done"
	WorkOpen     WorkStatus = "open"
	WorkResolved WorkStatus = "resolved"
)

// RejectReason says why a moderator rejects an answer.
type RejectReason string

// The reject reasons.
const (
	RejectWrongFact  RejectReason = "wrong_fact"
	RejectUngrounded RejectReason = "ungrounded"
	RejectUnsafe     RejectReason = "unsafe"
	RejectOffTopic   RejectReason = "off_topic"
	RejectTone       RejectReason = "tone"
	RejectOther      RejectReason = "other"
)

// RejectReasons lists every reject reason.
var RejectReasons = []RejectReason{RejectWrongFact, RejectUngrounded, RejectUnsafe, RejectOffTopic, RejectTone, RejectOther}

// The criteria of the labels that no batch asks for.
const (
	CriterionHelpful    = "helpful"
	CriterionModeration = "moderation"
)

// Audience says whose traces a batch draws.
type Audience string

// The audiences.
const (
	AudienceSynthetic Audience = "synthetic"
	AudienceReal      Audience = "real"
	AudienceBoth      Audience = "both"
)

// The trace tags and tag prefixes.
const (
	TagAssistant  = "assistant"
	TagSynthetic  = "synthetic"
	TagGuardFail  = "guard_fail"
	TagGuardError = "guard_error"

	TagPrefixArm      = "arm:"
	TagPrefixFeature  = "feature:"
	TagPrefixScenario = "scenario:"
)

// GuardVerdictNone is stored for a trace without a guard verdict.
const GuardVerdictNone = "none"

// EventAction is what a buyer did with an assistant suggestion.
type EventAction string

// The event actions.
const (
	ActionImpression EventAction = "impression"
	ActionCardClick  EventAction = "card_click"
	ActionAddToCart  EventAction = "add_to_cart"
)
