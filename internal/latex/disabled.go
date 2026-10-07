package latex

import "strings"

// conditions follows the TeX conditionals of a paper whose outcome its source
// decides: \iftrue, \iffalse, \if0 and switches made with \newif. Authors use
// them to turn off text that readers of the paper never see.
type conditions struct {
	switches map[string]outcome // By command, such as \ifdraft.
	open     []outcome          // Conditionals whose \fi has not been reached.
	braces   int
	ignore   bool // Leave every conditional as written.
}

// outcome says whether the current branch of a conditional applies.
type outcome int

const (
	unknown outcome = iota // The conditional stays in the text.
	applies
	disabled
)

func when(holds bool) outcome {
	if holds {
		return applies
	}
	return disabled
}

// skipping reports whether the text at this point is turned off.
func (c *conditions) skipping() bool {
	for _, o := range c.open {
		if o == disabled {
			return true
		}
	}
	return false
}

// read takes in the next token of the source. If the token belongs to a
// conditional with a known outcome, and so is no part of the text, it returns
// true and the offset after it.
func (c *conditions) read(src string, kind Kind, cmd Command) (end int, remove bool) {
	if c.ignore {
		return 0, false
	}
	switch {
	case kind == OpenBrace && !c.skipping():
		c.braces++
	case kind == CloseBrace && !c.skipping():
		c.braces--
	}
	if kind != ControlWord {
		return 0, false
	}
	last := len(c.open) - 1
	switch name := cmd.Name; {
	case name == `\fi` && last >= 0:
		o := c.open[last]
		c.open = c.open[:last]
		return cmd.End, o != unknown
	case name == `\else` && last >= 0:
		switch c.open[last] {
		case applies:
			c.open[last] = disabled
		case disabled:
			c.open[last] = applies
		default:
			return 0, false
		}
		return cmd.End, true
	case endsInFi(name):
		if strings.HasSuffix(strings.TrimRight(src[:cmd.Offset], " \t\r\n"), `\newif`) {
			if !c.skipping() {
				c.switches[name] = disabled // As in TeX, until it is set.
			}
			return 0, false
		}
		if _, ok := c.switches[name]; !ok && strings.HasPrefix(src[cmd.End:], "{") {
			return 0, false // Its branches are arguments, as in \ifbool{x}{a}{b}.
		}
		o, end := c.test(src, cmd)
		c.open = append(c.open, o)
		return end, o != unknown
	case c.skipping():
	case name == `\let`:
		r := NewArgReader(src, cmd.End)
		target, _ := r.Required()
		r.skip('=')
		value, _ := r.Required()
		if _, ok := c.switches[target.Raw]; ok || value.Raw == `\iftrue` || value.Raw == `\iffalse` {
			c.set(target.Raw, value.Raw == `\iftrue`, value.Raw != `\iftrue` && value.Raw != `\iffalse`)
		}
	default:
		// Setting a switch, as in \drafttrue.
		for _, suffix := range []string{"true", "false"} {
			if stem, ok := strings.CutSuffix(name, suffix); ok {
				if key := `\if` + stem[1:]; c.switches[key] != unknown {
					c.set(key, suffix == "true", false)
				}
			}
		}
	}
	return 0, false
}

// set changes a switch. In a group or an argument, and in a conditional that is
// not understood, the change may not apply to what follows.
func (c *conditions) set(name string, holds, unclear bool) {
	for _, o := range c.open {
		unclear = unclear || o == unknown
	}
	if unclear || c.braces > 0 {
		c.switches[name] = unknown
		return
	}
	c.switches[name] = when(holds)
}

// test evaluates a conditional and returns the offset after its condition.
func (c *conditions) test(src string, cmd Command) (outcome, int) {
	switch cmd.Name {
	case `\iftrue`, `\iffalse`:
		return when(cmd.Name == `\iftrue`), cmd.End
	case `\if`:
		// \if compares the next two characters. The usual way to turn text off is
		// \if0 followed by a space or a line break, which are never equal.
		rest := strings.TrimLeft(src[cmd.End:], " \t")
		if len(rest) < 2 || rest[0] != '0' && rest[0] != '1' || !strings.ContainsRune(" \t\r\n01", rune(rest[1])) {
			return unknown, 0
		}
		return when(rest[0] == rest[1]), len(src) - len(rest) + 2
	}
	return c.switches[cmd.Name], cmd.End
}
