import type { Labels } from "./types";

export const en: Labels = {
  kycDocumentType: {
    UNSPECIFIED: "Unknown document type",
    NATIONAL_ID: "National ID card",
    PASSPORT: "Passport",
    BUSINESS_LICENSE: "Business licence",
  },
  kycRejectReason: {
    UNSPECIFIED: "Unknown reason",
    DOCUMENT_UNREADABLE: "The document cannot be read",
    DOCUMENT_EXPIRED: "The document has expired",
    DOCUMENT_MISMATCH: "The document does not match the details",
    DOCUMENT_TYPE_INVALID: "The document type is not accepted",
    SUSPECTED_FRAUD: "Suspected fraud",
    OTHER: "Other reason",
  },
  moderationReason: {
    UNSPECIFIED: "Unknown reason",
    PROHIBITED_ITEM: "Prohibited item",
    COUNTERFEIT: "Counterfeit",
    SCAM: "Scam",
    MISLEADING: "Misleading information",
    INAPPROPRIATE: "Inappropriate content",
    DUPLICATE: "Duplicate listing",
    SELLER_ENFORCEMENT: "The seller account is restricted",
    OTHER: "Other",
    SHOP_NOT_ACTIVE: "The shop is not active",
  },
  screenFlagSource: {
    UNSPECIFIED: "Unknown flag",
    KEYWORD: "Keyword: {value}",
    AI: "AI: {value}",
    AI_UNREADABLE: "AI: the check result could not be read",
  },
  disputeStatus: {
    UNSPECIFIED: "Unknown",
    OPEN: "Open",
    INVESTIGATING: "Under investigation",
    RESOLVED: "Resolved",
    REJECTED: "Rejected",
  },
  disputeRuling: {
    UNSPECIFIED: "",
    BUYER_FAVOUR: "Buyer wins",
    SELLER_FAVOUR: "Seller wins",
  },
  disputeRulingBuyer: {
    UNSPECIFIED: "",
    BUYER_FAVOUR: "Agora agreed with you",
    SELLER_FAVOUR: "Agora agreed with the seller",
  },
  voucherRefusal: {
    UNSPECIFIED: "This voucher code is not valid.",
    CODE_REQUIRED: "Please enter a voucher code.",
    CODE_NOT_FOUND: "Voucher code not found.",
    INACTIVE: "This voucher code is no longer in use.",
    NOT_STARTED: "This voucher code cannot be used yet.",
    EXPIRED: "This voucher code has expired.",
    BELOW_MIN_SPEND:
      "The order is below the minimum spend of this voucher code.",
    WRONG_SELLER: "This voucher code does not apply to this shop.",
    QUOTA_EXHAUSTED: "This voucher code has no uses left.",
    NOT_ELIGIBLE: "You are not eligible for this voucher code.",
    PER_USER_LIMIT: "You have used all your uses of this voucher code.",
    RESERVATION_RELEASED:
      "The hold on this voucher code has ended. Please apply it again.",
    UNAVAILABLE: "The voucher code could not be checked. Please try again.",
    NOT_IN_CHECKOUT: "This voucher code does not apply to this order.",
    WRONG_SLOT: "This voucher code cannot be used in this field.",
  },
  discountType: {
    UNSPECIFIED: "Unknown",
    PERCENT: "Percent off",
    FIXED: "Amount off",
  },
  voucherScope: {
    UNSPECIFIED: "Unknown",
    SHOP: "Shop",
    PLATFORM: "Whole marketplace",
  },
  voucherState: {
    UPCOMING: "Not started",
    ACTIVE: "Running",
    ENDED: "Ended",
    EXHAUSTED: "Used up",
    STOPPED: "Stopped",
  },
  listingStatus: {
    UNSPECIFIED: "Unknown",
    DRAFT: "Draft",
    PUBLISHED: "On sale",
    REJECTED: "Refused",
    PENDING_REVIEW: "Waiting for review",
    BANNED: "Locked",
    HELD: "Hidden for now",
    DELETED: "Deleted",
  },
  verificationStatus: {
    UNSPECIFIED: "Unknown",
    NOT_SUBMITTED: "No documents sent",
    PENDING: "Waiting for review",
    VERIFIED: "Verified",
    REJECTED: "Refused",
  },
  kycRejectAdvice: {
    UNSPECIFIED: "Your documents were not accepted, please send them again",
    DOCUMENT_UNREADABLE:
      "The document is blurred or unreadable, please take a clear photo",
    DOCUMENT_EXPIRED: "The document has expired, please send a valid one",
    DOCUMENT_MISMATCH: "The details on the document do not match your profile",
    DOCUMENT_TYPE_INVALID:
      "The document type is not accepted, please send the type that is asked for",
    SUSPECTED_FRAUD: "Your documents were not accepted, please send them again",
    OTHER: "Your documents were not accepted, please send them again",
  },
  campaignStatus: {
    UNSPECIFIED: "Unknown",
    SCHEDULED: "Scheduled",
    ACTIVE: "Running",
    ENDED: "Ended",
    CANCELLED: "Cancelled",
  },
  planTier: {
    UNSPECIFIED: "Unknown",
    FREE: "Free",
    PRO: "Pro",
    PREMIUM: "Premium",
  },
  adCampaignStatus: {
    UNSPECIFIED: "Unknown",
    ACTIVE: "Running",
    PAUSED: "Paused",
    ENDED: "Ended",
    PAUSED_BUDGET: "Budget used up",
  },
  shopStatus: {
    UNSPECIFIED: "Unknown",
    ACTIVE: "Selling",
    CLOSED: "Closed",
    SUSPENDED: "Suspended",
  },
  shopTheme: {
    UNSPECIFIED: "Unknown",
    DEFAULT: "Default",
    DARK: "Dark",
    FESTIVE: "Festive",
  },
  userStatus: {
    UNSPECIFIED: "Unknown",
    ACTIVE: "Active",
    RESTRICTED: "Restricted",
    SUSPENDED: "Suspended",
    BANNED: "Banned",
    DELETED: "Deleted",
  },
  userStatusReason: {
    UNSPECIFIED: "",
    POLICY_VIOLATION: "Policy violation",
    FRAUD: "Fraud",
    COUNTERFEIT: "Counterfeit",
    ABUSE: "Abuse",
    SCAM: "Scam",
    SPAM: "Spam",
    OTHER: "Other",
    EMPLOYMENT_ENDED: "Left the company",
    EMPLOYMENT_RESTORED: "Back at work",
  },
  trackingHealth: {
    UNSPECIFIED: "Unknown",
    OK: "Stable",
    DEGRADED: "Degraded",
  },
  trackingIssue: {
    UNSPECIFIED: "Unknown",
    STALE: "The data is old",
    LAGGING: "Recorded late",
    INCOMPLETE: "Listing ids are missing",
    GA4_MISSING: "No GA4 numbers yet",
    GA4_DIVERGENCE: "GA4 numbers differ",
  },
  reportStatus: {
    UNSPECIFIED: "Unknown",
    OPEN: "Open",
    ACTIONED: "Acted on",
    DISMISSED: "Dismissed",
  },
  referralRewardStatus: {
    UNSPECIFIED: "Unknown",
    PENDING: "Approved, waiting to be paid",
    RELEASED: "Paid",
    VOID: "Cancelled",
    HELD: "Waiting for a decision",
  },
  referralRewardBuyer: {
    UNSPECIFIED: "Unknown",
    PENDING: "Waiting",
    RELEASED: "Received",
    VOID: "Cancelled",
    HELD: "Under review",
  },
  referralHoldSignal: {
    UNSPECIFIED: "Other sign",
    SELF_SHOP: "The order is from the inviter's own shop",
    SAME_SHOP: "Many invited people placed their first order at one shop",
    SIGNUP_BURST: "Many invited accounts signed up within 24 hours",
    SMALL_ORDER: "The order is worth less than the reward",
  },
  referralRewardReason: {
    UNSPECIFIED: "Referral reward",
    INVITEE_FIRST_ORDER: "A friend completed a first order",
  },
  xuEntryKind: {
    UNSPECIFIED: "Unknown",
    CHECK_IN: "Daily check-in",
    REFERRAL: "Referral reward",
    EXPIRE: "Xu expired",
    SPEND: "Xu used on an order",
    RETURN: "Xu given back",
  },
  alertType: {
    UNSPECIFIED: "Unknown",
    PRICE_DROP: "Price drop",
    BACK_IN_STOCK: "Back in stock",
  },
  shareTargetType: {
    UNSPECIFIED: "Unknown",
    LISTING: "Product",
    SHOP: "Shop",
    SELLER: "Seller",
    REFERRAL: "Invitation",
  },
  consentPurpose: {
    UNSPECIFIED: "Unknown",
    ANALYTICS: "Analytics",
    MARKETING: "Marketing",
    PERSONALIZATION: "Personalisation",
    TERMS: "Terms of use",
    PRIVACY_POLICY: "Privacy policy",
    SELLER_TERMS: "Seller terms",
  },
  reviewSentiment: {
    UNSPECIFIED: "Unknown",
    POSITIVE: "Positive",
    MIXED: "Mixed",
    NEUTRAL: "Neutral",
    NEGATIVE: "Negative",
  },
  serviceHealth: {
    HEALTHY: "Healthy",
    DEGRADED: "Degraded",
    IDLE: "No traffic",
    NO_DATA: "No numbers",
  },
  notificationTitle: {
    ORDER_SHIPPED_BUYER: "Your order is on its way",
    PARCEL_OUT_FOR_DELIVERY_BUYER: "Your order is out for delivery",
    PARCEL_DELIVERED_BUYER: "Delivered",
    PARCEL_DELIVERY_FAILED_BUYER: "Delivery failed",
    PARCEL_RETURNING_BUYER: "Your parcel is going back to the shop",
    PARCEL_RETURNING_SELLER: "A parcel is coming back to you",
    ORDER_ENDED_BY_DELIVERY_BUYER: "Order cancelled, it could not be delivered",
    ORDER_ENDED_BY_DELIVERY_SELLER: "Order closed, it could not be delivered",
    UNSPECIFIED: "Notification",
    LISTING_PRICE_DROPPED_SUBSCRIBER: "Price drop!",
    LISTING_BACK_IN_STOCK_SUBSCRIBER: "Back in stock!",
    LISTING_LOW_STOCK_SELLER: "Almost out of stock",
    LISTING_APPROVED_SELLER: "Your listing was approved",
    LISTING_REJECTED_SELLER: "Your listing was refused",
    LISTING_BANNED_SELLER: "Your listing was locked",
    CHAT_MESSAGE_RECIPIENT: "New message from {senderName}",
    REFERRAL_REWARD_RELEASED_REFERRER: "You received a referral reward",
    ORDER_PLACED_SELLER: "New order",
    ORDER_PAYMENT_DUE_BUYER: "Payment is due soon",
    ORDER_SHIP_OVERDUE_SELLER: "An order is overdue for shipping",
    ORDER_COMPLETED_BUYER: "Order completed",
    RETURN_REQUESTED_SELLER: "New return request",
    ORDER_CANCELLED_UNPAID_BUYER: "Order cancelled",
    ORDER_CANCELLED_REFUND_BUYER: "Order cancelled, you will be refunded",
    ORDER_CANCELLED_SELLER: "An order of your shop was cancelled",
    REFUND_SCHEDULED_BUYER: "Your request was accepted",
    REFUND_SCHEDULED_SELLER: "A refund request was approved for you",
    RETURN_REJECTED_BUYER: "Your request was rejected",
    REFUND_DECIDED_BUYER: "Your refund was accepted",
    REFUND_DECIDED_SELLER: "An order of your shop has a refund",
    SELLER_OWES_CASH_BUYER: "The seller has to pay you in cash",
    SELLER_OWES_CASH_SELLER: "You have to pay the buyer in cash",
    SELLER_SAYS_PAID_BUYER: "The seller reports paying in cash",
    REFUND_DELAYED_BUYER: "Your refund is delayed",
    REFUND_ARRIVED_BUYER: "Your refund arrived",
    LATE_MONEY_BUYER: "A late payment will be returned",
    CASH_CLOSED_BUYER: "The cash amount was closed",
    CASH_CLOSED_SELLER: "You no longer owe a cash amount",
    ORDER_CANCELLED_ALREADY_REFUNDED_BUYER: "Order cancelled",
    REFUND_PAID_BY_HAND_BUYER: "Your refund was transferred",
    ORDER_CANCELLED_BEFORE_PAYMENT_BUYER: "Order cancelled",
    PAYOUT_APPROVED_SELLER: "Payout approved",
    PAYOUT_PAID_SELLER: "Payout transferred",
    PAYOUT_FAILED_SELLER: "Payout failed",
    PAYOUT_REJECTED_SELLER: "Payout rejected",
    MONEY_RELEASED_SELLER: "The hold of an order has ended",
    DEBT_OPENED_SELLER: "Your wallet is below zero",
    DEBT_CLOSED_SELLER: "Your wallet is no longer below zero",
    WALLET_CREDITED_SELLER: "Agora added money to your wallet",
    WALLET_DEBITED_SELLER: "Agora took money from your wallet",
    UNMATCHED_MONEY_BUYER: "Your payment will be returned",
    UNMATCHED_MONEY_ARRIVED_BUYER: "Your payment was returned",
    UNMATCHED_MONEY_BY_HAND_BUYER: "Your payment was transferred back",
    UNMATCHED_MONEY_DELAYED_BUYER: "The return of your payment is delayed",
    REFUND_REQUESTED_SELLER: "New refund request",
    REFUND_NOTHING_DUE_BUYER: "Your request was accepted",
    DISPUTE_OPENED_SELLER: "The buyer opened a dispute with Agora",
    RULED_REFUND_BUYER: "Agora upheld your dispute",
    RULED_REFUND_SELLER: "Agora upheld the dispute of the buyer",
    SELLER_OWES_RULED_BUYER: "The seller has to pay you cash",
    SELLER_OWES_RULED_SELLER: "You have to pay cash by ruling",
    DISPUTE_NOT_UPHELD_BUYER: "Dispute not upheld",
    DISPUTE_NOT_UPHELD_SELLER: "The dispute of the buyer has ended",
    DISPUTE_ENDED_BY_BUYER_SELLER: "The buyer confirmed the cash",
  },
  notificationBody: {
    ORDER_SHIPPED_BUYER:
      "Your order was handed to {brand}. Tracking code: {trackingCode}.",
    PARCEL_OUT_FOR_DELIVERY_BUYER:
      "Parcel {trackingCode} is on its way to you.",
    PARCEL_DELIVERED_BUYER:
      "Parcel {trackingCode} was delivered. Check it and confirm that you received it.",
    PARCEL_DELIVERY_FAILED_BUYER:
      "Parcel {trackingCode} could not be delivered: {parcelReason}.",
    PARCEL_RETURNING_BUYER:
      "Parcel {trackingCode} could not be delivered and is going back to the shop.",
    PARCEL_RETURNING_SELLER:
      "Parcel {trackingCode} could not be delivered and is on its way back to your shop.",
    ORDER_ENDED_BY_DELIVERY_BUYER: "{cancelReason}{refundBack}",
    ORDER_ENDED_BY_DELIVERY_SELLER: "{cancelReason}",
    UNSPECIFIED: "This notice cannot be shown here.",
    LISTING_PRICE_DROPPED_SUBSCRIBER:
      "A product you follow now costs {amount} (before: {previousAmount}).",
    LISTING_BACK_IN_STOCK_SUBSCRIBER:
      "A product you follow is back in stock. Order it while it lasts!",
    LISTING_LOW_STOCK_SELLER:
      'The product "{listingTitle}" has only {stock} left in stock.',
    LISTING_APPROVED_SELLER:
      'The product "{listingTitle}" was approved and is on sale.',
    LISTING_REJECTED_SELLER:
      'The product "{listingTitle}" was refused: {reason}. You can edit it and send it again.',
    LISTING_BANNED_SELLER: 'The product "{listingTitle}" was locked: {reason}.',
    CHAT_MESSAGE_RECIPIENT: "{messageExcerpt}",
    REFERRAL_REWARD_RELEASED_REFERRER:
      "You got {xu} because a friend completed a first order.",
    ORDER_PLACED_SELLER: "Order {orderId} worth {amount}.{shipBy}",
    ORDER_PAYMENT_DUE_BUYER:
      "Order {orderId} ({amount}) has to be paid{before}.",
    ORDER_SHIP_OVERDUE_SELLER: "Order {orderId} has not been shipped.{shipBy}",
    ORDER_COMPLETED_BUYER:
      "Order {orderId} is completed. Review the products.{returnUntil}",
    RETURN_REQUESTED_SELLER:
      "Order {orderId} has a return request{ofUnits} of {amount}. Answer it{before}.",
    ORDER_CANCELLED_UNPAID_BUYER:
      "Order {orderId}: {cancelReason} {notCharged}{xuBack}",
    ORDER_CANCELLED_REFUND_BUYER:
      "Order {orderId}: {cancelReason} You will get back {parts}.",
    ORDER_CANCELLED_SELLER:
      "Order {orderId}: {cancelReason} If you have not sent the goods, do not send them.",
    REFUND_SCHEDULED_BUYER:
      "Order {orderId}: a refund of about {parts} is fixed{latest}.",
    REFUND_SCHEDULED_SELLER:
      "Order {orderId}: a refund of {amount} is fixed{latest}.",
    RETURN_REJECTED_BUYER: "Order {orderId}: {rejectReason}.{disputeBefore}",
    REFUND_DECIDED_BUYER:
      "A refund of {parts} was accepted for order {orderId}.",
    REFUND_DECIDED_SELLER:
      "A refund of {amount} to the buyer was accepted for order {orderId}: {undoReason}.{goodsBack}",
    SELLER_OWES_CASH_BUYER:
      "Order {orderId}: the seller has to pay you {amount} in cash.{disputeFrom}{xuBack}",
    SELLER_OWES_CASH_SELLER:
      'Order {orderId}: pay {amount} to the buyer, then press "Paid".{goodsBack}',
    SELLER_SAYS_PAID_BUYER:
      "Order {orderId}: the seller reports having paid {amount}.{objectBefore}",
    REFUND_DELAYED_BUYER:
      "Order {orderId}: Agora is on it, you need to do nothing.",
    REFUND_ARRIVED_BUYER:
      "Order {orderId}: {amount} has reached {destination}.",
    LATE_MONEY_BUYER:
      "The payment{ofAmount} for order {orderId} came after the order was cancelled and will be returned in full.",
    CASH_CLOSED_BUYER:
      "Order {orderId}: Agora closed the {amount} that the seller had to pay you.",
    CASH_CLOSED_SELLER:
      "Order {orderId}: Agora closed the {amount} that you had to pay the buyer.",
    ORDER_CANCELLED_ALREADY_REFUNDED_BUYER:
      "Order {orderId}: {cancelReason} Everything in it was accepted for a refund before.",
    REFUND_PAID_BY_HAND_BUYER:
      "Order {orderId}: Agora transferred {amount} to you.",
    ORDER_CANCELLED_BEFORE_PAYMENT_BUYER:
      "Order {orderId}: {cancelReason} {maybeCharged}{xuBack}",
    PAYOUT_APPROVED_SELLER:
      "Agora will transfer {amount} to your bank account.",
    PAYOUT_PAID_SELLER:
      "Agora transferred {amount} to you. The transfer code is in your payout history.",
    PAYOUT_FAILED_SELLER:
      "The payout of {amount} is back in your wallet: {payoutFailure}.",
    PAYOUT_REJECTED_SELLER:
      "The payout of {amount} is back in your wallet: {payoutRejectReason}.",
    MONEY_RELEASED_SELLER:
      "Order {orderId}: the hold of this order on {amount} has ended. Your wallet page shows what is still held.",
    DEBT_OPENED_SELLER:
      "Your wallet is {amount} below zero: {debtCause}{ofOrder}. Your next sales will cover it.",
    DEBT_CLOSED_SELLER:
      "The debt in your wallet, {amount} at its highest, is covered.{correctionNote}",
    WALLET_CREDITED_SELLER:
      "Your wallet got {amount}{ofOrder}: {adjustmentReason}.",
    WALLET_DEBITED_SELLER:
      "Your wallet gave {amount}{ofOrder}: {adjustmentReason}.",
    UNMATCHED_MONEY_BUYER:
      "Agora received {amount}{ofOrder} and will return all of it: {unmatchedReason}.",
    UNMATCHED_MONEY_ARRIVED_BUYER:
      "{amount}{ofOrder} arrived in {destination}.",
    UNMATCHED_MONEY_BY_HAND_BUYER:
      "Agora transferred {amount}{ofOrder} to you.",
    UNMATCHED_MONEY_DELAYED_BUYER:
      "Agora is working on {amount}{ofOrder}. You do not need to do anything.",
    REFUND_REQUESTED_SELLER:
      "Order {orderId} has a request for {amount} back without a return: {undoReason}. Answer it{before}.",
    REFUND_NOTHING_DUE_BUYER:
      "Order {orderId}: the request was accepted. No further money is given back.",
    DISPUTE_OPENED_SELLER:
      "Order {orderId}: the buyer disputes {amount}. Agora is looking at it.{orderMoneyHeld}",
    RULED_REFUND_BUYER:
      "Order {orderId}: a refund of {parts} was accepted by ruling.",
    RULED_REFUND_SELLER:
      "Order {orderId}: the buyer will get {amount} back by ruling.{goodsBack}",
    SELLER_OWES_RULED_BUYER:
      'Order {orderId}: Agora requires the seller to pay you {amount}. Once you have received all of it, press "Money received".{xuBack}',
    SELLER_OWES_RULED_SELLER:
      "Order {orderId}: pay the buyer {amount}. Up to {amount} of your wallet is held until the buyer confirms receipt.{goodsBack}",
    DISPUTE_NOT_UPHELD_BUYER:
      "Order {orderId}: Agora looked at your dispute and did not uphold it.{cashForBuyer}",
    DISPUTE_NOT_UPHELD_SELLER:
      "Order {orderId}: Agora did not uphold the dispute of the buyer.{cashForSeller}",
    DISPUTE_ENDED_BY_BUYER_SELLER:
      "Order {orderId}: the buyer confirmed receiving {amount}. No money is held for this dispute any more.",
  },
  deliveryEndBuyer: {
    PARCEL_RETURNED:
      "The parcel could not be delivered, so the order was cancelled.",
    PARCEL_LOST: "The parcel was lost, so the order was cancelled.",
    PARCEL_DAMAGED: "The parcel was damaged, so the order was cancelled.",
    PICKUP_FAILED:
      "The goods could not be picked up from the shop, so the order was cancelled.",
  },
  deliveryEndSeller: {
    PARCEL_RETURNED:
      "The parcel is back at your shop. The stock was added back.",
    PARCEL_LOST: "The parcel was lost. The stock was not added back.",
    PARCEL_DAMAGED: "The parcel was damaged. The stock was not added back.",
    PICKUP_FAILED: "The goods were not picked up. The stock was added back.",
  },
  undoStage: {
    UNSPECIFIED: "Unknown",
    RETURN_WAITING_SELLER: "Waiting for the seller",
    REFUND_SCHEDULED: "Approved",
    RETURN_REJECTED: "Rejected",
    RETURN_CLOSED: "Closed",
    REFUND_BOOKING: "Refund accepted",
    MONEY_ON_THE_WAY: "Money on the way",
    MONEY_STUCK: "Transfer delayed",
    REFUND_REFUSED: "Being checked",
    MONEY_PAID: "Money arrived",
    SELLER_OWES_CASH: "Waiting for cash",
    SELLER_SAYS_PAID: "Seller reports paid",
    SELLER_OWES_RULED: "Owed by ruling",
    CASH_CLOSED: "Closed by Agora",
    CANCELLED_NOT_COLLECTED: "No payment received",
    UNDO_DONE: "Finished",
    CANCELLED_ALREADY_REFUNDED: "Nothing left to refund",
    IN_DISPUTE: "In dispute",
  },
  undoStageBuyer: {
    UNSPECIFIED: "This status cannot be read yet.",
    RETURN_WAITING_SELLER:
      "Your request was sent. The seller has to answer{before}.",
    REFUND_SCHEDULED:
      "Your request was accepted. The refund{expected} is fixed{latest}.",
    RETURN_REJECTED:
      "Your request was rejected: {rejectReason}.{disputeBefore}",
    RETURN_CLOSED: "The request was closed because the order was cancelled.",
    REFUND_BOOKING: "A refund of {parts} was accepted.",
    MONEY_ON_THE_WAY: "{money} is on the way to {destination}.",
    MONEY_STUCK:
      "The money is taking longer than expected. Agora is on it, you need to do nothing.",
    REFUND_REFUSED:
      "The refund is taking longer than expected. Agora is on it, you need to do nothing.",
    MONEY_PAID: "{money} {arrival}.",
    SELLER_OWES_CASH: "The seller has to pay you {money} in cash.{disputeFrom}",
    SELLER_SAYS_PAID: "The seller reports having paid {money}.{objectBefore}",
    SELLER_OWES_RULED:
      'Agora requires the seller to pay you {money} in cash. Once you have received all of it, press "Money received".',
    CASH_CLOSED: "Agora closed this cash amount of {money}.",
    CANCELLED_NOT_COLLECTED: "The order was cancelled. {charge}",
    UNDO_DONE: "This refund is finished.",
    CANCELLED_ALREADY_REFUNDED:
      "The order was cancelled. Everything in it was accepted for a refund before.",
    IN_DISPUTE: "Agora is looking at your dispute about {disputed}.",
  },
  undoStageSeller: {
    UNSPECIFIED: "This status cannot be read yet.",
    RETURN_WAITING_SELLER: "Waiting for your answer{before}.",
    REFUND_SCHEDULED:
      "You can refund now. The system fixes the refund{latest}.",
    RETURN_REJECTED: "Rejected: {rejectReason}.",
    RETURN_CLOSED: "The request was closed because the order was cancelled.",
    REFUND_BOOKING:
      "A refund of {total} was accepted. It is being booked, your wallet is not charged yet.",
    MONEY_ON_THE_WAY: "The money is being sent to the buyer.",
    MONEY_STUCK: "Agora is handling the transfer, you need to do nothing.",
    REFUND_REFUSED:
      "Agora is checking this refund. Your wallet is not charged yet.",
    MONEY_PAID: "{money} was refunded to the buyer in full.",
    SELLER_OWES_CASH: 'Pay {money} in cash to the buyer, then press "Paid".',
    SELLER_SAYS_PAID: "Waiting for the buyer to confirm receipt of {money}.",
    SELLER_OWES_RULED:
      "Agora requires you to pay the buyer {money} in cash. Up to {money} of your wallet is held until the buyer confirms receipt.",
    CASH_CLOSED: "Agora closed this cash amount of {money}.",
    CANCELLED_NOT_COLLECTED:
      "The order was cancelled, no money was received from the buyer.",
    UNDO_DONE: "This refund is finished.",
    CANCELLED_ALREADY_REFUNDED:
      "The order was cancelled. Everything in it was accepted for a refund before.",
    IN_DISPUTE: "The buyer disputes {disputed}. Agora is looking at it.",
  },
  undoStageStaff: {
    UNSPECIFIED: "This status cannot be read yet.",
    RETURN_WAITING_SELLER: "The seller has not answered. Answer due{at}.",
    REFUND_SCHEDULED: "Approved. The system fixes the refund{latest}.",
    RETURN_REJECTED: "Rejected: {rejectReason}.",
    RETURN_CLOSED: "The request was closed because the order was cancelled.",
    REFUND_BOOKING: "Waiting for payment to book {total}.",
    MONEY_ON_THE_WAY: "Sending {money} to the buyer.",
    MONEY_STUCK:
      "The transfer of {money} failed, handle it on the Refunds page.",
    REFUND_REFUSED: "Payment refused to book it: {refusal}.",
    MONEY_PAID: "{money} has been refunded in full.",
    SELLER_OWES_CASH: "The seller has not paid {money} in cash.",
    SELLER_SAYS_PAID:
      "The seller reports having paid {money}, waiting for the buyer to confirm.",
    SELLER_OWES_RULED: "The seller has to pay {money} by ruling.",
    CASH_CLOSED: "The cash amount of {money} was closed.",
    CANCELLED_NOT_COLLECTED: "The order was cancelled, no money was received.",
    UNDO_DONE: "This refund is finished.",
    CANCELLED_ALREADY_REFUNDED:
      "The order was cancelled. Everything in it was accepted for a refund before.",
    IN_DISPUTE: "A dispute about {disputed} is waiting for a ruling.",
  },
  undoKind: {
    UNSPECIFIED: "Refund",
    CANCEL: "Cancellation",
    RETURN: "Return",
    GOODWILL: "Goodwill refund",
  },
  returnReason: {
    UNSPECIFIED: "return",
    CHANGED_MIND: "the buyer changed their mind",
    DEFECTIVE: "defective product",
    WRONG_ITEM: "wrong product sent",
    NOT_RECEIVED: "goods not received",
    DAMAGED: "damaged product",
    OTHER: "another reason",
  },
  returnRejectReason: {
    UNSPECIFIED: "no reason given",
    NOT_AS_CLAIMED: "the goods do not have the reported problem",
    GOODS_USED: "the goods have been used",
    NOT_ENOUGH_PROOF: "not enough information to confirm it",
    SETTLED_WITH_BUYER: "both sides agreed on something else",
    OTHER: "another reason",
  },
  returnKind: {
    UNSPECIFIED: "Return",
    GOODS: "Return",
    REFUND_ONLY: "Refund without return",
  },
  returnKindChoice: {
    GOODS: "Send the goods back and get the money",
    REFUND_ONLY: "Only get the money for the goods, send nothing back",
  },
  returnKindNote: {
    REFUND_ONLY:
      "The shipping fee is not part of it. Once sent, you cannot request a further return for this order unless this request is rejected.",
    REFUND_ONLY_BLOCKED: "Does not include the shipping fee.",
    GOODS_BLOCKED:
      "This order already has a request for a refund without return, so you cannot request a further return.",
  },
  returnReasonChoice: {
    CHANGED_MIND: "I changed my mind and do not want the goods",
    DEFECTIVE: "The product is defective",
    WRONG_ITEM: "The wrong product or variant was sent",
    NOT_RECEIVED: "I have not received the goods",
    DAMAGED: "The product arrived damaged",
    OTHER: "Another reason",
  },
  quoteLine: {
    PARTS: "You get back about {parts}.",
    SHIPPING: "This includes a shipping fee of {shipping}.",
    NO_SHIPPING:
      "The shipping fee is not included. It is only given back when you return all goods of the order and the reason is a defective, damaged or wrong product.",
    CASH: "The seller pays you {money} in cash.",
    LESS: "Part of the value of the order is in another refund, so the amount is lower.",
    NOTHING: "Vouchers paid all the goods, so no money comes back.",
  },
  returnAmount: {
    MAX: "Up to {limit}",
    EMPTY: "Enter the amount you want back.",
    INVALID: "The amount has to be a whole number above 0.",
    ABOVE: "You can get back at most {limit}.",
    NOTHING_LEFT: "No money for goods is left to refund.",
  },
  noMoney: {
    RETURN_REQUESTED_SELLER:
      "Order {orderId} has a return request{ofUnits} with no money to give back. Answer it{before}.",
    REFUND_SCHEDULED_SELLER:
      "Order {orderId}: a request was approved for you, with no money to give back.",
    REFUND_DECIDED_SELLER:
      "Order {orderId}: a request was accepted with no money to give back: {undoReason}.{goodsBack}",
    BUYER_REFUND_SCHEDULED: "Your request was accepted and is fixed{latest}.",
    BUYER_REFUND_BOOKING: "Your request was accepted.",
    SELLER_REFUND_BOOKING: "The request was accepted. Being booked.",
    STAFF_REFUND_BOOKING: "Waiting for payment to book it.",
    DISPUTE_OPENED_SELLER:
      "Order {orderId}: a dispute is open. Agora is looking at it.{orderMoneyHeld}",
    BUYER_IN_DISPUTE: "Agora is looking at your dispute.",
    SELLER_IN_DISPUTE: "The buyer opened a dispute. Agora is looking at it.",
    STAFF_IN_DISPUTE: "A dispute is waiting for a ruling.",
  },
  undoRefusal: {
    UNSPECIFIED: "reason unknown",
    INVALID_UNDO: "the refund record is not valid, tell engineering",
    NO_SETTLED_PAYMENT: "no collected payment was found",
    SALE_MISMATCH: "the order does not match the collected payment",
    ABOVE_PAYMENT: "more than is left of the collected payment",
    ABOVE_RECEIPT: "more than the money received",
  },
  undoQueue: {
    UNSPECIFIED: "Unknown",
    WAITING_SELLER: "Waiting for the seller",
    NOT_BOOKED: "Waiting to be booked",
    REFUSED: "Booking refused",
    STUCK: "Transfer failed",
    ON_THE_WAY: "Money on the way",
    SELLER_OWES: "Waiting for cash",
    OWES_RULED: "Owed by ruling",
    IN_DISPUTE: "In dispute",
  },
  undoAction: {
    UNSPECIFIED: "Unknown",
    APPROVE: "Approve",
    REJECT: "Reject",
    REFUND_NOW: "Refund now",
    REPORT_CASH_PAID: "Paid",
    CONFIRM_CASH: "Money received",
    DISPUTE: "Dispute with Agora",
    CLOSE_CASH: "Close the cash amount",
    RETRY_BOOKING: "Book again",
    REQUEST_RETURN: "Request a return",
    CANCEL_ORDER: "Cancel order",
    RECORD_GOODS_BACK: "Restock",
    CLOSE_DISPUTE_HOLD: "Close the hold",
  },
  refundDestination: {
    MOCK_MOMO: "your e-wallet",
    MOCK_BANK: "your bank account",
    MOCK_CARD: "your card",
    OTHER: "the source you paid from",
  },
  undoFact: {
    XU_COMING: "{xu} will come back to your xu account.",
    XU_RETURNED: "{xu} was returned to your xu account.",
    LESS_THAN_ASKED:
      "Asked {asked}, accepted {total} because what is left of the order is not enough.",
    LATE_MONEY:
      "The money came in after the order was cancelled, so it goes back in full.",
    BORNE_BY_AGORA: "Agora bears this refund.",
    WALLET: "Your wallet was charged {amount}.",
    WALLET_ADDED: "{amount} was added to your wallet.",
    PARTS_UNKNOWN: "The refund amount could not be calculated yet.",
    BOOKING_REFUSED: "Payment refused to book it: {refusal}.",
    BOOKING_WAITING: "Waiting for payment to book it.",
    SHIPPING: "This includes a shipping fee of {shipping}.",
    SHIPPING_OF_TOTAL:
      "The total refund of {total} includes a shipping fee of {shipping}.",
    NOTHING_DUE: "Vouchers paid all the goods, so no money comes back.",
    NOTHING_MORE:
      "The value of the order is in other refunds, so this request gives no more money.",
    WITHOUT_GOODS_BUYER:
      "The shipping fee is not part of it. You cannot request a further return for this order.",
    WITHOUT_GOODS_SELLER:
      "The shipping fee is not part of it. The buyer cannot request a further return for this order.",
    WITHOUT_GOODS_STAFF:
      "The shipping fee is not part of it. Only a goodwill refund gives this fee back. The buyer cannot request a further return for this order.",
    GOODS_BACK_ASKED:
      "When the goods are back, say how many units can be sold again.",
    GOODS_BACK_AWAITED:
      "The seller has not said how many units can be sold again.",
    STOCK_OWED: "Units going back into stock: {units}.",
    STOCK_RETURNED: "Units recorded for sale again: {units}.",
    STOCK_WRITTEN_OFF: "No unit can be sold again.",
    DISPUTE_CASH_REPORTED: "The seller reports having paid {money}.",
    ORDER_MONEY_HELD:
      "The money of this order is held until there is a result.",
    AWARDED_PART: "{asked} was asked for, Agora awarded {awarded} by ruling.",
    AWARDED: "Agora awarded {awarded} by ruling.",
    DISPUTE_UNCONFIRMED:
      "Money is held but no notice of a dispute has arrived.",
  },
  phrase: {
    VOUCHER_MIN_SPEND:
      "The order is below the {minSpend} minimum of this voucher.",
    BEFORE: " before {deadline}",
    AT: ": {deadline}",
    AT_NONE: " not set yet",
    LATEST: " by {deadline} at the latest",
    DISPUTE_BEFORE: " You can dispute it before {deadline}.",
    DISPUTE_FROM:
      " If you have not received it, you can dispute from {deadline}.",
    OBJECT_BEFORE: " If you have not received it, say so before {deadline}.",
    EXPECTED: " of {parts}",
    OF_AMOUNT: " of {amount}",
    XU_BACK: " {xu} will come back to your xu account.",
    SHIP_BY: " Ship by: {deadline}.",
    RETURN_UNTIL: " You can return it until {deadline}.",
    REFUND_BACK: " You will get back {parts}.",
    PARTS_BOTH: "{money} and {xu}",
    CHARGE_MAYBE_PAID:
      "Agora has not received a payment. If you paid, the money will be returned in full.",
    CHARGE_NOT_TAKEN: "You have not been charged.",
    ARRIVAL_BY_HAND: "was transferred to you by Agora",
    ARRIVAL_TO: "has reached {destination}",
    ORDER_DELIVERED: "Delivered",
    PAID_BY_HAND: "Paid by hand",
    ORDER_REFUND: "Refund of the order",
    OF_ORDER: " of order {orderId}",
    CORRECTION_NOTE: " Reason: {adjustmentReason}.",
    UNITS: "Units: {units}",
    OF_UNITS: " (units: {units})",
    GOODS_BACK:
      " When the goods are back (units: {units}), say how many can be sold again.",
    ORDER_MONEY_HELD:
      " The money of this order is held until there is a result.",
    CASH_OWED_BUYER: " The seller still has to pay you {amount} in cash.",
    CASH_SAID_BUYER: " The seller reports having paid {amount}.",
    CASH_DISPUTE_BEFORE:
      " If you have not received it, dispute before {deadline}.",
    CASH_CLOSED_BUYER: " The seller no longer has to pay you {amount}.",
    CASH_OWED_SELLER: " You still have to pay the buyer {amount} in cash.",
    CASH_SAID_SELLER: " Wait for the buyer to confirm receiving {amount}.",
    CASH_CLOSED_SELLER: " You no longer have to pay {amount}.",
  },
  chatNotice: {
    UNNAMED: "New message",
    ERASED: "This content was deleted",
  },
  quickReply: {
    UNSPECIFIED: "Unknown",
    IN_STOCK: "Hello, this product is still in stock!",
    MORE_PHOTOS: "Would you like to see more photos?",
    VIEW_IN_PERSON: "You can view the property or product in person.",
    LEAVE_PHONE: "Leave your phone number and the shop will contact you soon.",
  },
  planAnalytics: {
    UNSPECIFIED: "Unknown",
    BASIC: "Basic statistics",
    ADVANCED: "Advanced statistics",
  },
  providerRefundError: {
    UNSPECIFIED: "Unknown reason",
    NO_ANSWER: "The payment provider did not answer",
    NO_PROVIDER: "The payment provider is no longer configured",
    REFUSED: "The payment provider refused",
  },
  planBenefit: {
    LISTINGS: "Up to {count} listings",
    LISTINGS_UNLIMITED: "Unlimited listings",
    FEATURED: "{count} featured listings per month",
    FEATURED_UNLIMITED: "Unlimited featured listings",
    PRIORITY_SUPPORT: "Priority support",
  },
  orderStatus: {
    UNSPECIFIED: "Unknown",
    PENDING: "Pending",
    PAID: "Paid",
    SHIPPED: "Shipped",
    COMPLETED: "Completed",
    CANCELLED: "Cancelled",
  },
  returnStatus: {
    UNSPECIFIED: "Unknown",
    PENDING: "Waiting for approval",
    APPROVED: "Approved",
    REJECTED: "Rejected",
    REFUND_DECIDED: "Refund accepted",
    CLOSED: "Closed",
  },
  sagaStepKind: {
    UNSPECIFIED: "Unknown step",
    ORDER_CREATED: "Order created",
    STOCK_RESERVED: "Stock reserved",
    PAYMENT: "Payment",
    CONFIRMATION: "Confirmation and shipping",
    COMPENSATION: "Undone and stock returned",
  },
  sagaStepStatus: {
    UNSPECIFIED: "Unknown",
    PENDING: "Waiting",
    SUCCESS: "Succeeded",
    SKIPPED: "Skipped",
    COMPENSATED: "Undone",
  },
  sellerCodFlagStatus: {
    UNSPECIFIED: "Unknown",
    OPEN: "Waiting",
    RESOLVED: "Closed",
  },
  sellerCodFlagOutcome: {
    UNSPECIFIED: "Unknown",
    DISMISSED: "Dismissed",
    ACTIONED: "Handled",
  },
  paymentMethod: {
    UNSPECIFIED: "Unknown",
    COD: "Cash on delivery",
    MOCK_MOMO: "E-wallet (test)",
    MOCK_BANK: "Bank transfer (test)",
    MOCK_CARD: "Card (test)",
    NOT_NEEDED: "No payment needed",
  },
  paymentStatus: {
    UNSPECIFIED: "Unknown",
    PENDING: "Waiting for payment",
    PAID: "Paid",
    FAILED: "Payment failed",
    REFUNDED: "Full refund accepted",
    PARTIALLY_REFUNDED: "Partial refund accepted",
    CANCELLED: "Cancelled",
  },
  paymentRefundSource: {
    UNSPECIFIED: "Unknown",
    SELLER_OR_ADMIN: "Goodwill refund",
    RETURN: "Request of the buyer",
    ORDER_CANCEL: "Order cancelled",
  },
  payoutStatus: {
    UNSPECIFIED: "Unknown",
    PENDING: "Waiting",
    PROCESSING: "Processing",
    COMPLETED: "Transferred",
    REJECTED: "Rejected",
    FAILED: "Failed",
  },
  walletTransactionType: {
    UNSPECIFIED: "Unknown",
    ORDER_SETTLEMENT: "Order settlement",
    PAYOUT: "Payout",
    REFUND_DEDUCTION: "Refund to the buyer",
    COMMISSION: "Commission",
    COMMISSION_REVERSAL: "Commission returned",
    SUBSCRIPTION_FEE: "Seller plan fee",
    AD_SPEND: "Advertising cost",
    PLATFORM_VOUCHER_CLAWBACK: "Platform voucher support taken back",
    XU_CLAWBACK: "Part paid with xu taken back",
    COD_PLATFORM_SHARE: "Agora pays the xu and platform voucher part",
    COD_SHARE_REVERSAL:
      "Xu and platform voucher part of a cash order taken back",
    COMPENSATION: "Agora compensates a refund",
    ADJUSTMENT: "Correction by Agora",
    DEBT_REPAID: "Transfer meant for a debt",
    DEBT_WRITTEN_OFF: "Debt written off",
  },
  walletEntryStatus: {
    UNSPECIFIED: "Unknown",
    PENDING: "Processing",
    COMPLETED: "Completed",
    REJECTED: "Rejected",
    FAILED: "Failed",
  },
  providerRefundStatus: {
    UNSPECIFIED: "Unknown",
    REQUESTED: "Waiting to be sent",
    SENT: "On its way",
    SUCCEEDED: "Refunded",
    FAILED: "Failed",
  },
  unmatchedMoneyReason: {
    UNSPECIFIED: "Unknown",
    ORDER_CANCELLED: "Order cancelled before the money came",
    ORDER_NOT_PENDING: "Order no longer waits for payment",
    ALREADY_PAID: "Order already paid",
    WRONG_AMOUNT: "Wrong amount",
    DUPLICATE_PAYMENT: "Buyer paid twice",
    UNKNOWN_ATTEMPT: "Payment session not found",
  },
  payoutFailure: {
    ACCOUNT_NOT_FOUND: "the bank did not find the account",
    ACCOUNT_CLOSED: "the account is closed",
    NAME_MISMATCH: "the name of the account does not match",
    BANK_REFUSED: "the bank refused the transfer",
    NOT_SENT: "Agora stopped it before the transfer",
    RETURNED_BY_BANK: "the bank returned the money after the transfer",
    UNSPECIFIED: "reason unknown",
  },
  payoutRejectReason: {
    WRONG_ACCOUNT: "the bank details are not right",
    NOT_COVERED:
      "the money that can be paid out does not cover it, because it was refunded or is on hold",
    UNDER_REVIEW: "Agora is reviewing your shop",
    ON_REQUEST: "you asked to cancel it",
    OTHER: "another reason, please contact Agora",
    UNSPECIFIED: "no reason given",
  },
  sellerDebtCause: {
    REFUND: "a refund to the buyer",
    CORRECTION: "Agora corrected a wrong booking",
    UNSPECIFIED: "reason unknown",
  },
  adjustmentReason: {
    WRONG_BOOKING: "Agora corrected a wrong booking",
    DEBT_REPAID: "Agora received a transfer meant for a debt",
    DEBT_WRITTEN_OFF: "a write-off by Agora",
    UNSPECIFIED: "no reason given",
  },
  unmatchedMoneyReasonBuyer: {
    ORDER_CANCELLED: "the order was cancelled before the money came",
    ORDER_NOT_PENDING: "the order no longer waits for a payment",
    ALREADY_PAID: "the order was paid before",
    WRONG_AMOUNT: "the amount is not the one to pay",
    DUPLICATE_PAYMENT: "you paid twice",
    UNKNOWN_ATTEMPT: "the payment was not found",
    UNSPECIFIED: "reason unknown",
  },
  reconciliationRule: {
    SETTLEMENT_ENTRY: "Credit of the order",
    COD_SHARE: "Agora's part of a cash order",
    UNDO_BATCH: "Booking of a refund",
    ORDER_ZERO: "Order with all goods undone",
    PAYOUT_ENTRY: "Booking of a payout",
    UNSPECIFIED: "Unknown",
  },
  payoutStatusStaff: {
    PENDING: "To approve",
    PROCESSING: "To transfer",
    COMPLETED: "Transferred",
    FAILED: "Failed",
    REJECTED: "Rejected",
    UNSPECIFIED: "Unknown",
  },
  erasedText: {
    MESSAGE: "This message was deleted",
    PERSON: "Deleted user",
    ACCOUNT: "Erased",
  },
  unknown: "Unknown",
};
