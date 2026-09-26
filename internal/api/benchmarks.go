package api

// How a benchmark run ended. These are also class names in the stylesheet.
const (
	solved     = "solved"
	failed     = "failed"
	unsearched = "unsearched" // Failed, and never looked anything up.
)

// benchmarks holds the numbers in the charts. A test compares the agent runs
// with the records in the benchmark directory. The others are in
// corpus/README.md.
type benchmarks struct {
	Finding []findingTask
	Speed   []speedTask
	Search  []measure
	Reading []measure
}

type findingTask struct {
	Name, id    string
	Web, Saline []string
}

type speedTask struct {
	Name, id    string
	Web, Saline int // Median seconds.
}

type measure struct {
	Name  string
	Value int
	Ours  bool
}

var all = []string{solved, solved, solved}

var recorded = benchmarks{
	Finding: []findingTask{
		{"Hiring the best candidate", "secretary", []string{unsearched, unsearched, unsearched}, []string{solved, solved, failed}},
		{"Thinning out meetings between two groups", "zorro", []string{unsearched, unsearched, unsearched}, all},
		{"Agreeing on a ranking in a network", "gossip", []string{failed, unsearched, unsearched}, all},
		{"Growing a tree with little memory", "prim", []string{solved, unsearched, unsearched}, all},
		{"Picking tokens for attention", "hisa", []string{solved, solved, failed}, all},
		{"Scheduling jobs of unknown length", "testing", []string{solved, solved, failed}, all},
		{"Covering every substring", "attractor", all, all},
		{"Finding a dense directed subgraph", "peeling", all, all},
		{"Shortening a formula", "preprocess", all, all},
		{"Splitting a staircase matrix", "staircase", all, all},
	},
	Speed: []speedTask{
		{"Compressing a graph", "compress", 42, 12},
		{"Covering every substring", "attractor", 42, 17},
		{"Hiring the best candidate", "secretary", 35, 12},
		{"Shortening a formula", "preprocess", 28, 12},
		{"Agreeing on a ranking", "gossip", 32, 16},
		{"Finding bubbles in a graph", "ultrabubble", 27, 12},
		{"Estimating PageRank", "power_method", 25, 10},
		{"Finding a dense subgraph", "peeling", 26, 12},
		{"Placing two stations", "two_stations", 23, 13},
		{"Counting hypertriangles", "complement", 50, 41},
	},
	Search: []measure{
		{"Statements, by words", 12, false},
		{"Statements, by meaning", 22, false},
		{"Statements, by both", 23, false},
		{"Everything, by words", 32, false},
		{"Everything, by both", 37, true},
	},
	Reading: []measure{
		{"Found", 651, true},
		{"With the same words", 628, true},
		{"With the same math symbols", 577, true},
	},
}
