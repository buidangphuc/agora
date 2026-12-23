// Package bigquery is the prod WarehouseWriter adapter. It streams TrackingRecord
// batches into a BigQuery `tracking_events` table, date-partitioned and
// clustered for the analytical scans the recommendation engine will run. It owns
// its own DDL, derived from warehouse.Schema so it can never drift from the
// DuckDB adapter.
//
// BigQuery needs credentials/emulation not available in local e2e, so this
// adapter is exercised by unit tests + the schema-parity test rather than the
// live local stack (design.md, "BigQuery in CI"). DuckDB is the local/CI driver.
package bigquery

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"cloud.google.com/go/bigquery"
	"google.golang.org/api/googleapi"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse"
)

// Writer streams TrackingRecords into a BigQuery table via the insert-all API.
type Writer struct {
	client   *bigquery.Client
	inserter *bigquery.Inserter
	dataset  string
	table    string
}

// Config carries the BigQuery target coordinates.
type Config struct {
	Project string
	Dataset string
	Table   string
}

// Open creates the BigQuery client and ensures the dataset/table exist.
func Open(ctx context.Context, cfg Config) (*Writer, error) {
	client, err := bigquery.NewClient(ctx, cfg.Project)
	if err != nil {
		return nil, fmt.Errorf("bigquery client for project %q: %w", cfg.Project, err)
	}
	w := &Writer{
		client:  client,
		dataset: cfg.Dataset,
		table:   cfg.Table,
	}
	if err := w.ensureSchema(ctx); err != nil {
		_ = client.Close()
		return nil, err
	}
	w.inserter = client.Dataset(cfg.Dataset).Table(cfg.Table).Inserter()
	return w, nil
}

// bqSchema maps the canonical warehouse.Schema to a BigQuery schema using each
// column's declared BigQuery type.
func bqSchema() (bigquery.Schema, error) {
	s := make(bigquery.Schema, 0, len(warehouse.Schema))
	for _, c := range warehouse.Schema {
		ft, err := fieldType(c.BigQueryType)
		if err != nil {
			return nil, fmt.Errorf("column %s: %w", c.Name, err)
		}
		s = append(s, &bigquery.FieldSchema{Name: c.Name, Type: ft})
	}
	return s, nil
}

// bqOrderFactsSchema maps the canonical warehouse.OrderFactsSchema to a BigQuery schema.
func bqOrderFactsSchema() (bigquery.Schema, error) {
	s := make(bigquery.Schema, 0, len(warehouse.OrderFactsSchema))
	for _, c := range warehouse.OrderFactsSchema {
		ft, err := fieldType(c.BigQueryType)
		if err != nil {
			return nil, fmt.Errorf("order_facts column %s: %w", c.Name, err)
		}
		s = append(s, &bigquery.FieldSchema{Name: c.Name, Type: ft})
	}
	return s, nil
}

func fieldType(t string) (bigquery.FieldType, error) {
	switch t {
	case "STRING":
		return bigquery.StringFieldType, nil
	case "BOOL":
		return bigquery.BooleanFieldType, nil
	case "INT64":
		return bigquery.IntegerFieldType, nil
	case "TIMESTAMP":
		return bigquery.TimestampFieldType, nil
	case "JSON":
		return bigquery.JSONFieldType, nil
	default:
		return "", fmt.Errorf("unmapped BigQuery type %q", t)
	}
}

func (w *Writer) ensureSchema(ctx context.Context) error {
	schema, err := bqSchema()
	if err != nil {
		return err
	}
	meta := &bigquery.TableMetadata{
		Schema: schema,
		TimePartitioning: &bigquery.TimePartitioning{
			Type:  bigquery.DayPartitioningType,
			Field: "occurred_at",
		},
		Clustering: &bigquery.Clustering{Fields: []string{"event_type", "listing_id"}},
	}
	err = w.client.Dataset(w.dataset).Table(w.table).Create(ctx, meta)
	if err != nil && !isAlreadyExists(err) {
		return fmt.Errorf("ensure %s.%s table: %w", w.dataset, w.table, err)
	}

	if err := w.evolveSchema(ctx, w.table, schema); err != nil {
		return err
	}
	if err := Migrate(ctx, clientExec{w.client}, w.client.Project(), w.dataset, w.table); err != nil {
		return err
	}
	if err := MigrateGA4(ctx, clientExec{w.client}, w.client.Project(), w.dataset); err != nil {
		return err
	}

	factsSchema, err := bqOrderFactsSchema()
	if err != nil {
		return err
	}
	factsMeta := &bigquery.TableMetadata{
		Schema: factsSchema,
		TimePartitioning: &bigquery.TimePartitioning{
			Type:  bigquery.DayPartitioningType,
			Field: "occurred_at",
		},
		Clustering: &bigquery.Clustering{Fields: []string{"seller_id", "listing_id"}},
	}
	err = w.client.Dataset(w.dataset).Table(warehouse.OrderFactsTableName).Create(ctx, factsMeta)
	if err != nil && !isAlreadyExists(err) {
		return fmt.Errorf("ensure %s.%s table: %w", w.dataset, warehouse.OrderFactsTableName, err)
	}
	if err := w.evolveSchema(ctx, warehouse.OrderFactsTableName, factsSchema); err != nil {
		return err
	}

	// Stitching views are best-effort: a read-only dataset must not stop the
	// sink, so the error is ignored and ViewDDL is the documented migration.
	_ = w.ensureViews(ctx)
	_ = clientExec{w.client}.Exec(ctx, GA4ViewDDL(w.client.Project(), w.dataset, w.table))
	_ = clientExec{w.client}.Exec(ctx, AttributedViewDDL(w.client.Project(), w.dataset))

	return nil
}

