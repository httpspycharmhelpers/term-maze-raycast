package main

import (
	"fmt"
	"strings"
)

// ---- commandlinelexing/syntax ----

type opType int

const (
	opStart opType = iota
	opPipe
	opAnd
	opOr
	opSemi
)

type pipeline struct {
	op   opType
	cmds [][]string
}

type tok struct {
	word bool
	val  string
}

func tokenize(line string) ([]tok, error) {
	var toks []tok
	rs := []rune(line)
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			toks = append(toks, tok{word: true, val: string(cur)})
			cur = cur[:0]
		}
	}
	i := 0
	n := len(rs)
	for i < n {
		c := rs[i]
		switch c {
		case ' ', '\t':
			flush()
			i++
		case '\\':
			i++
			if i < n {
				cur = append(cur, rs[i])
				i++
			}
		case '"', '\'':
			q := c
			i++
			closed := false
			for i < n {
				if rs[i] == q {
					closed = true
					i++
					break
				}
				if rs[i] == '\\' && i+1 < n {
					cur = append(cur, rs[i+1])
					i += 2
					continue
				}
				cur = append(cur, rs[i])
				i++
			}
			if !closed {
				return nil, fmt.Errorf("unterminated quote")
			}
		case '|', '&', ';':
			flush()
			if c == '|' {
				if i+1 < n && rs[i+1] == '|' {
					toks = append(toks, tok{val: "||"})
					i += 2
				} else {
					toks = append(toks, tok{val: "|"})
					i++
				}
			} else if c == '&' {
				if i+1 < n && rs[i+1] == '&' {
					toks = append(toks, tok{val: "&&"})
					i += 2
				} else {
					toks = append(toks, tok{val: "&"})
					i++
				}
			} else {
				toks = append(toks, tok{val: ";"})
				i++
			}
		default:
			cur = append(cur, c)
			i++
		}
	}
	flush()
	return toks, nil
}

func parse(line string) ([]pipeline, error) {
	toks, err := tokenize(line)
	if err != nil {
		return nil, err
	}
	var pipes []pipeline
	curOp := opStart
	var curCmd []string
	var curPipe []string
	finalizeCmd := func() {
		if len(curCmd) > 0 {
			curPipe = append(curPipe, strings.Join(curCmd, "\x00"))
			curCmd = curCmd[:0]
		}
	}
	finalizePipe := func(op opType) error {
		finalizeCmd()
		if len(curPipe) == 0 {
			return fmt.Errorf("syntax error: missing command after operator")
		}
		cmds := make([][]string, len(curPipe))
		for i, c := range curPipe {
			parts := strings.Split(c, "\x00")
			cmds[i] = parts
		}
		pipes = append(pipes, pipeline{op: curOp, cmds: cmds})
		curPipe = curPipe[:0]
		curOp = op
		return nil
	}
	for _, t := range toks {
		if t.word {
			curCmd = append(curCmd, t.val)
			continue
		}
		switch t.val {
		case "|":
			finalizeCmd()
			if len(curPipe) == 0 {
				return nil, fmt.Errorf("syntax error: missing command before |")
			}
		case "&&", "||", ";":
			if err := finalizePipe(opSemi); err != nil {
				return nil, err
			}
			if t.val == "&&" {
				pipes[len(pipes)-1].op = opAnd
			} else if t.val == "||" {
				pipes[len(pipes)-1].op = opOr
			}
		case "&":
			return nil, fmt.Errorf("standalone & is not supported; use &&")
		}
	}
	if err := finalizePipe(opStart); err != nil {
		return nil, err
	}
	return pipes, nil
}

// ---- execute ----

func executeLine(line string) int {
	line = strings.TrimSpace(line)
	if line == "" {
		return 0
	}
	pipes, err := parse(line)
	if err != nil {
		cmdPrint(err.Error())
		return 2
	}
	exit := 0
	for i, p := range pipes {
		if i > 0 {
			op := p.op
			if op == opAnd && exit != 0 {
				break
			}
			if op == opOr && exit == 0 {
				continue
			}
		}
		out := runPipeline(p.cmds)
		exit = out.code
		if out.text != "" {
			cmdPrint(out.text)
		}
	}
	return exit
}

type cmdResult struct {
	text string
	code int
}

func runPipeline(cmds [][]string) cmdResult {
	var feed []byte
	var last cmdResult
	for _, c := range cmds {
		if len(c) == 0 {
			return cmdResult{text: "empty command", code: 127}
		}
		last = runCmd(c, feed)
		feed = []byte(last.text)
	}
	return last
}

func runCmd(args []string, stdin []byte) cmdResult {
	if len(args) == 0 {
		return cmdResult{code: 127, text: "empty command"}
	}
	name := args[0]
	if h, ok := builtins[name]; ok {
		out, code := safeBuiltin(name, h, args[1:])
		return cmdResult{text: out, code: code}
	}
	if spec, ok := findEnabledModCommand(name); ok {
		return runModCommand(spec, args[1:], stdin)
	}
	if isUnimplemented(name) {
		return cmdResult{text: fmt.Sprintf("%s: not implemented yet", name), code: 1}
	}
	return cmdResult{
		text: fmt.Sprintf("unknown command %q (use help to list commands)", name),
		code: 127,
	}
}

var unimplemented = map[string]bool{}

func isUnimplemented(name string) bool {
	if unimplemented[name] {
		return true
	}
	for k := range unimplemented {
		if strings.HasPrefix(name, k+" ") {
			return true
		}
	}
	return false
}

func safeBuiltin(name string, h builtinFunc, args []string) (out string, code int) {
	code = 1
	defer func() {
		if r := recover(); r != nil {
			out = fmt.Sprintf("%s: bad arguments or internal error (%v); use help for usage", name, r)
			code = 1
		}
	}()
	return h(args)
}
