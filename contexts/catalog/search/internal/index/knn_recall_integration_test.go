package index_test

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"net/http"
	"strings"
	"testing"

	searchv1 "github.com/buidangphuc/agora/packages/go/gen/platform/search/v1"
)

func randomUnit(rng *rand.Rand) []float32 {
	v := make([]float64, 384)
	var sum float64
	for i := range v {
		v[i] = rng.NormFloat64()
		sum += v[i] * v[i]
	}
	out := make([]float32, len(v))
	for i := range v {
		out[i] = float32(v[i] / math.Sqrt(sum))
	}
	return out
}

func TestIT_Knn_NearestListingIsNeverMissed(t *testing.T) {
	idx, url, name := readyIndex(t)
	rng := rand.New(rand.NewSource(7))
	shared := make([][]float32, 40)
	for i := range shared {
		shared[i] = randomUnit(rng)
	}

	const total, batch, step = 6000, 500, 20
	queries := map[string][]float32{}
	for from := 0; from < total; from += batch {
		var body strings.Builder
		for i := from; i < from+batch; i++ {
			id := fmt.Sprintf("l%d", i)
			own := randomUnit(rng)
			a, b := shared[rng.Intn(len(shared))], shared[rng.Intn(len(shared))]
			doc := make([]float32, len(own))
			for j := range doc {
				doc[j] = own[j] + a[j] + b[j]
			}
			if i%step == 0 {
				queries[id] = own
			}
			raw, err := json.Marshal(map[string]any{"id": id, "status": "published", "embedding": doc})
			if err != nil {
				t.Fatal(err)
			}
			fmt.Fprintf(&body, "{\"index\":{\"_id\":%q}}\n%s\n", id, raw)
		}
		code, res := osDo(t, http.MethodPost, url+"/"+name+"/_bulk?refresh=true", body.String())
		if code != http.StatusOK || strings.Contains(res, `"errors":true`) {
			t.Fatalf("bulk: %d %.300s", code, res)
		}
	}

	missed := 0
	for id, vec := range queries {
		res, err := idx.SearchVector(context.Background(), vec, nil, "", 0, 0, 0, searchv1.SortBy_SORT_BY_UNSPECIFIED, 0, 10)
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Hits) == 0 || res.Hits[0].ListingID != id {
			missed++
		}
	}
	if missed > 0 {
		t.Errorf("the nearest listing was not the first hit for %d of %d queries", missed, len(queries))
	}
}
