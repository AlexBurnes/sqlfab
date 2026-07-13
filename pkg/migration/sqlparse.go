package migration

import (
	"regexp"
	"strings"
)

// StatementKind identifies what a parsed Statement represents.
type StatementKind int

const (
	// StatementQuery is a SQL statement or PL/SQL block ready for
	// engine-specific syntax checking (stage 2, ANTLR grammars).
	StatementQuery StatementKind = iota
	// StatementInclude is an "@ path" directive: include another file.
	StatementInclude
	// StatementConnect is a "connect name;" directive: switch the active
	// connection (and therefore engine) for statements that follow.
	StatementConnect
	// StatementDirective is a roam-sql control command that is not SQL at
	// all and must never reach an engine's grammar: "whenever error
	// [code|name] continue|break;", "print ...;", "set name=value;" (see
	// roam-sql.pl's help()/process()). Kept out of StatementQuery so
	// stage 2 skips them automatically.
	StatementDirective
)

// Statement is one unit produced by splitting a migration file's raw content.
// It is the boundary between stage 1 (this file: split into statements,
// track which connection/engine each one targets) and stage 2 (per-engine
// ANTLR syntax checking of Text).
type Statement struct {
	Kind StatementKind
	// Text is the raw SQL/PLSQL text for StatementQuery. Empty for the
	// other kinds.
	Text string
	// Target is the include path for StatementInclude, or the connection
	// name for StatementConnect. Empty for StatementQuery.
	Target string
	// Connection is the name of the connect directive active when this
	// statement was parsed (empty if no connect directive has been seen
	// yet in this file). Only meaningful for StatementQuery.
	Connection string
	// Terminator is the character that closed this StatementQuery - ";"
	// for a plain statement, "/" for a PL/SQL block closed by a lone "/"
	// on its own line (SQL*Plus style). Empty for the other Kinds, and
	// empty for a StatementQuery that reached EOF without an explicit
	// terminator (the final flush in run()). Text itself never includes
	// the terminator - reconstructing a statement's exact original text
	// (e.g. to insert a comment before it, see collect's request
	// numbering) needs both.
	Terminator string
}

// connectPattern matches the query text of a "connect name;" statement,
// mirroring roam-sql.pl's /^[\s\t]*connect[\s\t]+([^\s\t\n\r\;]+)/i.
var connectPattern = regexp.MustCompile(`(?i)^[ \t]*connect[ \t]+([^\s;]+)`)

// directivePattern matches roam-sql's own control commands, which are not
// SQL and must never be sent to an engine's grammar (stage 2): "whenever
// error [code|name] continue|break;", "print ...;", "set name=value;" -
// see roam-sql.pl's help()/process().
var directivePattern = regexp.MustCompile(`(?i)^[ \t]*(whenever|print|set)\b`)

// createBlockPattern matches a "create [or replace [<modifiers>]]
// trigger|function|procedure|package|type" phrase, which opens a PL/SQL
// block whose ';' terminators must not split the statement. Up to 4 extra
// words are tolerated between "create" and the object-type keyword to
// cover Oracle's CREATE modifiers (or replace, editionable,
// noneditionable, force, noforce, and combinations of those) without
// enumerating them all.
//
// "type" (matching both "type" specs and "type body") was missing until
// found live 2026-07-11: a TYPE BODY's member procedures/functions
// commonly declare a local variable before their own "begin" (e.g.
// "final member procedure p(...) is\n  v json_element_t;\nbegin..."), and
// without "type" here that variable declaration's ';' - reached before
// this pattern ever set inBlock true, since CREATE...TYPE BODY itself
// never matched - split the statement mid-header, corrupting everything
// from the first "begin" onward.
var createBlockPattern = regexp.MustCompile(`^create(?:\s+\S+){0,4}?\s+(?:trigger|function|procedure|package|type)\b`)

// ParseStatements splits raw migration file content into statements. It
// mirrors the tokenizing rules used by roam-sql.pl's prepare(): quoted
// strings ('...', "...", Postgres $tag$...$tag$, Oracle q'[...]' /
// q"{...}" / q'(...)' / q'<...>'), line comments (--, kept in the query
// text) and meta comments (#, dropped entirely - reserved for directives
// like "#migration:"), block comments (/* ... */, kept), and PL/SQL blocks
// (begin / declare / create [or replace] trigger|function|procedure|package,
// closed by a lone "/" on its own line, SQL*Plus style) so that ';' inside
// any of those does not split a statement.
//
// "@ path" is recognised as an include directive and "connect name;" as a
// connection-switch directive; both terminate the current statement.
// Every StatementQuery is tagged with the Connection name active at the
// point it was parsed, resolved later against config to determine which
// engine's ANTLR grammar should check its syntax (stage 2).
func ParseStatements(content string) []Statement {
	p := &sqlParser{
		src: []rune(content),
	}
	return p.run()
}

