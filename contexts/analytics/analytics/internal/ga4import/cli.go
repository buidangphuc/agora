package ga4import

import (
	"context"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/config"
)

func RunCLI(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("ga4import", flag.ContinueOnError)
	fs.SetOutput(stderr)
	date := fs.String("date", "", "export date YYYY-MM-DD (default: yesterday, UTC)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	settings, err := config.Load()
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "load settings: %v\n", err)
		return 1
	}
	day := *date
	if day == "" {
		day = ImportDate(time.Now()).Format(dateLayout)
	}
	u := url.URL{
		Scheme: "http", Host: settings.GA4.ImportTriggerAddr, Path: TriggerPath,
		RawQuery: url.Values{"date": {day}}.Encode(),
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), nil)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "ga4import %s: %v\n", day, err)
		return 1
	}
	resp, err := (&http.Client{Timeout: 30 * time.Minute}).Do(req)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "ga4import %s: trigger unreachable: %v\n", day, err)
		return 1
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		_, _ = fmt.Fprintf(stderr, "ga4import %s failed: %s: %s\n", day, resp.Status, strings.TrimSpace(string(body)))
		return 1
	}
	_, _ = fmt.Fprintf(stdout, "ga4import %s: %s\n", day, strings.TrimSpace(string(body)))
	return 0
}
