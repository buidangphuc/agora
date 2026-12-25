package storetest

import (
	"fmt"
	"hash/fnv"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
)

func Phone(name string) string {
	h := fnv.New64a()
	_, _ = h.Write([]byte(name))
	return fmt.Sprintf("+849%08d", h.Sum64()%100_000_000)
}

func Login(name string) store.LoginID {
	return store.LoginID{Phone: Phone(name)}
}
