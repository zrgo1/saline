package source

import "encoding/json"

const (
	readmeName  = "00README.json"
	readmeLimit = 1 << 20
)

// declaredRoots returns the files that arXiv's 00README.json marks as top
// level, in order. The file is a hint, so malformed content yields no roots
// instead of failing the inspection.
func declaredRoots(data []byte) []string {
	var readme struct {
		Sources []struct {
			Filename string `json:"filename"`
			Usage    string `json:"usage"`
		} `json:"sources"`
	}
	roots := []string{}
	if json.Unmarshal(data, &readme) != nil {
		return roots
	}
	for _, src := range readme.Sources {
		if src.Usage == "toplevel" && src.Filename != "" {
			roots = append(roots, src.Filename)
		}
	}
	return roots
}
