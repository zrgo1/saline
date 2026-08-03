package api

import (
	"bufio"
	"encoding/json"
	"log/slog"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestPages(t *testing.T) {
	db := &fakeStore{}
	h := (&Server{Store: db, Log: slog.New(slog.DiscardHandler), Embed: fakeEmbed}).Handler()
	get := func(target string) (int, string) {
		r := httptest.NewRequest("GET", target, nil)
		r.Host = "saline.test"
		r.Header.Set("X-Forwarded-Proto", "https")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}

	// Every link and file that the pages use must exist.
	seen := map[string]bool{}
	local := regexp.MustCompile(`(?:href|src)="(/[^"]*|#[^"]*)"`)
	for _, page := range webPages {
		status, body := get(page.Path)
		if status != 200 || !strings.Contains(body, "https://saline.test") && (page.Path == "/" || page.Path == "/connect") {
			t.Errorf("%s: got %d, or no address to connect to", page.Path, status)
		}
		for _, m := range local.FindAllStringSubmatch(body, -1) {
			target := strings.ReplaceAll(m[1], "&amp;", "&")
			if id, ok := strings.CutPrefix(target, "#"); ok {
				if !strings.Contains(body, `id="`+id+`"`) {
					t.Errorf("%s: nothing has the id %q", page.Path, id)
				}
			} else if !seen[target] {
				seen[target] = true
				if status, _ := get(target); status != 200 {
					t.Errorf("%s: %s returns %d", page.Path, target, status)
				}
			}
		}
	}
	for _, m := range regexp.MustCompile(`url\(([^)]+)\)`).FindAllStringSubmatch(string(must(assets.ReadFile("web/site.css"))), -1) {
		if status, _ := get(assetPath + "/" + m[1]); status != 200 {
			t.Errorf("the stylesheet uses %s, which returns %d", m[1], status)
		}
	}

	for _, tc := range []struct {
		query  string
		status int
		want   string
	}{
		{"tree", 200, "<h3>Lemma <span>(Key)</span></h3>"},
		{"tree", 200, `If <span class="math">a&lt;b</span> by`},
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
	if _, body := get("/?q=a&kind=algorithm"); db.query.Kind != "algorithm" || !strings.Contains(body, `value="algorithm" checked`) {
		t.Errorf("the kind was not used or not kept: %q", db.query.Kind)
	}
	db.fail = true
	if status, body := get("/?q=a"); status != 500 || strings.Contains(body, "hunter2") || !strings.Contains(body, "not working right now") {
		t.Errorf("failure: got %d", status)
	}
}

// TestBenchmarks checks the charts of agent runs against the recorded runs.
func TestBenchmarks(t *testing.T) {
	type run struct {
		Task, Arm              string
		Passed, Total, Seconds int
		Tools                  map[string]int
	}
	read := func(name string) map[string][]run {
		file := must(os.Open("../../benchmark/" + name))
		defer file.Close()
		runs := map[string][]run{}
		lines := bufio.NewScanner(file)
		lines.Buffer(nil, 1<<20)
		for lines.Scan() {
			var r run
			if err := json.Unmarshal(lines.Bytes(), &r); err != nil {
				t.Fatal(err)
			}
			runs[r.Task+" "+r.Arm] = append(runs[r.Task+" "+r.Arm], r)
		}
		return runs
	}
	ends := func(runs []run) []string {
		var all []string
		for _, r := range runs {
			switch {
			case r.Passed == r.Total:
				all = append(all, solved)
			case r.Arm == "web" && r.Tools["WebSearch"]+r.Tools["WebFetch"] == 0:
				all = append(all, unsearched)
			default:
				all = append(all, failed)
			}
		}
		return all
	}
	same := func(a, b []string) bool {
		return slices.Equal(slices.Sorted(slices.Values(a)), slices.Sorted(slices.Values(b)))
	}
	runs := read("results-3.jsonl")
	total := map[string]int{}
	for _, task := range recorded.Finding {
		if web, saline := ends(runs[task.id+" web"]), ends(runs[task.id+" web+saline"]); !same(web, task.Web) || !same(saline, task.Saline) {
			t.Errorf("%s: recorded %v and %v", task.id, web, saline)
		}
		for _, end := range task.Web {
			total["web "+end]++
		}
		for _, end := range task.Saline {
			total["saline "+end]++
		}
	}
	if total["web solved"] != 17 || total["web unsearched"] != 10 || total["saline solved"] != 29 {
		t.Errorf("the text on the page is wrong: %v", total)
	}

	runs = read("results-2.jsonl")
	median := func(runs []run) int {
		var seconds []int
		for _, r := range runs {
			seconds = append(seconds, r.Seconds)
		}
		slices.Sort(seconds)
		return seconds[len(seconds)/2]
	}
	for _, task := range recorded.Speed {
		if web, saline := median(runs[task.id+" web"]), median(runs[task.id+" web+saline"]); web != task.Web || saline != task.Saline {
			t.Errorf("%s: recorded %d and %d seconds", task.id, web, saline)
		}
	}
}

func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}
