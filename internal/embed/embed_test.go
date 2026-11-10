package embed

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func vector(first float32) string {
	v := make([]float32, Dimensions)
	v[0] = first
	b, _ := json.Marshal(v)
	return string(b)
}

func TestClient(t *testing.T) {
	var reply string
	var inputs []string
	status := http.StatusOK
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Input []string }
		json.NewDecoder(r.Body).Decode(&body)
		inputs = body.Input
		w.WriteHeader(status)
		fmt.Fprint(w, reply)
	}))
	defer server.Close()
	t.Setenv("SALINE_EMBED_URL", server.URL+"/")
	c := Default()
	ctx := context.Background()

	reply = `{"data":[{"index":1,"embedding":` + vector(2) + `},{"index":0,"embedding":` + vector(1) + `}]}`
	got, err := c.Documents(ctx, []string{"a", "b"})
	if err != nil || got[0][0] != 1 || got[1][0] != 2 || inputs[0] != "a" {
		t.Errorf("documents: got %v, inputs %q", err, inputs)
	}
	reply = `{"data":[{"index":0,"embedding":` + vector(3) + `}]}`
	if q, err := c.Query(ctx, "trees"); err != nil || q[0] != 3 || !strings.HasSuffix(inputs[0], "Query: trees") {
		t.Errorf("query: got %v, inputs %q", err, inputs)
	}
	inputs = nil
	if q, err := c.Query(ctx, "trees"); err != nil || q[0] != 3 || inputs != nil {
		t.Errorf("the same query again: got %v, inputs %q", err, inputs)
	}

	for _, tc := range []struct{ reply, want string }{
		{reply, "missing"}, // One vector for two texts.
		{`{"data":[{"index":0,"embedding":[1,2]}]}`, "another model"},
		{`{"data":[{"index":5,"embedding":[]}]}`, "out of range"},
		{`oops`, "embedding server"},
	} {
		reply = tc.reply
		if _, err := c.Documents(ctx, []string{"a", "b"}); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("reply %.40q: got %v, want %q", tc.reply, err, tc.want)
		}
	}
	status, reply = 500, "too long"
	if _, err := c.Query(ctx, "a"); err == nil || !strings.Contains(err.Error(), "too long") {
		t.Errorf("status 500: got %v", err)
	}
}

func TestDocument(t *testing.T) {
	if got := Document("Trees", "Lemma", "Key", " a\n"); got != "Trees\nLemma (Key)\na" {
		t.Errorf("got %q", got)
	}
	long := Document("T", "Lemma", "", "x"+strings.Repeat("é", maxDocument))
	if len(long) > maxDocument+10 || strings.ContainsRune(long, '\uFFFD') || !strings.HasSuffix(long, "é") {
		t.Errorf("long text: %d bytes, ends %q", len(long), long[len(long)-4:])
	}
}
