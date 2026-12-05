package config

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
)

// Slugify converts a service name like "Auth Backend & UI" to "auth-backend-ui".
func Slugify(s string) string {
	var b strings.Builder
	lastDash := true // trim leading dashes
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			lastDash = false
		} else if !lastDash {
			b.WriteByte('-')
			lastDash = true
		}
	}
	return strings.TrimRight(b.String(), "-")
}

// ServiceIdentifier returns a shell-friendly identifier for svc (its ID if set,
// otherwise its slugified Name).
func ServiceIdentifier(svc Service) string {
	if svc.ID != "" {
		return svc.ID
	}
	if slug := Slugify(svc.Name); slug != "" {
		return slug
	}
	if svc.Port > 0 {
		return strconv.Itoa(svc.Port)
	}
	return svc.Name
}

// expandServiceSelectors splits comma-separated selectors and trims whitespace.
func expandServiceSelectors(selectors []string) ([]string, error) {
	var out []string
	for _, raw := range selectors {
		for _, part := range strings.Split(raw, ",") {
			trimmed := strings.TrimSpace(part)
			if trimmed != "" {
				out = append(out, trimmed)
			}
		}
	}
	if len(selectors) > 0 && len(out) == 0 {
		return nil, fmt.Errorf("empty service selector provided")
	}
	return out, nil
}

func serviceRelDir(wsDir, svcDir string) string {
	if svcDir == "" {
		return ""
	}
	cleanSvc := filepath.Clean(svcDir)
	if wsDir == "" {
		return filepath.ToSlash(cleanSvc)
	}
	cleanWs := filepath.Clean(wsDir)
	if cleanSvc == cleanWs {
		return ""
	}
	rel, err := filepath.Rel(cleanWs, cleanSvc)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return ""
	}
	return filepath.ToSlash(rel)
}

func matchServiceExact(ws *Workspace, svc Service, queryLower string) bool {
	if svc.ID != "" && strings.ToLower(svc.ID) == queryLower {
		return true
	}
	if strings.ToLower(svc.Name) == queryLower {
		return true
	}
	if slug := Slugify(svc.Name); slug != "" && slug == queryLower {
		return true
	}
	if svc.Port > 0 {
		portStr := strconv.Itoa(svc.Port)
		if queryLower == portStr || queryLower == ":"+portStr {
			return true
		}
	}
	if rel := serviceRelDir(ws.Directory, svc.Directory); rel != "" {
		if strings.ToLower(rel) == queryLower || strings.ToLower(filepath.Base(rel)) == queryLower {
			return true
		}
	} else if svc.Directory != "" && filepath.Clean(svc.Directory) != filepath.Clean(ws.Directory) {
		if strings.ToLower(filepath.Base(svc.Directory)) == queryLower {
			return true
		}
	}
	return false
}

func matchServicePartial(ws *Workspace, svc Service, queryLower, querySlug string) bool {
	if svc.ID != "" && strings.Contains(strings.ToLower(svc.ID), queryLower) {
		return true
	}
	if strings.Contains(strings.ToLower(svc.Name), queryLower) {
		return true
	}
	if querySlug != "" {
		if slug := Slugify(svc.Name); slug != "" && strings.Contains(slug, querySlug) {
			return true
		}
	}
	if rel := serviceRelDir(ws.Directory, svc.Directory); rel != "" {
		if strings.Contains(strings.ToLower(rel), queryLower) {
			return true
		}
	} else if svc.Directory != "" && filepath.Clean(svc.Directory) != filepath.Clean(ws.Directory) {
		if strings.Contains(strings.ToLower(filepath.Base(svc.Directory)), queryLower) {
			return true
		}
	}
	return false
}

func formatAvailableServices(ws *Workspace) string {
	if len(ws.Services) == 0 {
		return "  (no services configured)"
	}
	var lines []string
	for _, svc := range ws.Services {
		meta := ""
		if svc.Port > 0 {
			meta = fmt.Sprintf(" (:%d)", svc.Port)
		}
		if svc.ID != "" {
			meta += fmt.Sprintf(" [id: %s]", svc.ID)
		} else if rel := serviceRelDir(ws.Directory, svc.Directory); rel != "" {
			meta += fmt.Sprintf(" [%s]", rel)
		}
		lines = append(lines, fmt.Sprintf("  • %s%s", svc.Name, meta))
	}
	return strings.Join(lines, "\n")
}

// FilterServices returns a shallow copy of ws containing only the services matching selectors.
// When selectors is empty, ws is returned unchanged. Matching preserves original YAML service order
// and deduplicates repeated matches.
func FilterServices(ws *Workspace, selectors []string) (*Workspace, error) {
	if ws == nil {
		return nil, fmt.Errorf("workspace is nil")
	}
	if len(selectors) == 0 {
		return ws, nil
	}

	tokens, err := expandServiceSelectors(selectors)
	if err != nil {
		return nil, err
	}

	selected := make([]bool, len(ws.Services))
	for _, tok := range tokens {
		queryLower := strings.ToLower(tok)
		querySlug := Slugify(tok)

		var matched []int
		for i, svc := range ws.Services {
			if matchServiceExact(ws, svc, queryLower) {
				matched = append(matched, i)
			}
		}

		if len(matched) == 0 {
			for i, svc := range ws.Services {
				if matchServicePartial(ws, svc, queryLower, querySlug) {
					matched = append(matched, i)
				}
			}
		}

		if len(matched) == 0 {
			return nil, fmt.Errorf("no service matching %q in workspace %q\nAvailable services:\n%s",
				tok, ws.Key, formatAvailableServices(ws))
		}

		for _, idx := range matched {
			selected[idx] = true
		}
	}

	filtered := *ws
	if filtered.TotalServices == 0 {
		filtered.TotalServices = len(ws.Services)
	}
	filtered.Services = make([]Service, 0, len(ws.Services))
	for i, svc := range ws.Services {
		if selected[i] {
			filtered.Services = append(filtered.Services, svc)
		}
	}

	return &filtered, nil
}
