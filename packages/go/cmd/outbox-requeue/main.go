// Command outbox-requeue lists the parked rows of an outbox table and, with
// -apply, puts them back in line. The database comes from DATABASE_URL
// (config.Postgres). It prints the report as one JSON line, without payloads
// and aggregate ids.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
	"github.com/buidangphuc/agora/packages/go/pkg/postgres"
)

type settings struct {
	config.Postgres
}

type options struct {
	table  string
	filter outbox.RequeueFilter
	limit  int
	apply  bool
}

type report struct {
	Table    string             `json:"table"`
	Applied  bool               `json:"applied"`
	Matched  int64              `json:"matched"`
	Requeued int64              `json:"requeued"`
	Rows     []outbox.ParkedRow `json:"rows"`
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	o, err := parse(args, stderr)
	if err != nil {
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	rep, err := requeue(ctx, o)
	if err != nil {
		fmt.Fprintf(stderr, "outbox-requeue: %v\n", err)
		return 1
	}
	if err := json.NewEncoder(stdout).Encode(rep); err != nil {
		fmt.Fprintf(stderr, "outbox-requeue: %v\n", err)
		return 1
	}
	return 0
}

func parse(args []string, stderr io.Writer) (options, error) {
	var o options
	fs := flag.NewFlagSet("outbox-requeue", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&o.table, "table", "", "outbox table (required)")
	fs.StringVar(&o.filter.EventID, "event-id", "", "select the parked row of this event")
	fs.StringVar(&o.filter.Topic, "topic", "", "select the parked rows that name this topic")
	fs.StringVar(&o.filter.ErrorContains, "error-contains", "", "select the parked rows whose error contains this text")
	all := fs.Bool("all", false, "select every parked row")
	fs.IntVar(&o.limit, "limit", 100, "print at most this many rows; -apply requeues every selected row")
	fs.BoolVar(&o.apply, "apply", false, "requeue the selected rows; without it nothing changes")
	if err := fs.Parse(args); err != nil {
		return o, err
	}
	selectors, empty := 0, false
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "event-id", "topic", "error-contains":
			selectors++
			empty = empty || f.Value.String() == ""
		}
	})
	if *all {
		selectors++
	}
	if o.table == "" || selectors != 1 || empty || o.limit < 1 || fs.NArg() > 0 {
		err := errors.New("-table and exactly one of -event-id, -topic, -error-contains and -all are required, with a value, -limit must be positive and no arguments are accepted")
		fmt.Fprintf(stderr, "outbox-requeue: %v\n", err)
		fs.Usage()
		return o, err
	}
	return o, nil
}

func requeue(ctx context.Context, o options) (report, error) {
	rep := report{Table: o.table, Applied: o.apply}
	s, err := config.Load[settings]()
	if err != nil {
		return rep, fmt.Errorf("config: %w", err)
	}
	pool, err := postgres.Open(ctx, s.Postgres)
	if err != nil {
		return rep, err
	}
	defer pool.Close()
	store, err := outbox.NewStore(pool, o.table)
	if err != nil {
		return rep, err
	}
	if rep.Matched, err = store.CountParked(ctx, o.filter); err != nil {
		return rep, err
	}
	if rep.Rows, err = store.ListParked(ctx, o.filter, o.limit); err != nil {
		return rep, err
	}
	if o.apply {
		rep.Requeued, err = store.RequeueParked(ctx, o.filter)
	}
	return rep, err
}
