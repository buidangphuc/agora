package reconcile

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"text/tabwriter"
	"time"

	"github.com/buidangphuc/agora/packages/go/pkg/vntime"
)

const dayLayout = "2006-01-02"

// Command runs the check over the Vietnamese days -from to -to, both included,
// and prints every difference it saw.
func Command(ctx context.Context, j *Job, args []string, out io.Writer) error {
	p, err := parsePeriod(args)
	if err != nil {
		return err
	}
	found, err := j.Run(ctx, p)
	if err != nil {
		return err
	}
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	for _, d := range found {
		_, _ = fmt.Fprintf(w, "%s\t%s\tours: %s\ttheirs: %s\n", d.Rule, d.ID, d.Ours, d.Theirs)
	}
	if err := w.Flush(); err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "%d difference(s)\n", len(found))
	return err
}

func parsePeriod(args []string) (Period, error) {
	fs := flag.NewFlagSet("reconcile", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	from := fs.String("from", "", "first day, YYYY-MM-DD")
	to := fs.String("to", "", "last day, YYYY-MM-DD")
	usage := errors.New("usage: reconcile -from YYYY-MM-DD -to YYYY-MM-DD")
	if err := fs.Parse(args); err != nil || fs.NArg() > 0 {
		return Period{}, usage
	}
	first, err := time.Parse(dayLayout, *from)
	if err != nil {
		return Period{}, usage
	}
	last, err := time.Parse(dayLayout, *to)
	if err != nil {
		return Period{}, usage
	}
	if last.Before(first) {
		return Period{}, errors.New("reconcile: -to is before -from")
	}
	return Period{From: first.Add(-vntime.Offset), To: last.AddDate(0, 0, 1).Add(-vntime.Offset)}, nil
}
