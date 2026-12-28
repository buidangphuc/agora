package app_test

import (
	"bytes"
	"context"
	"net"
	"strconv"
	"testing"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/shop/shop/internal/app"
)

func TestAnUnknownCommandIsRefused(t *testing.T) {
	port := testkit.FreePort(t)
	var out bytes.Buffer
	err := app.Command(context.Background(), settings(port, "postgres://u:p@127.0.0.1:1/db?sslmode=disable"), []string{"resnd"}, &out)
	if err == nil {
		t.Fatal("an unknown command ended well")
	}
	l, listenErr := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(port))
	if listenErr != nil {
		t.Fatalf("the program serves: %v", listenErr)
	}
	_ = l.Close()
}
