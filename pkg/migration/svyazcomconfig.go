package migration

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// LoadSourcesConfig reads a Svyazcom-style config file - the curly-brace,
// "key = value", "#"-comment, "include other.conf" format used in
// production by roam-support (etc/db.conf, etc/roam-ctrl.conf) - and
// returns its "sources { name { engine = ... } }" block as
// name -> SourceConfig. This is the same config roam-sql.pl resolves a
// "connect name;" directive against at runtime, so migration-go's stage-1
// connection check (see checkConnections) must read the real file, not a
// separate config format of its own.
//
// base/user/pswd are returned too (needed to actually open a connection -
// see Connect in oracle_conn.go); any other engine-specific keys (e.g.
// max_shared_cursors, foreign_keys) are parsed but not returned.
func LoadSourcesConfig(path string) (map[string]SourceConfig, error) {
	root, err := parseSvyazcomConfigFile(path, map[string]bool{})
	if err != nil {
		return nil, err
	}
	sources := map[string]SourceConfig{}
	block, ok := root.blocks["sources"]
	if !ok {
		return sources, nil
	}
	for name, sub := range block.blocks {
		sources[name] = SourceConfig{
			Engine: strings.ToLower(sub.values["engine"]),
			Base:   sub.values["base"],
			User:   sub.values["user"],
			Pswd:   sub.values["pswd"],
		}
	}
	return sources, nil
}

type configNode struct {
	values map[string]string
	blocks map[string]*configNode
}

func newConfigNode() *configNode {
	return &configNode{values: map[string]string{}, blocks: map[string]*configNode{}}
}

func parseSvyazcomConfigFile(path string, seen map[string]bool) (*configNode, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve path %s: %w", path, err)
	}
	if seen[abs] {
		return nil, fmt.Errorf("include loop detected at %s", path)
	}
	seen[abs] = true

	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	defer func() { _ = f.Close() }()

	root := newConfigNode()
	scanner := bufio.NewScanner(f)
	dir := filepath.Dir(path)
	if err := parseSvyazcomConfigLines(scanner, root, dir, seen); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	return root, nil
}

// parseSvyazcomConfigLines fills node from scanner until a closing '}' is
// consumed (nested block) or EOF (root file).
func parseSvyazcomConfigLines(scanner *bufio.Scanner, node *configNode, dir string, seen map[string]bool) error {
	for scanner.Scan() {
		line := scanner.Text()
		if idx := strings.IndexByte(line, '#'); idx >= 0 {
			line = line[:idx]
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if line == "}" {
			return nil
		}

		switch {
		case strings.HasPrefix(line, "include "):
			childPath := filepath.Join(dir, strings.TrimSpace(strings.TrimPrefix(line, "include ")))
			child, err := parseSvyazcomConfigFile(childPath, seen)
			if err != nil {
				return err
			}
			mergeConfigNode(node, child)

		case strings.HasSuffix(line, "{"):
			name := strings.TrimSpace(strings.TrimSuffix(line, "{"))
			child := newConfigNode()
			if err := parseSvyazcomConfigLines(scanner, child, dir, seen); err != nil {
				return err
			}
			if existing, ok := node.blocks[name]; ok {
				mergeConfigNode(existing, child)
			} else {
				node.blocks[name] = child
			}

		default:
			key, value, ok := strings.Cut(line, "=")
			if !ok {
				continue
			}
			node.values[strings.TrimSpace(key)] = strings.Trim(strings.TrimSpace(value), `"'`)
		}
	}
	return nil
}

func mergeConfigNode(dst, src *configNode) {
	for k, v := range src.values {
		dst.values[k] = v
	}
	for k, v := range src.blocks {
		if existing, ok := dst.blocks[k]; ok {
			mergeConfigNode(existing, v)
		} else {
			dst.blocks[k] = v
		}
	}
}