type sqlParser struct {
	src               []rune
	pos               int
	stmts             []Statement
	cur               strings.Builder
	inBlock           bool   // inside begin/declare/create...trigger|function|procedure|package
	atLineHead        bool   // true if nothing has been written to cur since the last newline
	phrase            string // tracks "create ..." to detect trigger/function/procedure/package
	activeConn        string // name from the most recent "connect name;" statement
	pendingTerminator string // set by endStatement/endBlock right before flushPending; see Statement.Terminator
}

func (p *sqlParser) run() []Statement {
	p.atLineHead = true
	for p.pos < len(p.src) {
		switch c := p.src[p.pos]; {
		case p.tryDollarQuote(c):
		case p.tryOracleQuote(c):
		case c == '\'' || c == '"':
			p.consumeSimpleQuote(c)
		case c == '-' && p.peekAt(1) == '-':
			p.consumeLineComment()
		case c == '#':
			p.skipMetaComment()
		case c == '/' && p.peekAt(1) == '*':
			p.consumeBlockComment()
		case c == '/' && p.atLineHead && p.inBlock:
			p.pos++
			p.endBlock()
		case c == '@':
			p.consumeInclude()
		case c == ';':
			p.pos++
			p.endStatement()
		case c == '\n':
			p.cur.WriteRune(c)
			p.pos++
			p.atLineHead = true
		default:
			p.consumeWord()
		}
	}
	p.flushPending()
	return p.stmts
}

func (p *sqlParser) peekAt(offset int) rune {
	if p.pos+offset >= len(p.src) {
		return 0
	}
	return p.src[p.pos+offset]
}

// tryDollarQuote consumes a Postgres $tag$ ... $tag$ literal starting at the
// current position, if present. Returns false (no-op) otherwise.
func (p *sqlParser) tryDollarQuote(c rune) bool {
	if c != '$' {
		return false
	}
	start := p.pos
	i := p.pos + 1
	for i < len(p.src) && p.src[i] != '$' && p.src[i] != '\n' {
		i++
	}
	if i >= len(p.src) || p.src[i] != '$' {
		return false
	}
	tag := string(p.src[p.pos+1 : i])
	closer := "$" + tag + "$"
	closerIdx := indexRunesFrom(p.src, i+1, []rune(closer))
	if closerIdx < 0 {
		return false
	}
	end := closerIdx + len(closer)
	p.cur.WriteString(string(p.src[start:end]))
	p.pos = end
	p.atLineHead = false
	return true
}

// tryOracleQuote consumes an Oracle q'[...]' / q"[...]" style quoted string
// (q followed by a quote char and a delimiter), if present.
func (p *sqlParser) tryOracleQuote(c rune) bool {
	if c != 'q' && c != 'Q' {
		return false
	}
	if p.peekAt(1) != '\'' && p.peekAt(1) != '"' {
		return false
	}
	if p.peekAt(2) == 0 {
		return false
	}
	quote := p.peekAt(1)
	open := p.peekAt(2)
	closeDelim := matchingDelimiter(open)
	closer := string(closeDelim) + string(quote)
	start := p.pos
	i := p.pos + 3
	closerIdx := indexRunesFrom(p.src, i, []rune(closer))
	if closerIdx < 0 {
		return false
	}
	end := closerIdx + len(closer)
	p.cur.WriteString(string(p.src[start:end]))
	p.pos = end
	p.atLineHead = false
	return true
}

func matchingDelimiter(open rune) rune {
	switch open {
	case '(':
		return ')'
	case '[':
		return ']'
	case '{':
		return '}'
	case '<':
		return '>'
	default:
		return open
	}
}

// consumeSimpleQuote consumes a plain '...' or "..." string, no escaping
// (matches roam-sql's [^quote]*quote behaviour).
func (p *sqlParser) consumeSimpleQuote(quote rune) {
	start := p.pos
	i := p.pos + 1
	for i < len(p.src) && p.src[i] != quote {
		i++
	}
	if i < len(p.src) {
		i++ // include closing quote
	}
	p.cur.WriteString(string(p.src[start:i]))
	p.pos = i
	p.atLineHead = false
}

func (p *sqlParser) consumeLineComment() {
	start := p.pos
	i := p.pos + 2
	for i < len(p.src) && p.src[i] != '\n' {
		i++
	}
	p.cur.WriteString(string(p.src[start:i]))
	p.pos = i
	p.atLineHead = false
}

// skipMetaComment drops a "# ..." line entirely - reserved for tool
// metadata such as "#migration: path;md5" written by collect.
func (p *sqlParser) skipMetaComment() {
	i := p.pos
	for i < len(p.src) && p.src[i] != '\n' {
		i++
	}
	p.pos = i
}

func (p *sqlParser) consumeBlockComment() {
	start := p.pos
	i := p.pos + 2
	for i+1 < len(p.src) && (p.src[i] != '*' || p.src[i+1] != '/') {
		i++
	}
	if i+1 < len(p.src) {
		i += 2
	} else {
		i = len(p.src)
	}
	p.cur.WriteString(string(p.src[start:i]))
	p.pos = i
	p.atLineHead = false
}

