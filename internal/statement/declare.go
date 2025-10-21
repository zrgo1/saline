package statement

import (
	"path"
	"slices"
	"sort"
	"strings"

	"saline/internal/latex"
)

// common holds names that document classes often declare themselves. They
// apply only when the bundle has no declaration for the environment.
var common = map[string]string{
	"theorem": "Theorem", "thm": "Theorem",
	"lemma": "Lemma", "lem": "Lemma",
	"corollary": "Corollary", "cor": "Corollary",
	"proposition": "Proposition", "prop": "Proposition",
	"definition": "Definition", "defn": "Definition",
	"assumption": "Assumption", "axiom": "Axiom", "claim": "Claim",
	"conjecture": "Conjecture", "example": "Example", "fact": "Fact",
	"observation": "Observation", "problem": "Problem", "remark": "Remark",
}

// declarations maps theorem environments to their printed names. The paper
// itself takes priority over style and class files in the bundle.
func declarations(text string, files map[string]string) map[string]string {
	names := map[string]string{}
	declare(names, text)

	var styles []string
	for name := range files {
		if ext := path.Ext(name); ext == ".sty" || ext == ".cls" {
			styles = append(styles, name)
		}
	}
	sort.Strings(styles)
	for _, name := range styles {
		declare(names, files[name])
	}
	for env, name := range common {
		if _, ok := names[env]; !ok {
			names[env] = name
		}
	}
	return names
}

// declare adds the declarations in src, keeping names that are already set.
func declare(names map[string]string, src string) {
	add := func(env, name string) {
		env = strings.TrimSpace(env)
		if _, ok := names[env]; !ok && env != "" {
			names[env] = strings.TrimSpace(name)
		}
	}
	for cmd := range latex.Commands(src) {
		switch cmd.Name {
		case `\newtheorem`:
			// \newtheorem{env}[counter]{Name}[within], or \newtheorem*{env}{Name}
			start := cmd.End
			if strings.HasPrefix(src[start:], "*") {
				start++
			}
			r := latex.NewArgReader(src, start)
			env, err := r.Required()
			if err != nil {
				continue
			}
			if _, _, err := r.Optional(); err != nil {
				continue
			}
			if name, err := r.Required(); err == nil {
				add(env.Body, name.Body)
			}
		case `\declaretheorem`:
			// \declaretheorem[name=Name, ...]{env}
			r := latex.NewArgReader(src, cmd.End)
			options, _, err := r.Optional()
			if err != nil {
				continue
			}
			envs, err := r.Required()
			if err != nil {
				continue
			}
			name := option(options.Body, "name", "title", "heading")
			for _, env := range strings.Split(envs.Body, ",") {
				env = strings.TrimSpace(env)
				if name != "" {
					add(env, name)
				} else if env != "" {
					add(env, strings.ToUpper(env[:1])+env[1:])
				}
			}
		}
	}
}

// option returns the value of the first of the given keys in a key=value list.
// Commas inside braces do not separate items.
func option(list string, keys ...string) string {
	depth, start := 0, 0
	for i := 0; i <= len(list); i++ {
		if i < len(list) {
			switch list[i] {
			case '{':
				depth++
			case '}':
				depth--
			}
			if list[i] != ',' || depth > 0 {
				continue
			}
		}
		key, value, _ := strings.Cut(list[start:i], "=")
		if slices.Contains(keys, strings.TrimSpace(key)) {
			value = strings.TrimSpace(value)
			if strings.HasPrefix(value, "{") && strings.HasSuffix(value, "}") {
				value = value[1 : len(value)-1]
			}
			return value
		}
		start = i + 1
	}
	return ""
}
