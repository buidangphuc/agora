package sharelink

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"slices"
	"time"
)

const UnusedRetention = 180 * 24 * time.Hour

func DedupeKey(creator, targetType, targetID string, utm map[string]string) string {
	h := sha256.New()
	write := func(part string) { _, _ = fmt.Fprintf(h, "%d:%s", len(part), part) }
	write(creator)
	write(targetType)
	write(targetID)
	for _, name := range slices.Sorted(maps.Keys(utm)) {
		write(name)
		write(utm[name])
	}
	return hex.EncodeToString(h.Sum(nil))
}
