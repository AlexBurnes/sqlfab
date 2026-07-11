package migration

import (
	"fmt"

	"github.com/antlr4-go/antlr/v4"

	"github.com/AlexBurnes/sqlfab/pkg/migration/grammar/oracle"
)

// SyntaxIssue is one syntax error reported by an engine's ANTLR grammar for
// a single Statement.Text (see ParseStatements).
type SyntaxIssue struct {
	Line    int
	Column  int
	Message string
}

func (i SyntaxIssue) String() string {
	return fmt.Sprintf("line %d:%d %s", i.Line, i.Column, i.Message)
}

// syntaxErrorCollector implements antlr.ErrorListener, collecting syntax
// errors instead of the default behaviour of printing them to stderr.
type syntaxErrorCollector struct {
	*antlr.DefaultErrorListener
	issues []SyntaxIssue
}

func (c *syntaxErrorCollector) SyntaxError(_ antlr.Recognizer, _ interface{}, line, column int, msg string, _ antlr.RecognitionException) {
	c.issues = append(c.issues, SyntaxIssue{Line: line, Column: column, Message: msg})
}

// CheckSyntax checks the syntax of a single statement's SQL/PLSQL text
// against the grammar for the given engine. An empty, non-nil issues slice
// or an error means the engine isn't supported yet.
//
// Engine names match the "engine" value in the Svyazcom sources config
// (see svyazcomconfig.go), lowercased: "oracle" is implemented; other
// engines (postgres, sqlite, mysql, mssql - per ТЗ section 4) are stage-2
// work not yet done.
func CheckSyntax(engine, text string) ([]SyntaxIssue, error) {
	switch engine {
	case "oracle":
		return checkOracleSyntax(text), nil
	default:
		return nil, fmt.Errorf("syntax checking for engine %q is not implemented yet", engine)
	}
}

// checkOracleSyntax parses text as a PL/SQL script (the grammar's
// sql_script rule, which accepts one or more SQL*Plus-flavoured statements
// terminated by ';' and/or a lone '/') and returns any syntax errors found.
// A trailing ';' is appended if missing, since stage 1 (ParseStatements)
// strips statement terminators.
func checkOracleSyntax(text string) []SyntaxIssue {
	trimmed := trimTrailingSpace(text)
	if trimmed == "" {
		return nil
	}
	if !hasStatementTerminator(trimmed) {
		trimmed += ";"
	}

	input := antlr.NewInputStream(trimmed)

	lexerErrs := &syntaxErrorCollector{}
	lexer := oracle.NewPlSqlLexer(input)
	lexer.RemoveErrorListeners()
	lexer.AddErrorListener(lexerErrs)

	tokens := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)

	parserErrs := &syntaxErrorCollector{}
	p := oracle.NewPlSqlParser(tokens)
	p.RemoveErrorListeners()
	p.AddErrorListener(parserErrs)

	p.Sql_script()

	issues := make([]SyntaxIssue, 0, len(lexerErrs.issues)+len(parserErrs.issues))
	issues = append(issues, lexerErrs.issues...)
	issues = append(issues, parserErrs.issues...)
	return issues
}

func trimTrailingSpace(s string) string {
	i := len(s)
	for i > 0 && (s[i-1] == ' ' || s[i-1] == '\t' || s[i-1] == '\n' || s[i-1] == '\r') {
		i--
	}
	return s[:i]
}

func hasStatementTerminator(s string) bool {
	last := s[len(s)-1]
	return last == ';' || last == '/'
}
