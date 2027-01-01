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
	var curCmd []string
	var curPipe [][]string
	pipeOpen := false
	pendingOp := opStart
	finalizeCmd := func() {
		if len(curCmd) > 0 {
			curPipe = append(curPipe, append([]string{}, curCmd...))
			curCmd = curCmd[:0]
			pipeOpen = false
		}
	}
	// pendingOp is the operator linking the previous pipeline to this one.
	finalizePipe := func() error {
		finalizeCmd()
		if pipeOpen {
			return fmt.Errorf("syntax error: missing command after |")
		}
		if len(curPipe) == 0 {
			return fmt.Errorf("syntax error: missing command before operator")
		}
		pipes = append(pipes, pipeline{op: pendingOp, cmds: curPipe})
		curPipe = nil
		pendingOp = opStart
		return nil
	}
	for _, t := range toks {
		if t.word {
			curCmd = append(curCmd, t.val)
			pipeOpen = false
			continue
		}
		switch t.val {
		case "|":
			finalizeCmd()
			if len(curPipe) == 0 {
				return nil, fmt.Errorf("syntax error: missing command before |")
			}
			pipeOpen = true
		case "&&", "||", ";":
			if pipeOpen {
				return nil, fmt.Errorf("syntax error: missing command after |")
			}
			op := opSemi
			if t.val == "&&" {
				op = opAnd
			} else if t.val == "||" {
				op = opOr
			}
			if err := finalizePipe(); err != nil {
				return nil, err
			}
			pendingOp = op
		case "&":
			return nil, fmt.Errorf("standalone & is not supported; use &&")
		}
	}
	if err := finalizePipe(); err != nil {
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
				continue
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
	return cmdResult{
		text: fmt.Sprintf("unknown command %q (use help to list commands)", name),
		code: 127,
	}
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
