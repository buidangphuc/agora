import type { RefusalTable } from "./refusals";

export const refusalsEn: RefusalTable = {
  "ai/ASSISTANT_MESSAGE_LENGTH": [
    "The message is longer than {max} characters. Shorten it and send again.",
    "The message is too long. Shorten it and send again.",
  ],
  "chat/CHAT_MESSAGE_EMPTY": "The message is empty. Write something and send.",
  "chat/CHAT_MESSAGE_LENGTH": [
    "The message is longer than {max} characters. Split it into several messages.",
    "The message is too long. Split it into several messages.",
  ],
  "chat/CHAT_OWN_SHOP": "This is your own shop, so you cannot message it.",
  "chat/CHAT_PAYLOAD_REFUSED":
    "A message cannot carry this attachment. Send text only.",
  "chat/CHAT_SELLER_NOT_OF_LISTING":
    "This product does not belong to the shop of this chat. Open the chat again from the product page.",
  "engagement/ANSWER_TOO_LONG": [
    "The answer is longer than {limit} characters. Shorten it and send again.",
    "The answer is too long. Shorten it and send again.",
  ],
  "engagement/AWARD_INVALID": {
    admin: [
      {
        when: ["award_fixed", "true"],
        text: "The refund must be exactly {award_limit:money}. Correct the amount.",
      },
      {
        when: ["award_fixed", "false"],
        text: "The refund must be above 0 and at most {award_limit:money}. Correct the amount.",
      },
      "The refund amount is not valid. Reload the page and type it again.",
    ],
  },
  "engagement/COLLECTION_NAME_TOO_LONG": [
    "The collection name is longer than {limit} characters. Shorten it and send again.",
    "The collection name is too long. Shorten it and send again.",
  ],
  "engagement/DISPUTE_CLOSED": {
    admin: "This dispute is closed. Reload the page to see the result.",
  },
  "engagement/DISPUTE_NOTE_REQUIRED":
    'Describe the problem when you choose "Other".',
  "engagement/DISPUTE_NOTE_TOO_LONG": [
    "The text of the complaint is longer than {limit} characters. Shorten it and send again.",
    "The text of the complaint is too long. Shorten it and send again.",
  ],
  "engagement/DISPUTE_NOT_ALLOWED":
    "This cannot be disputed at the moment. Reload the page to see the current state.",
  "engagement/DISPUTE_OPEN": "There is already an open dispute for this.",
  "engagement/DISPUTE_STATE_CHANGED": {
    admin: "The dispute just changed state. Reload the page and try again.",
  },
  "engagement/DISPUTE_TRANSITION_NOT_ALLOWED": {
    admin:
      "This dispute is not under investigation yet. Start the investigation before you rule.",
  },
  "engagement/EVIDENCE_TOO_MANY": [
    "At most {limit} evidence pictures. Remove some.",
    "Too many evidence pictures. Remove some.",
  ],
  "engagement/MODERATION_NOTE_REQUIRED": {
    admin: 'Write a note for the reason "Other".',
  },
  "engagement/MODERATION_NOTE_TOO_LONG": {
    admin: [
      "The note is longer than {limit} characters. Shorten it and send again.",
      "The note is too long. Shorten it and send again.",
    ],
  },
  "engagement/PICTURE_NOT_UPLOADED":
    "A picture did not finish uploading or was uploaded too long ago. Upload it again and send.",
  "engagement/PICTURE_NOT_YOURS":
    "This picture cannot be used. Choose and upload it again.",
  "engagement/PICTURE_OBJECT_MISMATCH":
    "The uploaded picture does not match the chosen file. Upload it again.",
  "engagement/PICTURE_SIZE": [
    "The picture must not be empty and must be at most {max_bytes:mb}. Choose another one.",
    "The picture is empty or too large. Choose another one.",
  ],
  "engagement/PICTURE_TYPE_NOT_ALLOWED":
    "Only JPEG, PNG or WebP pictures. Choose another one.",
  "engagement/PICTURE_UPLOAD_LIMIT": [
    "You have {limit} pictures that you chose but did not send with a review or a dispute. Try again in a few hours.",
    "You have too many pictures that you chose but did not send. Try again in a few hours.",
  ],
  "engagement/QA_TEXT_REFUSED":
    "The text has a phone number, an email address, a link or a word that is not allowed. Change it and send again.",
  "engagement/QUESTION_TOO_LONG": [
    "The question is longer than {limit} characters. Shorten it and send again.",
    "The question is too long. Shorten it and send again.",
  ],
  "engagement/REPLY_TOO_LONG": [
    "The reply is longer than {limit} characters. Shorten it and send again.",
    "The reply is too long. Shorten it and send again.",
  ],
  "engagement/REPORT_CAP_REACHED": [
    "You have {limit} reports waiting. Send more after they are handled.",
    "You have too many reports waiting. Send more after they are handled.",
  ],
  "engagement/REPORT_CLOSED": {
    admin: "This report is already handled. Reload the page.",
  },
  "engagement/REPORT_NOTE_REQUIRED":
    'Describe the problem when you choose "Other".',
  "engagement/REPORT_NOTE_TOO_LONG": [
    "The note of the report is longer than {limit} characters. Shorten it and send again.",
    "The note of the report is too long. Shorten it and send again.",
  ],
  "engagement/REPORT_OWN_LISTING": "You cannot report your own product.",
  "engagement/REPORT_RESOLUTION_TOO_LONG": {
    admin: [
      "The resolution of the report is longer than {limit} characters. Shorten it and send again.",
      "The resolution of the report is too long. Shorten it and send again.",
    ],
  },
  "engagement/RESOLUTION_TOO_LONG": {
    admin: [
      "The resolution is longer than {limit} characters. Shorten it and send again.",
      "The resolution is too long. Shorten it and send again.",
    ],
  },
  "engagement/REVIEW_COMMENT_TOO_LONG": [
    "The review is longer than {limit} characters. Shorten it and send again.",
    "The review is too long. Shorten it and send again.",
  ],
  "engagement/REVIEW_EXISTS":
    "You have already reviewed this product for this order.",
  "engagement/REVIEW_NOT_ELIGIBLE":
    "You can only review a product from your own completed order.",
  "engagement/REVIEW_PICTURES_TOO_MANY": [
    "At most {limit} review pictures. Remove some.",
    "Too many review pictures. Remove some.",
  ],
  "engagement/REVIEW_REPLY_EXISTS":
    "This review already has a reply. Reload the page.",
  "engagement/REVIEW_TEXT_REFUSED":
    "The text has a phone number, an email address, a link or a word that is not allowed. Change it and send again.",
  "eval/AUDIENCE_REQUIRED": {
    admin: "Choose the source of the data: synthetic, real or both.",
  },
  "eval/BATCH_RATIO_RANGE": {
    admin: [
      "The ratio must be from 0 to {max}. Type it again.",
      "The ratio is out of range. Type it again.",
    ],
  },
  "eval/BATCH_SIZE_RANGE": {
    admin: [
      "The batch size must be from {min} to {max}.",
      "The batch size is out of range. Type it again.",
    ],
  },
  "eval/CRITERION_UNKNOWN": {
    admin: "The criterion does not exist. Reload the page and choose again.",
  },
  "eval/CRITIQUE_LENGTH": {
    admin: [
      "The critique is longer than {max} characters. Shorten it.",
      "The critique is too long. Shorten it.",
    ],
  },
  "eval/CRITIQUE_REQUIRED": { admin: "Write the critique." },
  "eval/DAY_FORM": {
    admin: "The day is not in the right form. Choose it again.",
  },
  "eval/DAY_ORDER": { admin: "The first day must not be after the last day." },
  "eval/EDITED_ANSWER_LENGTH": {
    admin: [
      "The edited answer is longer than {max} characters. Shorten it.",
      "The edited answer is too long. Shorten it.",
    ],
  },
  "eval/FEATURE_UNKNOWN": {
    admin: "The feature does not exist. Reload the page and choose again.",
  },
  "eval/JUDGE_UNKNOWN": {
    admin: "The judge does not exist. Reload the page and choose again.",
  },
  "eval/REJECT_NOTE_LENGTH": {
    admin: [
      "The note is longer than {max} characters. Shorten it.",
      "The note is too long. Shorten it.",
    ],
  },
  "eval/REJECT_NOTE_REQUIRED": {
    admin: 'Write a note for the reason "Other".',
  },
  "eval/REJECT_REASON_NOT_ALLOWED": {
    admin: "A reject reason is only for a rejected answer.",
  },
  "eval/REJECT_REASON_REQUIRED": { admin: "Choose why you reject." },
  "eval/REVIEW_ITEM_RESOLVED": {
    admin: "This item is already handled. Reload the page.",
  },
  "eval/TASK_ANSWERED": {
    admin:
      "You have already answered this task. Reload the page for the next one.",
  },
  "eval/VERDICT_REQUIRED": { admin: "Choose a verdict." },
  "identity.platform/USER_ERASED": {
    admin: "This account is erased. Reload the page.",
  },
  "identity/ACCOUNT_EXISTS": {
    admin:
      "This phone number or email already has an account. Use another one.",
  },
  "identity/ACCOUNT_LOCKED": {
    admin: "The account is locked. Contact an owner of the platform.",
    shipping: "The account is locked. Contact an owner of the platform.",
    all: "The account is locked, so you cannot sign in.",
  },
  "identity/ACCOUNT_NOT_ACTIVE":
    "The account is restricted or locked, so the seller app cannot be opened yet.",
  "identity/CURRENT_PASSWORD_WRONG":
    "The current password is wrong. Type it again.",
  "identity/DISPLAY_NAME_INVALID": [
    "The display name has at most {limit} characters and no hidden characters. Type it again by hand.",
    "The display name is not valid. Type it again.",
  ],
  "identity/EMAIL_INVALID": "The email address is not valid. Type it again.",
  "identity/EMAIL_TAKEN":
    "This email is used by another account. Use another one.",
  "identity/EMPLOYMENT_ENDED": {
    admin: "This person no longer works here. Reload the page.",
  },
  "identity/EMPLOYMENT_NOT_ENDED": {
    admin:
      "This person already works here, so there is nothing to restore. Reload the page.",
  },
  "identity/GROUP_DESCRIPTION_TOO_LONG": {
    admin: [
      "The group description is longer than {limit} characters. Shorten it.",
      "The group description is too long. Shorten it.",
    ],
  },
  "identity/GROUP_LIMIT": {
    admin: [
      "Each staff member can be in at most {limit} groups. Clear some of them.",
      "Too many groups are chosen for this staff member. Clear some of them.",
    ],
  },
  "identity/GROUP_NAME_INVALID": {
    admin: [
      "The group name is required, at most {limit} characters.",
      "The group name is not valid. Type it again.",
    ],
  },
  "identity/GROUP_NAME_TAKEN": {
    admin: "A group has this name. Choose another.",
  },
  "identity/GROUP_UNKNOWN": {
    admin: "The group does not exist. Reload the page.",
  },
  "identity/HANDOFF_LIMIT": [
    "More than {limit} switches in a short time. Wait a few minutes and try again.",
    "Too many switches. Wait a few minutes and try again.",
  ],
  "identity/LAST_OWNER": {
    admin: "There is no other active owner. Make somebody else an owner first.",
  },
  "identity/LOGIN_BACKOFF": [
    "There were too many wrong tries for this phone number or email. Try again after {retry_at:time}.",
    "There were too many wrong tries for this phone number or email. Wait about half a minute and try again.",
  ],
  "identity/MAIL_LIMIT": [
    "Another email cannot be sent yet. Try again after {retry_at:time}.",
    "Another email cannot be sent yet. Wait a while and try again.",
  ],
  "identity/NOT_ACTIVE_OWNER": {
    admin: "Only an active owner can do this. Ask an owner.",
  },
  "identity/NO_PENDING_DELETION":
    "No deletion of the account is pending. Reload the page.",
  "identity/NO_PENDING_EMAIL": "No email is waiting to be confirmed.",
  "identity/OPEN_ORDERS":
    "The account cannot be deleted yet: an order is not finished.",
  "identity/OPEN_REFUNDS":
    "The account cannot be deleted yet: a refund is not finished.",
  "identity/OPEN_RETURNS":
    "The account cannot be deleted yet: a return is not finished.",
  "identity/OWNER_NOT_ELIGIBLE": {
    admin:
      "Only active staff whose account does not buy or sell can become an owner. Choose somebody else.",
  },
  "identity/OWNER_SHOPS": {
    admin: "This account buys or sells, so it cannot become a staff account.",
  },
  "identity/OWN_PASSWORD_RESET": {
    admin: "You cannot issue a new password for yourself.",
  },
  "identity/OWN_STATUS": {
    admin: "You cannot change the state of your own account.",
  },
  "identity/PASSWORD_CHANGE_REQUIRED": {
    admin: "Change your password before you go on.",
  },
  "identity/PASSWORD_LENGTH_INVALID": [
    "The password must have {min} to {max} characters; a letter with accents counts as 2 or 3. Type it again.",
    "The password is too short or too long. Type it again.",
  ],
  "identity/PASSWORD_UNCHANGED":
    "The new password must differ from the current one.",
  "identity/PENDING_PAYOUTS":
    "The account cannot be deleted yet: a payout is waiting.",
  "identity/PHONE_INVALID": "Enter a valid Vietnamese mobile number.",
  "identity/PHONE_TAKEN":
    "This phone number is used by another account. Use another one.",
  "identity/PRIVACY_POLICY_OUTDATED":
    "The privacy policy changed. Reload the page and accept again.",
  "identity/RECIPIENT_NAME_INVALID": [
    "The recipient name is required, at most {limit} characters.",
    "The recipient name is not valid. Type it again.",
  ],
  "identity/RESET_QUEUE_FULL":
    "There are many password resets now. Try again in a few minutes.",
  "identity/ROLE_NOT_ELIGIBLE":
    "This account cannot use the seller app. Sign in with another account.",
  "identity/STAFF_ERASED": {
    admin: "This staff account is erased. Reload the page.",
  },
  "identity/STAFF_IS_OWNER": {
    admin: "This person is an owner. Remove the ownership first.",
  },
  "identity/STAFF_NAME_INVALID": {
    admin: [
      "The staff name is required, at most {limit} characters.",
      "The staff name is not valid. Type it again.",
    ],
  },
  "identity/STATUS_NOTE_TOO_LONG": {
    admin: [
      "The note is longer than {limit} characters. Shorten it.",
      "The note is too long. Shorten it.",
    ],
  },
  "identity/STREET_INVALID": [
    "The street is required, at most {limit} characters.",
    "The street is not valid. Type it again.",
  ],
  "identity/TERMS_OUTDATED":
    "The terms changed. Reload the page and accept again.",
  "identity/WALLET_BALANCE":
    "The account cannot be deleted yet: the wallet has a balance.",
  "identity/WALLET_DEBT":
    "The account cannot be deleted yet: the wallet is below zero.",
  "identity/WORK_ACCOUNT_NOT_DELETABLE":
    "A staff or owner account cannot be deleted.",
  "identity/WORK_ACCOUNT_TARGET": {
    admin:
      "This is a staff or owner account. Only an owner can change it, on the staff page.",
  },
  "listing/BRAND_OTHER_TOO_LONG": [
    "The brand name has at most {max} characters, without tabs or line breaks. Type it again.",
    "The brand name is too long or has tabs or line breaks. Type it again.",
  ],
  "listing/BRAND_UNKNOWN": "The brand is no longer in the list. Choose again.",
  "listing/BUNDLE_LISTING_COUNT": [
    "A bundle has {min} to {max} products.",
    "The number of products in the bundle is wrong. Choose again.",
  ],
  "listing/BUNDLE_LISTING_HAS_VARIANTS":
    "A bundle cannot hold a product with variants. Choose another.",
  "listing/BUNDLE_LISTING_REPEATED":
    "A product is in the bundle twice. Remove one.",
  "listing/BUNDLE_PRICE_OUT_OF_RANGE": [
    "The bundle price must be below {below:money}. Type it again.",
    "The bundle price is out of range. Type less than the sum of the prices.",
  ],
  "listing/BUNDLE_SCREEN_UNAVAILABLE":
    "The bundle could not be checked. Try again in a few minutes.",
  "listing/BUNDLE_TITLE_LENGTH": [
    "The bundle title must have {min} to {max} characters.",
    "The bundle title length is wrong. Type it again.",
  ],
  "listing/BUNDLE_TITLE_REFUSED":
    "The bundle title has content that is not allowed. Choose another.",
  "listing/CATEGORY_UNKNOWN": "The category does not exist. Choose again.",
  "listing/CURRENCY_NOT_SUPPORTED": [
    "Only prices in Vietnamese dong. Reload the page and type the price again.",
  ],
  "listing/DESCRIPTION_TOO_LONG": [
    "The description is longer than {max} characters. Shorten it.",
    "The description is too long. Shorten it.",
  ],
  "listing/FEATURED_TOO_MANY": [
    "At most {max} featured products. Remove some.",
    "Too many featured products. Remove some.",
  ],
  "listing/IMAGE_SIZE_OUT_OF_RANGE": [
    "The picture must be at most {max:mb}. Choose another.",
    "The picture size is wrong. Choose another.",
  ],
  "listing/LISTING_CHANGED": {
    admin:
      "The listing was just changed. Reload the page and check it again before you decide.",
    seller: "The listing was changed elsewhere. Reload the page and try again.",
  },
  "listing/LISTING_LOCKED":
    "The listing is locked or held, so it cannot be edited or deleted.",
  "listing/MODERATION_NOT_ALLOWED": {
    admin:
      "The current state of the listing does not allow this. Reload the page.",
  },
  "listing/ORIGIN_COUNTRY_INVALID":
    "The country of origin is not valid. Choose again.",
  "listing/PLAN_FEATURED_LIMIT": [
    {
      when: ["limit", "0"],
      text: "Your plan has no featured products. Remove all of them or upgrade.",
    },
    "Your plan allows {limit} featured products. Remove some or upgrade.",
    "You chose more featured products than your plan allows. Remove some or upgrade.",
  ],
  "listing/PLAN_LISTING_LIMIT": [
    "Your plan allows {limit} listings, drafts and hidden ones included. Delete some or upgrade.",
    "Your plan has no room for more listings, drafts and hidden ones included. Delete some or upgrade.",
  ],
  "listing/PRICE_OUT_OF_RANGE": [
    "The price must be from {min:money} to {max:money}. Type it again.",
    "The price is out of range. Type it again.",
  ],
  "listing/SHOP_NOT_SELLING":
    "The shop is not active, so it cannot publish. You can save a draft.",
  "listing/SHOP_REQUIRED": "Open a shop before you list products.",
  "listing/SKU_INVALID": [
    "A SKU has only letters, digits and . _ -, at most {max} characters.",
    "The SKU is not valid. Use letters, digits and . _ -.",
  ],
  "listing/SKU_TAKEN": [
    "SKU {sku:text} is used by another variant. Choose another.",
    "This SKU is already used. Choose another.",
  ],
  "listing/STOCK_BELOW_ZERO":
    "The stock fell after you opened the page, so this adjustment would take it below zero. Reload the page and type it again.",
  "listing/TITLE_LENGTH": [
    "The product title must have {min} to {max} characters.",
    "The title length is wrong. Type it again.",
  ],
  "listing/VARIANT_IMAGE_INVALID":
    "The variant picture cannot be used. Upload it again.",
  "listing/VARIANT_PRICE_OUT_OF_RANGE": [
    "A variant price must be from {min:money} to {max:money}. Type it again.",
    "A variant price is out of range. Type it again.",
  ],
  "listing/VARIANT_RESERVED":
    "A buyer is ordering this variant now, so it cannot be removed yet. Try again in a few minutes.",
  "listing/VARIANT_TEXT_INVALID": [
    "A color or size that you type must have 1 to {max} characters, without tabs or line breaks. Type it again.",
    "The color or size that you typed is not valid. Type it again.",
  ],
  "listing/WEIGHT_OUT_OF_RANGE": [
    "The weight must be from {min} to {max} grams.",
    "The weight is out of range. Type it again.",
  ],
  "logistics/PARCEL_MOVES_COUNT": [
    "Update {min} to {max} parcels at once. Choose again.",
    "The number of chosen parcels is wrong. Choose again.",
  ],
  "logistics/PARCEL_NOTE_LENGTH": [
    "The note is longer than {max} characters. Shorten it.",
    "The note is too long. Shorten it.",
  ],
  "notification/MONEY_NOTICES_MANDATORY":
    "Notices about money are always sent and cannot be turned off.",
  "order/ADDRESS_CHANGED":
    "The delivery address changed. The page is updated; check the address and order.",
  "order/ADDRESS_NOT_FOUND":
    "The delivery address was not found. Choose or add one.",
  "order/ADDRESS_UNAVAILABLE":
    "The system is busy and the order was not placed. Try again shortly.",
  "order/BUNDLE_NOT_FOUND":
    "The bundle is no longer sold. Choose something else.",
  "order/BUNDLE_OUT_OF_STOCK": [
    {
      when: ["quantity_left", "0"],
      text: "The bundle is sold out.",
    },
    "Only {quantity_left} bundles are left, including those already in your cart.",
    "The bundle does not have enough stock.",
  ],
  "order/BUNDLE_QUANTITY_INVALID": [
    "The bundle quantity must be from {min} to {max}.",
    "The bundle quantity is not valid. Type it again.",
  ],
  "order/BUNDLE_UNAVAILABLE":
    "This bundle cannot be bought now. You can buy the products that are still sold one by one.",
  "order/CANCEL_ORDER_INSTEAD": {
    admin:
      "The order is not shipped and this refund leaves nothing to deliver. Cancel the order, or type a smaller amount.",
  },
  "order/CART_EMPTY":
    "None of the chosen products is left to order. Go back to the cart and check.",
  "order/CART_ITEM_NOT_FOUND": "The product is no longer in the cart.",
  "order/CHECKOUT_DISABLED": "Ordering is stopped for now. Try again later.",
  "order/CHECKOUT_IN_PROGRESS":
    "The order is being placed. Wait a moment and look at your orders.",
  "order/CLAIMED_WITHOUT_GOODS":
    "This order already has a refund claim without goods, so no return can be added.",
  "order/COD_FLAG_NOT_OPEN": {
    admin: "This flag is already handled. Reload the page.",
  },
  "order/DISPUTE_HOLD_NOT_CLOSABLE": {
    admin:
      "Only a hold without a dispute after 24 hours can be closed. Reload the page.",
  },
  "order/FLASH_BUYER_LIMIT": [
    {
      when: ["allowed", "0"],
      text: "You already bought the flash sale limit per person. Reload the page to see the regular price.",
    },
    "You can buy only {allowed} more at the flash sale price. Lower the quantity in the cart.",
    "The quantity is over the flash sale limit per person. Lower it, or reload the page to see the new price.",
  ],
  "order/GOODS_BACK_RECORDED":
    "You already reported the resellable quantity. To change it, edit the stock of the product.",
  "order/LISTING_NOT_FOUND":
    "A product is no longer sold. If it is in your cart, remove it and try again.",
  "order/NOTE_TOO_LONG": [
    "The note is longer than {max} characters. Shorten it.",
    "The note is too long. Shorten it.",
  ],
  "order/NOTHING_TO_RETURN": "This choice leaves nothing to refund.",
  "order/ORDER_NOT_DELIVERED":
    "The carrier has not recorded this order as delivered yet. Try again once it shows as delivered.",
  "order/ORDER_NOT_REFUNDABLE": {
    admin: "The buyer has not paid for this order, or the order is cancelled.",
  },
  "order/ORDER_NOT_RETURNABLE":
    "The order cannot be returned in its current state.",
  "order/ORDER_STATUS_NOT_ALLOWED":
    "The current state of the order does not allow this. Reload the page.",
  "order/OUT_OF_STOCK":
    "The products could not be held for this order, perhaps because there is not enough stock. Try again or lower the quantity.",
  "order/OWN_LISTING": "You cannot buy your own product.",
  "order/PRICE_CHANGED":
    "Some prices changed. The cart is updated; check the new total and order again.",
  "order/PROMOTION_UNAVAILABLE":
    "The system is busy and the order was not placed. Try again shortly.",
  "order/QUERY_TOO_LONG": [
    "The search text is longer than {max} characters. Shorten it.",
    "The search text is too long. Shorten it.",
  ],
  "order/REFUND_ABOVE_REST": {
    admin: [
      "Only {goods_left:money} of goods and {shipping_left:money} of shipping can still be refunded, without the part held for return requests (cash orders: also rejected requests that the buyer can still dispute).",
      "The refund is above what is left. Reload the page and type it again.",
    ],
  },
  "order/REFUND_AMOUNT_INVALID": [
    "At most {amount_left:money} can still be refunded. Type it again.",
    "The refund amount is not valid or above what is left.",
  ],
  "order/REFUND_ID_TAKEN": {
    admin:
      "This request was recorded with another amount or payer. Close the form and check.",
  },
  "order/REQUEST_KEY_TAKEN":
    "This request was already sent with other content. Reload the page to see it.",
  "order/RESERVATION_LOST":
    "The products are no longer held for you. Order again.",
  "order/RETURN_ORDER_CANCELLED":
    "The order is cancelled, so it cannot be returned. Reload the page.",
  "order/RETURN_STATUS_NOT_ALLOWED":
    "The request changed state, so this cannot be done. Reload the page.",
  "order/RETURN_UNITS_TAKEN": [
    {
      when: ["quantity_left", "0"],
      text: "This product is in another request or already returned. Remove it.",
    },
    "For one product only {quantity_left} can still be returned. Lower the quantity.",
    "Some products are in another request or already returned. Check the quantities.",
  ],
  "order/RETURN_WINDOW_CLOSED": [
    "The return time is over ({window_seconds:days} days after the order was finished, until {ends_at:date}).",
    "The return time is over (until {ends_at:date}).",
    "This order no longer takes return requests.",
  ],
  "order/SHIP_FROM_UNKNOWN": {
    buyer:
      "One product in the cart cannot be shipped now. Remove it and try again.",
    seller: "The place this order ships from is unknown. Contact Agora.",
    admin: "The place this order ships from is unknown. Contact engineering.",
  },
  "order/SHOP_VOUCHER_PER_SELLER":
    "Only one shop voucher per shop. Remove one.",
  "order/TOO_MANY_LINES": [
    "A return request takes at most {max} different products. Remove some and send the rest in another request.",
    "The return request has too many products. Remove some and send the rest in another request.",
  ],
  "order/TRACKING_CODE_IN_USE":
    "No tracking code could be made for this order. Try again.",
  "order/UNDO_NOT_REPEATABLE": {
    admin: "This refund cannot be sent again. Tell engineering.",
  },
  "order/VARIANT_REQUIRED":
    "A product needs a variant. Choose it on the product page. If the product is already in the cart, remove it and add it again.",
  "order/VARIANT_UNKNOWN":
    "The chosen variant is no longer sold. Choose another on the product page. If the product is already in the cart, remove it first.",
  "order/VOUCHER_CODE_REPEATED": "A voucher code is entered twice. Remove one.",
  "order/VOUCHER_COMBINATION_INVALID":
    "These vouchers cannot be used together. Remove one.",
  "order/VOUCHER_REJECTED": [
    {
      when: ["voucher_refusal", "VOUCHER_REFUSAL_UNAVAILABLE"],
      text: "{voucher_refusal:voucher}",
    },
    {
      when: ["voucher_refusal", "VOUCHER_REFUSAL_RESERVATION_RELEASED"],
      text: "{voucher_refusal:voucher}",
    },
    "{voucher_refusal:voucher} Remove it or choose another.",
    "The voucher could not be applied to this order. Order again, or remove it.",
  ],
  "order/XU_AMOUNT_CHANGED":
    "Your xu or the price of the order just changed. Check the order again.",
  "order/XU_FIRST_PURCHASE_NEEDED":
    "You can use xu after you finish one order that you paid with money.",
  "order/XU_SHORT":
    "Your xu or the price of the order just changed. Check the order again.",
  "payment/ADJUSTMENT_ABOVE_DEBT": {
    admin: [
      {
        when: ["debt", "0"],
        text: "The seller has no debt now, so there is nothing to write off.",
      },
      "You cannot write off more than the debt ({debt:money}). Type it again.",
      "You cannot write off more than the debt.",
    ],
  },
  "payment/ADJUSTMENT_ALREADY_MADE": {
    admin:
      "This entry or mismatch was already adjusted, or its order or payout was adjusted after the last reconciliation. Look at the adjustments of this seller.",
  },
  "payment/ADJUSTMENT_BALANCE_CHANGED": {
    admin: [
      "The wallet balance changed and is now {balance:money}. Check recent adjustments before you confirm again.",
      "The wallet balance changed. Check the new balance and recent adjustments.",
    ],
  },
  "payment/ADJUSTMENT_BOOKING_MISSING": {
    admin:
      "This is not booked in the wallet yet. Do not adjust; ask engineering to send the event again.",
  },
  "payment/ADJUSTMENT_KEY_TAKEN": {
    admin:
      "This form was already booked with other content. Look at the adjustments of this seller before you book again.",
  },
  "payment/ADJUSTMENT_OTHER_ITEM_OPEN": {
    admin:
      "This order has another open mismatch. Fix it first, then wait for the next nightly reconciliation.",
  },
  "payment/ADJUSTMENT_PAYOUT_OPEN": {
    admin: "The seller has an open payout. Handle it first.",
  },
  "payment/ADJUSTMENT_SELLER_ERASED": {
    admin:
      "The seller erased the account, so no money can be added to the wallet, except a repaid debt or a write-off up to the current debt.",
  },
  "payment/ADJUSTMENT_TARGET_UNKNOWN": {
    admin:
      "The seller or entry was not found, or the mismatch is gone, is not of this seller or is not confirmed by two runs. Reload the page.",
  },
  "payment/BANK_NOT_SUPPORTED": "This bank is not supported.",
  "payment/BANK_REFERENCE_TAKEN": {
    admin:
      "This bank reference is recorded for another payment. Check the statement.",
  },
  "payment/CHECKOUT_MIXED": "These orders cannot be paid together.",
  "payment/FUNDS_ON_HOLD": [
    "This money is on hold. {withdrawable:money} can be withdrawn now. See why under On hold.",
    "This money is on hold. See why under On hold.",
  ],
  "payment/INSUFFICIENT_BALANCE": [
    "The balance is {balance:money}, not enough for this amount.",
    "The balance is not enough for this amount.",
  ],
  "payment/ORDER_NOT_AWAITING_PAYMENT":
    "This order is no longer waiting for payment.",
  "payment/PAYMENT_DEADLINE_PASSED": [
    "The payment time ran out at {payment_due_at:time}. Order again.",
    "The payment time ran out.",
  ],
  "payment/PAYMENT_METHOD_DISABLED":
    "The payment method of this order is not available now.",
  "payment/PAYOUT_ACCOUNT_ERASED": {
    admin: "The receiving account is erased; you can only reject.",
    seller: "Your account is erased, so money cannot be withdrawn.",
  },
  "payment/PAYOUT_ACCOUNT_NAME_INVALID": [
    "The holder name has at most {max_length} characters and no special letters. Type it without accents.",
    "The holder name is too long or has a special letter. Type it without accents.",
  ],
  "payment/PAYOUT_ACCOUNT_NUMBER_INVALID": [
    "The account number has {min_digits} to {max_digits} digits.",
    "The account number is not valid. Type it again.",
  ],
  "payment/PAYOUT_KEY_TAKEN":
    "This request was already sent with another amount. Reload the page and check the payout history.",
  "payment/PAYOUT_MONEY_IS_BACK": {
    admin:
      "This payout is recorded as failed. The money is back in the seller wallet, or with Agora if the seller had erased the account by then. If you already sent it and the money is back in the wallet, adjust the wallet to take this amount out again.",
  },
  "payment/PAYOUT_NOT_BOOKED": {
    admin: "This payout is not booked. Tell engineering.",
  },
  "payment/PAYOUT_STATE_CHANGED": {
    admin: "This payout changed state. Reload the list.",
  },
  "payment/REFUND_ALREADY_PAID": {
    admin:
      "The provider has paid or is paying this refund. Do not pay by hand.",
  },
  "payment/REFUND_NOT_FAILED": {
    admin: "This refund is not failed. Reload the page.",
  },
  "payment/SELLER_BALANCE_SHORT": {
    admin: [
      "The wallet holds {balance:money}, which does not cover the money on hold. Check the seller wallet before you reject.",
      "The withdrawable balance is not enough. Check the seller wallet.",
    ],
  },
  "payment/SELLER_BANNED": {
    seller: "The account is locked, so money cannot be withdrawn.",
    admin: "The seller is banned. Reload the list and check before you pay.",
  },
  "payment/SELLER_VERIFICATION_REQUIRED": "Verify your identity to withdraw.",
  "promotion.platform/AD_BID_TOO_HIGH": [
    "The bid is at most {max_bid:money}. Type less.",
    "The bid is too high. Type less.",
  ],
  "promotion.platform/AD_BID_TOO_LOW": [
    "The bid is at least {min_bid:money}. Type more.",
    "The bid is too low. Type more.",
  ],
  "promotion.platform/AD_BUDGET_BELOW_BID": [
    "The budget must be at least the bid, {bid:money}.",
    "The budget cannot be below the bid.",
  ],
  "promotion.platform/AD_BUDGET_SPENT": [
    "{spent:money} of {budget:money} is spent; the rest does not pay one click of {bid:money}. Create a new campaign.",
    "The budget left does not pay one click. Create a new campaign.",
  ],
  "promotion.platform/AD_BUDGET_TOO_HIGH": [
    "The budget is at most {max_budget:money}. Type less.",
    "The budget is too high. Type less.",
  ],
  "promotion.platform/AD_CAMPAIGN_ENDED":
    "The ad campaign has ended. Create a new one.",
  "promotion.platform/AUDIT_UNAVAILABLE": {
    admin: "The audit system is down, so nothing changed. Try again later.",
  },
  "promotion.platform/CAMPAIGN_CANCELLED":
    "The campaign is cancelled. Reload the page.",
  "promotion.platform/CAMPAIGN_ENDED": {
    admin: "The campaign has ended. Reload the page.",
  },
  "promotion.platform/CAMPAIGN_KEY_TAKEN": {
    admin:
      "The earlier request already created a flash sale with other content. Check the list of flash sales before you create another.",
  },
  "promotion.platform/CAMPAIGN_NOT_SCHEDULED": {
    seller: "The flash sale has started, so it can no longer be cancelled.",
    admin:
      "The flash sale has started or was cancelled, so it cannot be edited. Reload the page.",
  },
  "promotion.platform/FLASH_SALE_BUYER_LIMIT_INVALID":
    "The limit per buyer must be a positive whole number. Leave it empty for no limit.",
  "promotion.platform/FLASH_SALE_END_IN_PAST":
    "The end time has passed. Choose a future time.",
  "promotion.platform/FLASH_SALE_LISTING_NOT_FOUND": {
    seller: "The product for the flash sale was not found. Choose another.",
    admin: "The listing of this flash sale was not found.",
  },
  "promotion.platform/FLASH_SALE_LISTING_REQUIRED":
    "Choose a product for the flash sale.",
  "promotion.platform/FLASH_SALE_PERIOD_INVALID":
    "The end must be after the start.",
  "promotion.platform/FLASH_SALE_PRICE_INVALID":
    "The flash sale price is not valid. Type it again.",
  "promotion.platform/FLASH_SALE_PRICE_NOT_BELOW_LISTING": [
    "The flash sale price must be below the current price, {listing_price:money}.",
    "The flash sale price must be below the current price.",
  ],
  "promotion.platform/FLASH_SALE_STOCK_CAP_INVALID":
    "The flash sale quantity is not valid. Type a positive whole number.",
  "promotion.platform/FLASH_SALE_VARIANT_UNKNOWN":
    "The variant does not belong to the product. Choose again.",
  "promotion.platform/LISTING_NOT_FOUND":
    "The product was not found. Reload the page and choose again.",
  "promotion.platform/LISTING_NOT_OWNED":
    "This product is not of your shop. Choose another.",
  "promotion.platform/LISTING_UNAVAILABLE": {
    seller: "The product could not be checked. Try again later.",
    admin: "The listing could not be checked. Try again later.",
  },
  "promotion.platform/NO_PAID_PLAN": "You have no paid plan to cancel.",
  "promotion.platform/SUBSCRIPTION_BALANCE_SHORT": [
    "The wallet balance is not enough for the plan fee of {price:money}.",
    "The wallet balance is not enough for the plan fee.",
  ],
  "promotion.platform/VOUCHER_BOUND": {
    admin: "This voucher belongs to one person, so it cannot be deleted.",
  },
  "promotion.platform/VOUCHER_BOUND_TO_YOU":
    "This voucher is already yours; you do not need to save it.",
  "promotion.platform/VOUCHER_CODE_INVALID": [
    "A code has {min_length} to {max_length} letters and digits.",
    "The code is not valid. Use letters and digits.",
  ],
  "promotion.platform/VOUCHER_CODE_TAKEN":
    "This code is used by another voucher. Choose another.",
  "promotion.platform/VOUCHER_DISCOUNT_TYPE_REQUIRED":
    "Choose the kind of discount.",
  "promotion.platform/VOUCHER_DISCOUNT_VALUE_INVALID":
    "The discount value is not valid. Type it again.",
  "promotion.platform/VOUCHER_ENDED": "The voucher has ended. Choose another.",
  "promotion.platform/VOUCHER_END_IN_PAST": {
    admin: "The end time has passed. Choose a future time.",
  },
  "promotion.platform/VOUCHER_INACTIVE": {
    buyer: "The voucher is no longer active. Choose another.",
    admin: "The voucher is inactive. Reload the page.",
  },
  "promotion.platform/VOUCHER_MAX_DISCOUNT_INVALID":
    "The maximum discount is not valid. Type it again.",
  "promotion.platform/VOUCHER_MIN_SPEND_INVALID":
    "The minimum spend is not valid. Type it again.",
  "promotion.platform/VOUCHER_NEW_USER_RULES_FIXED": {
    admin:
      "The system issues this welcome voucher, so its limit per person and its new-customer rule cannot change.",
  },
  "promotion.platform/VOUCHER_NOTHING_TO_CHANGE": {
    admin: "Nothing changed. Edit at least one field.",
  },
  "promotion.platform/VOUCHER_OF_SHOP": {
    admin: "This is a shop voucher, so it cannot be deleted.",
  },
  "promotion.platform/VOUCHER_PERCENT_ABOVE_MAX": [
    "At most {max}% off. Type less.",
    "The percentage is too high. Type less.",
  ],
  "promotion.platform/VOUCHER_PERIOD_INVALID":
    "The end must be after the start.",
  "promotion.platform/VOUCHER_PER_USER_LIMIT_INVALID": [
    "The limit per person is at most {max}. Type 0 for no limit.",
    "The limit per person is not valid. Type it again.",
  ],
  "promotion.platform/VOUCHER_QUOTA_BELOW_CURRENT": {
    admin: [
      "The quota can only go up. It is {quota} now, with {used} used. Type more than {quota}.",
      "The quota can only go up, not down. Reload the page and type more.",
    ],
  },
  "promotion.platform/VOUCHER_QUOTA_INVALID":
    "The quota is not valid. Type it again.",
  "promotion.platform/VOUCHER_QUOTA_UNLIMITED": {
    admin: "This voucher has no quota to change.",
  },
  "promotion.platform/VOUCHER_SAVE_LIMIT": [
    "You saved {limit} vouchers already. Remove some.",
    "You saved too many vouchers. Remove some.",
  ],
  "promotion.platform/VOUCHER_STILL_RUNNING": {
    admin: "Only a stopped or ended voucher can be deleted. Reload the page.",
  },
  "referral/ALREADY_PURCHASED":
    "Only an account without a finished order can enter a referral code.",
  "referral/ALREADY_REDEEMED":
    "Your account is already linked to a referrer, so you cannot enter another code.",
  "referral/INVITE_LINK_NOT_DELETABLE": "The invite link cannot be deleted.",
  "referral/NOT_ELIGIBLE": [
    "Only an account younger than {max_account_age_seconds:days} days can enter a referral code.",
    "This account can no longer enter a referral code.",
  ],
  "referral/REFERRER_CAPPED":
    "This referral code reached its reward limit. Use another.",
  "referral/REGISTRATION_PENDING":
    "The new account is still being set up. Try again in a few minutes.",
  "referral/REWARD_NOT_HELD": {
    admin: "This reward is no longer held. Reload the page.",
  },
  "referral/SELF_REFERRAL": "You cannot use your own referral code.",
  "search/SAVED_SEARCH_TOO_LONG": [
    "The saved search is longer than {max} characters. Shorten it.",
    "The saved search is too long. Shorten it.",
  ],
  "shop/BANNER_NOT_OF_SHOP":
    "This banner cannot be used for the shop. Upload it again.",
  "shop/BANNER_SIZE": [
    "The banner must be at most {max_bytes:mb}. Choose another.",
    "The banner is too large. Choose another.",
  ],
  "shop/BANNER_TYPE": "The banner must be JPEG, PNG or WebP. Choose another.",
  "shop/PROVINCE_UNKNOWN": "The province is not valid. Choose again.",
  "shop/SHOP_CHANGED":
    "The shop was changed elsewhere. Reload the page and edit again.",
  "shop/SHOP_NAME_CHARACTERS":
    "The shop name has characters that are not allowed. Choose another.",
  "shop/SHOP_NAME_LENGTH": [
    "The shop name must have {min} to {max} characters.",
    "The shop name length is wrong. Type it again.",
  ],
  "shop/SHOP_NAME_REFUSED":
    "The shop name must not have a phone number, an email, a link or a forbidden word. Choose another.",
  "shop/SHOP_TAGLINE_CHARACTERS":
    "The tagline has characters that are not allowed. Change it.",
  "shop/SHOP_TAGLINE_LENGTH": [
    "The tagline is longer than {max} characters. Shorten it.",
    "The tagline is too long. Shorten it.",
  ],
  "shop/SHOP_TAGLINE_REFUSED":
    "The tagline must not have a phone number, an email, a link or a forbidden word. Change it.",
  "shop/SLUG_INVALID": [
    "The shop address has {min} to {max} characters: lower case letters without accents, digits and single hyphens between them.",
    "The shop address is not valid. Use lower case letters without accents, digits and single hyphens between them.",
  ],
  "shop/SLUG_LIKE_ID":
    "The shop address looks like a system id. Choose another.",
  "shop/SLUG_RESERVED": "This address is reserved. Choose another.",
  "shop/SLUG_TAKEN": "Another shop uses this address. Choose another.",
  "shop/SUSPEND_NOTE_CHARACTERS": {
    admin: "The note must not have line breaks or tabs. Write it on one line.",
  },
  "shop/SUSPEND_NOTE_LENGTH": {
    admin: [
      "The note is longer than {max} characters. Shorten it.",
      "The note is too long. Shorten it.",
    ],
  },
  "shop/SUSPEND_NOTE_REQUIRED": {
    admin: 'Write a note for the reason "Other".',
  },
  "shop/SUSPEND_REASON_REQUIRED": {
    admin: "Choose why the shop is suspended.",
  },
  "shop/WARD_NOT_IN_PROVINCE": "The ward is not in the province. Choose again.",
  "verification/DOCUMENT_CHANGED": {
    admin:
      "A document was changed or removed after it was sent, so it cannot be approved. Reject it so that the seller can send it again.",
  },
  "verification/DOCUMENT_LIMIT": [
    "At most {limit} documents. Remove some.",
    "Too many documents. Remove some.",
  ],
  "verification/DOCUMENT_MISMATCH": {
    seller: "The file was not uploaded correctly. Choose it again and send.",
  },
  "verification/DOCUMENT_NOT_UPLOADED": {
    seller: "A document has not finished uploading. Upload it again.",
  },
  "verification/OWN_SUBMISSION": {
    admin: "You cannot review your own submission. Ask a colleague.",
  },
  "verification/SUBMISSION_ALREADY_REVIEWED": {
    admin: "This submission is already reviewed. Reload the list.",
  },
  "verification/UPLOAD_GRANT_EXPIRED":
    "The upload time ran out. Choose and upload the file again.",
  "verification/UPLOAD_GRANT_INVALID":
    "This file cannot be used or was already sent. Reload the page to see your submission.",
  "verification/UPLOAD_GRANT_LIMIT": [
    "You started {limit} uploads without sending them for review. Try again in about 15 minutes.",
    "You started many uploads without sending them for review. Try again in about 15 minutes.",
  ],
  "verification/UPLOAD_SIZE_INVALID": [
    "The file must not be empty and must be at most {limit:mb}. Choose another.",
    "The file is empty or too large. Choose another.",
  ],
  "verification/UPLOAD_TYPE_INVALID":
    "Only JPG, PNG and PDF files are accepted. Choose another file.",
};
