package events

// OrderPaidEventType is the fully-qualified proto type for OrderPaidEvent.
const OrderPaidEventType = "platform.order.v1.OrderPaidEvent"

// OrderShippedEventType is the fully-qualified proto type for OrderShipped.
const OrderShippedEventType = "platform.order.v1.OrderShipped"

// OrderCancelledEventType is the fully-qualified proto type for OrderCancelled.
const OrderCancelledEventType = "platform.order.v1.OrderCancelled"

// OrderPlacedEventType is the fully-qualified proto type for OrderPlaced.
const OrderPlacedEventType = "platform.order.v1.OrderPlaced"

// OrderPaymentReminderEventType is the fully-qualified proto type for OrderPaymentReminder.
const OrderPaymentReminderEventType = "platform.order.v1.OrderPaymentReminder"

const OrderShipReminderEventType = "platform.order.v1.OrderShipReminder"

// OrderCompletedEventType is the fully-qualified proto type for OrderCompleted.
const OrderCompletedEventType = "platform.order.v1.OrderCompleted"

const OrderReturnsClosedEventType = "platform.order.v1.OrderReturnsClosed"

// OrderEventsTopic is the Kafka topic for order lifecycle events.
const OrderEventsTopic = "order.events"

const UndoDecidedEventType = "platform.order.v1.UndoDecided"

// ReturnChangedEventType is the EventEnvelope.type for a return that got a status.
const ReturnChangedEventType = "platform.order.v1.ReturnChanged"

// UndoProgressedEventType is the EventEnvelope.type for a move of the cash of an undo.
const UndoMoneyRepeatedEventType = "platform.order.v1.UndoMoneyRepeated"

const UndoProgressedEventType = "platform.order.v1.UndoProgressed"
