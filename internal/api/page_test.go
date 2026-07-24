package api

import (
	"log/slog"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestPage(t *testing.T) {
	db := &fakeStore{}
	h := (&Server{Store: db, Log: slog.New(slog.DiscardHandler), Embed: embed}).Handler()
	get := func(target string) (int, string) {
		r := httptest.NewRequest("GET", target, nil)
		r.Host = "saline.test"
		r.Header.Set("X-Forwarded-Proto", "https")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	for _, tc := range []struct {
		query  string
		status int
		want   string
	}{
		{"", 200, "saline https://saline.test/mcp</code>"},
		{"", 200, `<a href="/?q=when%20does%20benign`},
		{"tree", 200, "<h3>Lemma (Key)</h3>"},
		{"tree", 200, "If $a&lt;b$ by"},
		{"tree", 200, "A; B"},
		{"nothing", 200, "Nothing matches"},
		{"offline", 200, "Only exact words were matched"},
		{strings.Repeat("a", maxQuery+1), 400, "the query is longer than"},
		{`"><script>x</script>`, 200, `value="&#34;&gt;&lt;script&gt;`},
	} {
		if status, body := get("/?q=" + url.QueryEscape(tc.query)); status != tc.status || !strings.Contains(body, tc.want) {
			t.Errorf("%.40q: got %d without %q", tc.query, status, tc.want)
		}
	}

	if _, body := get("/?q=a&kind=algorithm"); db.query.Kind != "algorithm" || !strings.Contains(body, `value="algorithm" selected`) {
		t.Errorf("the kind was not used or not kept: %q", db.query.Kind)
	}
	db.fail = true
	if status, body := get("/?q=a"); status != 500 || strings.Contains(body, "hunter2") || !strings.Contains(body, "not working right now") {
		t.Errorf("failure: got %d", status)
	}
}
