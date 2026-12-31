package warehouse

var GA4EventNames = map[EventType]string{
	EventView:       "view_item",
	EventClick:      "select_item",
	EventImpression: "view_item_list",
	EventFavorite:   "add_to_wishlist",
}

func GA4EventName(eventType EventType) string {
	if name, ok := GA4EventNames[eventType]; ok {
		return name
	}
	return string(eventType)
}