// consumeInclude parses an "@ path" directive up to ';' or newline and emits
// it as a StatementInclude, first flushing any pending query.
func (p *sqlParser) consumeInclude() {
	p.flushPending()
	i := p.pos + 1
	for i < len(p.src) && p.src[i] != '\n' && p.src[i] != ';' {
		i++
	}
	target := strings.TrimSpace(string(p.src[p.pos+1 : i]))
	p.stmts = append(p.stmts, Statement{Kind: StatementInclude, Target: target})
	p.pos = i
	p.atLineHead = false
}

// consumeWord reads one "word" (run of non-special characters) and, outside
// a PL/SQL block, checks whether it opens one (begin/declare/create ...
// trigger|function|procedure|package).
func (p *sqlParser) consumeWord() {
	start := p.pos
	i := p.pos
	for i < len(p.src) && !isBoundary(p.src[i]) {
		i++
	}
	if i == start {
		// single boundary-ish rune (whitespace, unhandled punctuation) - consume as-is
		p.cur.WriteRune(p.src[i])
		p.pos = i + 1
		if p.src[start] != ' ' && p.src[start] != '\t' {
			p.atLineHead = false
		}
		return
	}
	word := string(p.src[start:i])
	p.cur.WriteString(word)
	p.pos = i
	p.atLineHead = false

	if p.inBlock {
		return
	}
	lower := strings.ToLower(word)
	switch lower {
	case "begin", "declare":
		p.inBlock = true
	case "create":
		p.phrase = word
	default:
		if p.phrase != "" {
			p.phrase += " " + word
			if createBlockPattern.MatchString(strings.ToLower(p.phrase)) {
				p.inBlock = true
				p.phrase = ""
			}
		}
	}
}

// isBoundary reports whether r ends a "word" token. '$' is deliberately
// NOT a boundary: Oracle identifiers commonly embed it (e.g. the
// sq$/tr$-suffix naming convention used throughout this codebase, like
// "contract_operator_prices$sq$id"). Treating a mid-identifier '$' as a
// boundary made the main dispatch loop re-examine it as a fresh token
// start and misfire tryDollarQuote - which then searched forward for the
// next matching "$tag$" ANYWHERE later in the file (a genuine postgres
// dollar-quoted string can span many lines) and swallowed everything in
// between, including entire CREATE TRIGGER/FUNCTION/PROCEDURE statements
// that happened to repeat the same identifier. A standalone postgres-style
// "$tag$" is still detected correctly by tryDollarQuote, because it is
// only ever reached as the current dispatch character when it was NOT
// already absorbed into a preceding word by consumeWord (i.e. it's
// preceded by whitespace or another real boundary, not by an identifier
// character).
func isBoundary(r rune) bool {
	switch r {
	case ' ', '\t', '\n', ';', '@', '#', '\'', '"', '-', '/':
		return true
	default:
		return false
	}
}

// endBlock closes a PL/SQL block on a lone "/" line (SQL*Plus convention)
// and emits the accumulated text as a statement.
func (p *sqlParser) endBlock() {
	p.inBlock = false
	p.pendingTerminator = "/"
	p.flushPending()
}

// endStatement closes a statement on ';' outside a PL/SQL block. If the
// text is "connect name", it is emitted as StatementConnect and becomes the
// active connection for subsequent queries; otherwise it is emitted as
// StatementQuery tagged with the currently active connection.
func (p *sqlParser) endStatement() {
	if p.inBlock {
		p.cur.WriteRune(';')
		return
	}
	p.pendingTerminator = ";"
	p.flushPending()
}

func (p *sqlParser) flushPending() {
	text := p.cur.String()
	p.cur.Reset()
	terminator := p.pendingTerminator
	p.pendingTerminator = ""
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return
	}
	if m := connectPattern.FindStringSubmatch(trimmed); m != nil {
		p.activeConn = m[1]
		p.stmts = append(p.stmts, Statement{Kind: StatementConnect, Target: m[1]})
		return
	}
	if directivePattern.MatchString(trimmed) {
		p.stmts = append(p.stmts, Statement{Kind: StatementDirective, Text: text})
		return
	}
	p.stmts = append(p.stmts, Statement{
		Kind:       StatementQuery,
		Text:       text,
		Connection: p.activeConn,
		Terminator: terminator,
	})
}

// ConnectionsUsed returns the distinct connection names referenced by
// "connect name;" directives among the given statements, in first-seen
// order.
func ConnectionsUsed(stmts []Statement) []string {
	seen := make(map[string]struct{})
	var names []string
	for _, s := range stmts {
		if s.Kind != StatementConnect {
			continue
		}
		if _, ok := seen[s.Target]; ok {
			continue
		}
		seen[s.Target] = struct{}{}
		names = append(names, s.Target)
	}
	return names
}

func indexRunesFrom(src []rune, from int, needle []rune) int {
	if from < 0 {
		from = 0
	}
	for i := from; i+len(needle) <= len(src); i++ {
		match := true
		for j := range needle {
			if src[i+j] != needle[j] {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}
