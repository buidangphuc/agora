package warehouse

var GA4EventNames = map[string]string{
	"view":       "view_item",
	"click":      "select_item",
	"impression": "view_item_list",
	"favorite":   "add_to_wishlist",
}

func GA4EventName(eventType string) string {
	if name, ok := GA4EventNames[eventType]; ok {
		return name
	}
	return eventType
}
