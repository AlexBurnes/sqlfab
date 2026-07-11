package migration

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// TNSDescriptor is the resolved connect target for one tnsnames.ora alias.
type TNSDescriptor struct {
	Host        string
	Port        int
	ServiceName string
}

var (
	tnsHostPattern = regexp.MustCompile(`(?i)\(HOST\s*=\s*([^)]+)\)`)
	tnsPortPattern = regexp.MustCompile(`(?i)\(PORT\s*=\s*([^)]+)\)`)
	tnsSvcPattern  = regexp.MustCompile(`(?i)\(SERVICE_NAME\s*=\s*([^)]+)\)`)
	tnsSidPattern  = regexp.MustCompile(`(?i)\(SID\s*=\s*([^)]+)\)`)
)

// ParseTNSNames reads a tnsnames.ora file and returns alias -> descriptor.
// Only ADDRESS (HOST/PORT) and CONNECT_DATA (SERVICE_NAME or SID) are
// extracted; go-ora needs nothing else to open a connection. Aliases are
// matched case-insensitively (Oracle convention), keys normalized upper.
func ParseTNSNames(path string) (map[string]TNSDescriptor, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	// Strip comments (lines starting with '#') before splitting into
	// per-alias entries, since '#' can't otherwise be told apart from
	// characters inside a descriptor.
	var cleaned strings.Builder
	for _, line := range strings.Split(string(data), "\n") {
		if idx := strings.IndexByte(strings.TrimSpace(line), '#'); idx == 0 {
			continue
		}
		cleaned.WriteString(line)
		cleaned.WriteByte('\n')
	}
	content := cleaned.String()

	result := map[string]TNSDescriptor{}
	for _, e := range splitTopLevelEntries(content) {
		desc := TNSDescriptor{}
		if m := tnsHostPattern.FindStringSubmatch(e.body); m != nil {
			desc.Host = strings.TrimSpace(m[1])
		}
		if m := tnsPortPattern.FindStringSubmatch(e.body); m != nil {
			port, err := strconv.Atoi(strings.TrimSpace(m[1]))
			if err == nil {
				desc.Port = port
			}
		}
		if m := tnsSvcPattern.FindStringSubmatch(e.body); m != nil {
			desc.ServiceName = strings.TrimSpace(m[1])
		} else if m := tnsSidPattern.FindStringSubmatch(e.body); m != nil {
			desc.ServiceName = strings.TrimSpace(m[1])
		}
		if desc.Host == "" {
			continue // not a resolvable alias (e.g. IFILE or malformed entry)
		}
		for _, alias := range strings.Split(e.name, ",") {
			result[strings.ToUpper(strings.TrimSpace(alias))] = desc
		}
	}
	return result, nil
}

type tnsEntry struct {
	name string
	body string
}

// splitTopLevelEntries splits tnsnames.ora content into "alias = (...)"
// entries, tracking paren depth so nested "(ADDRESS = (...))"-style
// sub-groups are never mistaken for a new top-level alias.
func splitTopLevelEntries(content string) []tnsEntry {
	var entries []tnsEntry
	nameStart := 0
	for i := 0; i < len(content); i++ {
		if content[i] != '(' {
			continue
		}
		name := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(content[nameStart:i]), "="))
		bodyStart := i
		bodyEnd := matchingParen(content, i)
		if bodyEnd < 0 {
			bodyEnd = len(content) - 1
		}
		bodyEnd++
		if name != "" {
			entries = append(entries, tnsEntry{name: name, body: content[bodyStart:bodyEnd]})
		}
		i = bodyEnd - 1
		nameStart = bodyEnd
	}
	return entries
}

// matchingParen returns the index of the ')' matching the '(' at open.
func matchingParen(content string, open int) int {
	depth := 0
	for i := open; i < len(content); i++ {
		switch content[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// ResolveTNSAlias looks up alias (case-insensitive) in the tnsnames.ora
// file at path.
func ResolveTNSAlias(path, alias string) (TNSDescriptor, error) {
	all, err := ParseTNSNames(path)
	if err != nil {
		return TNSDescriptor{}, err
	}
	desc, ok := all[strings.ToUpper(alias)]
	if !ok {
		return TNSDescriptor{}, fmt.Errorf("alias %q not found in %s", alias, path)
	}
	return desc, nil
}
