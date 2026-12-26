package toolchain

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"gleam-ide/internal/gleam"
)

// GleamConfig represents parsed project configuration from gleam.toml.
type GleamConfig struct {
	Name                   string            `json:"name"`
	Version                string            `json:"version"`
	Description            string            `json:"description"`
	Target                 gleam.TargetMode  `json:"target"`
	JSRuntime              string            `json:"jsRuntime"`              // "nodejs", "deno", "bun"
	TypeScriptDeclarations bool              `json:"typescriptDeclarations"` // [javascript] typescript_declarations
	Dependencies           map[string]string `json:"dependencies"`
	DevDependencies        map[string]string `json:"devDependencies"`
}

var kvRegex = regexp.MustCompile(`^([A-Za-z0-9_-]+)\s*=\s*(.+)$`)

// ParseGleamToml parses gleam.toml contents into GleamConfig.
func ParseGleamToml(raw string) GleamConfig {
	cfg := GleamConfig{
		Name:                   "gleam_app",
		Version:                "0.1.0",
		Target:                 gleam.TargetBeam,
		JSRuntime:              "nodejs",
		TypeScriptDeclarations: true,
		Dependencies:           map[string]string{},
		DevDependencies:        map[string]string{},
	}

	section := ""
	for _, line := range strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
			section = strings.ToLower(strings.TrimSpace(trimmed[1 : len(trimmed)-1]))
			continue
		}
		m := kvRegex.FindStringSubmatch(trimmed)
		if len(m) != 3 {
			continue
		}
		key := m[1]
		val := stripTomlCommentAndQuotes(m[2])

		switch section {
		case "":
			switch key {
			case "name":
				cfg.Name = val
			case "version":
				cfg.Version = val
			case "description":
				cfg.Description = val
			case "target":
				cfg.Target = gleam.NormalizeTarget(val)
			}
		case "javascript":
			switch key {
			case "runtime":
				cfg.JSRuntime = val
			case "typescript_declarations":
				cfg.TypeScriptDeclarations = (val == "true")
			}
		case "dependencies":
			cfg.Dependencies[key] = val
		case "dev-dependencies", "dev_dependencies":
			cfg.DevDependencies[key] = val
		}
	}
	return cfg
}

func stripTomlCommentAndQuotes(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, `"`) {
		end := strings.Index(s[1:], `"`)
		if end >= 0 {
			return s[1 : end+1]
		}
	}
	if idx := strings.Index(s, "#"); idx >= 0 {
		s = strings.TrimSpace(s[:idx])
	}
	return strings.Trim(s, `"'`)
}

// UpdateGleamTomlTarget updates `target = "..."` and `[javascript]` settings in gleam.toml
// while preserving comments and custom sections.
func UpdateGleamTomlTarget(raw string, target gleam.TargetMode, jsRuntime string, tsDecls bool) string {
	target = gleam.NormalizeTarget(string(target))
	if jsRuntime == "" {
		jsRuntime = "nodejs"
	}
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	section := ""
	updatedTarget := false
	hasJSSection := false
	updatedRuntime := false
	updatedTS := false

	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
			section = strings.ToLower(strings.TrimSpace(trimmed[1 : len(trimmed)-1]))
			if section == "javascript" {
				hasJSSection = true
			}
			continue
		}
		m := kvRegex.FindStringSubmatch(trimmed)
		if len(m) != 3 {
			continue
		}
		key := m[1]
		if section == "" && key == "target" {
			lines[i] = fmt.Sprintf(`target = %q`, string(target))
			updatedTarget = true
		} else if section == "javascript" && key == "runtime" {
			lines[i] = fmt.Sprintf(`runtime = %q`, jsRuntime)
			updatedRuntime = true
		} else if section == "javascript" && key == "typescript_declarations" {
			lines[i] = fmt.Sprintf(`typescript_declarations = %v`, tsDecls)
			updatedTS = true
		}
	}

	if !updatedTarget {
		// Insert target right after version or name at top level
		inserted := false
		for i, line := range lines {
			t := strings.TrimSpace(line)
			if strings.HasPrefix(t, "version") || strings.HasPrefix(t, "name") {
				rest := append([]string{fmt.Sprintf(`target = %q`, string(target))}, lines[i+1:]...)
				lines = append(lines[:i+1], rest...)
				inserted = true
				break
			}
		}
		if !inserted {
			lines = append([]string{fmt.Sprintf(`target = %q`, string(target))}, lines...)
		}
	}

	if !hasJSSection {
		lines = append(lines,
			"",
			"[javascript]",
			fmt.Sprintf("typescript_declarations = %v", tsDecls),
			fmt.Sprintf("runtime = %q", jsRuntime),
		)
	} else if !updatedRuntime || !updatedTS {
		for i, line := range lines {
			if strings.ToLower(strings.TrimSpace(line)) == "[javascript]" {
				var extra []string
				if !updatedTS {
					extra = append(extra, fmt.Sprintf("typescript_declarations = %v", tsDecls))
				}
				if !updatedRuntime {
					extra = append(extra, fmt.Sprintf("runtime = %q", jsRuntime))
				}
				rest := append(extra, lines[i+1:]...)
				lines = append(lines[:i+1], rest...)
				break
			}
		}
	}

	return strings.TrimSpace(strings.Join(lines, "\n")) + "\n"
}

// UpsertDependency adds or removes a package in [dependencies] or [dev-dependencies] in gleam.toml.
func UpsertDependency(raw, pkgName, constraint string, isDev, remove bool) string {
	cfg := ParseGleamToml(raw)
	if remove {
		delete(cfg.Dependencies, pkgName)
		delete(cfg.DevDependencies, pkgName)
	} else if isDev {
		cfg.DevDependencies[pkgName] = constraint
	} else {
		cfg.Dependencies[pkgName] = constraint
	}
	return RenderGleamToml(cfg)
}

// RenderGleamToml generates a clean, canonical gleam.toml from GleamConfig.
func RenderGleamToml(cfg GleamConfig) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("name = %q\n", cfg.Name))
	sb.WriteString(fmt.Sprintf("version = %q\n", cfg.Version))
	if cfg.Description != "" {
		sb.WriteString(fmt.Sprintf("description = %q\n", cfg.Description))
	}
	sb.WriteString(fmt.Sprintf("target = %q\n\n", string(cfg.Target)))

	sb.WriteString("[javascript]\n")
	sb.WriteString(fmt.Sprintf("typescript_declarations = %v\n", cfg.TypeScriptDeclarations))
	rt := cfg.JSRuntime
	if rt == "" {
		rt = "nodejs"
	}
	sb.WriteString(fmt.Sprintf("runtime = %q\n\n", rt))

	sb.WriteString("[dependencies]\n")
	writeSortedDeps(&sb, cfg.Dependencies)
	sb.WriteString("\n[dev-dependencies]\n")
	writeSortedDeps(&sb, cfg.DevDependencies)
	return sb.String()
}

func writeSortedDeps(sb *strings.Builder, deps map[string]string) {
	var keys []string
	for k := range deps {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		sb.WriteString(fmt.Sprintf("%s = %q\n", k, deps[k]))
	}
}