// evolveSchema appends columns that an older table lacks (e.g. ingested_at,
// order_facts.buyer_id).
func (w *Writer) evolveSchema(ctx context.Context, table string, want bigquery.Schema) error {
	t := w.client.Dataset(w.dataset).Table(table)
	md, err := t.Metadata(ctx)
	if err != nil {
		return fmt.Errorf("read %s.%s metadata: %w", w.dataset, table, err)
	}
	next := withMissingColumns(md.Schema, want)
	if len(next) == len(md.Schema) {
		return nil
	}
	if _, err := t.Update(ctx, bigquery.TableMetadataToUpdate{Schema: next}, md.ETag); err != nil {
		return fmt.Errorf("add columns to %s.%s: %w", w.dataset, table, err)
	}
	return nil
}

// withMissingColumns returns have plus every column of want that have lacks.
func withMissingColumns(have, want bigquery.Schema) bigquery.Schema {
	seen := map[string]bool{}
	for _, f := range have {
		seen[f.Name] = true
	}
	next := append(bigquery.Schema{}, have...)
	for _, f := range want {
		if !seen[f.Name] {
			next = append(next, f)
		}
	}
	return next
}

// ViewDDL returns the BigQuery equivalents of the DuckDB stitching views
// (tracking-ingest-integrity D5): identity first, then resolved.
func ViewDDL(project, dataset, table string) []string {
	base := fmt.Sprintf("`%s.%s.%s`", project, dataset, table)
	identity := fmt.Sprintf("`%s.%s.%s`", project, dataset, warehouse.IdentityViewName)
	resolved := fmt.Sprintf("`%s.%s.%s`", project, dataset, warehouse.ResolvedViewName)
	return []string{
		fmt.Sprintf("CREATE OR REPLACE VIEW %s AS\n"+
			"SELECT anonymous_id, ANY_VALUE(principal_id) AS principal_id\n"+
			"FROM %s\nWHERE principal_type = 'user' AND anonymous_id != ''\nGROUP BY anonymous_id\n"+
			"HAVING COUNT(DISTINCT principal_id) = 1", identity, base),
		fmt.Sprintf("CREATE OR REPLACE VIEW %s AS\n"+
			"SELECT t.*, CASE\n  WHEN t.principal_type = 'user' THEN t.principal_id\n"+
			"  WHEN i.principal_id IS NOT NULL THEN i.principal_id\n"+
			"  ELSE CONCAT('anon:', t.anonymous_id) END AS user_key\n"+
			"FROM %s t LEFT JOIN %s i USING (anonymous_id)", resolved, base, identity),
	}
}

func (w *Writer) ensureViews(ctx context.Context) error {
	for _, ddl := range ViewDDL(w.client.Project(), w.dataset, w.table) {
		job, err := w.client.Query(ddl).Run(ctx)
		if err != nil {
			return err
		}
		st, err := job.Wait(ctx)
		if err != nil {
			return err
		}
		if err := st.Err(); err != nil {
			return err
		}
	}
	return nil
}

// Write streams the batch into BigQuery. The insert id is the envelope event_id,
// so BigQuery best-effort de-duplicates re-delivered rows on reprocessing.
func (w *Writer) Write(ctx context.Context, batch []*warehouse.TrackingRecord) error {
	if len(batch) == 0 {
		return nil
	}
	rows := make([]*rowSaver, len(batch))
	for i, r := range batch {
		rows[i] = &rowSaver{rec: r}
	}
	if err := w.inserter.Put(ctx, rows); err != nil {
		return fmt.Errorf("bigquery insert batch of %d: %w", len(batch), err)
	}
	return nil
}

