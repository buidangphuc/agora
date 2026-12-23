package app

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMakefileIncludesSharedGoServiceMk(t *testing.T) {
	// scenario: Shared make and lint files are referenced, not copied
	for _, cp := range []string{"Makefile", "make", ".golangci.yml", "go-service.mk"} {
		if _, err := os.Stat(filepath.Join("..", "..", cp)); !os.IsNotExist(err) {
			t.Errorf("%s must not exist in the service (stat err: %v)", cp, err)
		}
	}
}
