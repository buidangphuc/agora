// Package rooms names the live event rooms of the gateway.
package rooms

// Kind is the part of a room name before the colon.
type Kind string

const (
	Global  Kind = "global"
	Listing Kind = "listing"
	User    Kind = "user"
	Chat    Kind = "chat"
	Ops     Kind = "ops"
)

// Of returns the name of the room of one id.
func (k Kind) Of(id string) string { return string(k) + ":" + id }