// WriteOrderFacts streams order line item facts into BigQuery order_facts table.
func (w *Writer) WriteOrderFacts(ctx context.Context, batch []*warehouse.OrderFactRecord) error {
	if len(batch) == 0 {
		return nil
	}
	rows := make([]*orderFactRowSaver, len(batch))
	for i, r := range batch {
		rows[i] = &orderFactRowSaver{rec: r}
	}
	inserter := w.client.Dataset(w.dataset).Table(warehouse.OrderFactsTableName).Inserter()
	if err := inserter.Put(ctx, rows); err != nil {
		return fmt.Errorf("bigquery insert order facts batch of %d: %w", len(batch), err)
	}
	return nil
}

// Close closes the BigQuery client.
func (w *Writer) Close() error { return w.client.Close() }

// rowSaver adapts a TrackingRecord to the BigQuery insert API.
type rowSaver struct{ rec *warehouse.TrackingRecord }

func (s *rowSaver) Save() (map[string]bigquery.Value, string, error) {
	props := "{}"
	if len(s.rec.Properties) > 0 {
		b, err := json.Marshal(s.rec.Properties)
		if err != nil {
			return nil, "", fmt.Errorf("marshal properties: %w", err)
		}
		props = string(b)
	}
	row := map[string]bigquery.Value{
		"event_id":                s.rec.EventID,
		"event_type":              s.rec.EventType,
		"listing_id":              s.rec.ListingID,
		"session_id":              s.rec.SessionID,
		"anonymous_id":            s.rec.AnonymousID,
		"page_path":               s.rec.PagePath,
		"referrer":                s.rec.Referrer,
		"position":                int64(s.rec.Position),
		"search_query":            s.rec.SearchQuery,
		"occurred_at":             s.rec.OccurredAt,
		"principal_id":            s.rec.PrincipalID,
		"principal_type":          s.rec.PrincipalType,
		"properties":              props,
		"placement_id":            s.rec.PlacementID,
		"impression_id":           s.rec.ImpressionID,
		"model_version":           s.rec.ModelVersion,
		"currency":                s.rec.Currency,
		"value":                   s.rec.Value,
		"price":                   s.rec.Price,
		"quantity":                int64(s.rec.Quantity),
		"transaction_id":          s.rec.TransactionID,
		"coupon":                  s.rec.Coupon,
		"item_category":           s.rec.ItemCategory,
		"item_list_id":            s.rec.ItemListID,
		"item_list_name":          s.rec.ItemListName,
		"event_group_id":          s.rec.EventGroupID,
		"shipping_tier":           s.rec.ShippingTier,
		"payment_type":            s.rec.PaymentType,
		"ga_client_id":            s.rec.GaClientID,
		"consent_version":         int64(s.rec.ConsentVersion),
		"consent_analytics":       s.rec.ConsentAnalytics,
		"consent_marketing":       s.rec.ConsentMarketing,
		"consent_personalization": s.rec.ConsentPersonalization,
		"ingested_at":             time.Now().UTC(),
	}
	return row, s.rec.EventID, nil
}

// orderFactRowSaver adapts an OrderFactRecord to the BigQuery insert API.
type orderFactRowSaver struct{ rec *warehouse.OrderFactRecord }

func (s *orderFactRowSaver) Save() (map[string]bigquery.Value, string, error) {
	row := map[string]bigquery.Value{
		"event_id":    s.rec.EventID,
		"order_id":    s.rec.OrderID,
		"listing_id":  s.rec.ListingID,
		"variant_id":  s.rec.VariantID,
		"seller_id":   s.rec.SellerID,
		"quantity":    int64(s.rec.Quantity),
		"unit_price":  s.rec.UnitPrice,
		"currency":    s.rec.Currency,
		"occurred_at": s.rec.OccurredAt,
		"status":      s.rec.Status,
	}
	if s.rec.BuyerID != "" {
		row["buyer_id"] = s.rec.BuyerID // absent -> NULL
	}
	return row, s.rec.EventID, nil
}

func isAlreadyExists(err error) bool {
	var apiErr *googleapi.Error
	if errors.As(err, &apiErr) {
		return apiErr.Code == http.StatusConflict
	}
	return false
}

// compile-time assertions.
var (
	_ warehouse.WarehouseWriter = (*Writer)(nil)
	_ bigquery.ValueSaver       = (*rowSaver)(nil)
	_ bigquery.ValueSaver       = (*orderFactRowSaver)(nil)
)
