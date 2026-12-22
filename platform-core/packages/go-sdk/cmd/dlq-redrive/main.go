// Command dlq-redrive republishes the records of a dead-letter topic to their
// source topic. Brokers come from KAFKA_BROKERS (config.Kafka) and the
// environment from ENV (config.Runtime). It prints the report as one JSON line.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/config"
	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/consume"
	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/kafkax"
)

type settings struct {
	config.Runtime
	config.Kafka
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("dlq-redrive", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dlqTopic := fs.String("dlq-topic", "", "dead-letter topic to read (required)")
	group := fs.String("group", "", "consumer group (default <dlq-topic>.redrive)")
	target := fs.String("target-topic", "", "republish every record here instead of to its dlq-source-topic")
	maxRecords := fs.Int("max", 0, "stop after this many republished records (0 means no limit)")
	dryRun := fs.Bool("dry-run", false, "report what would be republished without producing or committing")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *dlqTopic == "" || *maxRecords < 0 || fs.NArg() > 0 {
		fmt.Fprintln(stderr, "dlq-redrive: -dlq-topic is required, -max must not be negative and no arguments are accepted")
		fs.Usage()
		return 2
	}
	if *group == "" {
		*group = *dlqTopic + ".redrive"
	}

	s, err := config.Load[settings]()
	if err != nil {
		fmt.Fprintf(stderr, "dlq-redrive: config: %v\n", err)
		return 1
	}
	logger := slog.New(slog.NewJSONHandler(stderr, nil))

	client, err := kafkax.NewConsumerClient(s.Kafka, *group, []string{*dlqTopic})
	if err != nil {
		fmt.Fprintf(stderr, "dlq-redrive: %v\n", err)
		return 1
	}
	defer client.Close()
	producer, err := kafkax.NewProducer(s.Kafka)
	if err != nil {
		fmt.Fprintf(stderr, "dlq-redrive: %v\n", err)
		return 1
	}
	defer producer.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	rep, err := consume.Redrive(ctx, client, producer, consume.RedriveOptions{
		TargetTopic: *target, Max: *maxRecords, DryRun: *dryRun, Logger: logger,
	})
	_ = json.NewEncoder(stdout).Encode(rep)
	if err != nil {
		fmt.Fprintf(stderr, "dlq-redrive: %v\n", err)
		return 1
	}
	return 0
}
