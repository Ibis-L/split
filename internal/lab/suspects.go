package lab

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"split/internal/diverge"
)

// realPath turns a normalized path back into one inside a container.
func realPath(p, work, home string) (string, bool) {
	p = strings.Replace(p, "$WORK", work, 1)
	p = strings.Replace(p, "$HOME", home, 1)
	if strings.Contains(p, "$") || !strings.HasPrefix(p, "/") {
		return "", false
	}
	for _, virtual := range []string{"/proc/", "/sys/", "/dev/"} {
		if strings.HasPrefix(p, virtual) {
			return "", false
		}
	}
	return p, true
}

func envOf(ctx context.Context, image string) (map[string]string, error) {
	out, err := docker(ctx, nil, "image", "inspect", "-f", "{{json .Config.Env}}", image)
	if err != nil {
		return nil, err
	}
	var list []string
	if err := json.Unmarshal(out, &list); err != nil {
		return nil, err
	}
	m := map[string]string{}
	for _, kv := range list {
		k, v, _ := strings.Cut(kv, "=")
		m[k] = v
	}
	return m, nil
}

// envChanges lists the variables that differ between two images.
func envChanges(good, bad map[string]string) []Change {
	var out []Change
	for k, v := range good {
		if old, ok := bad[k]; !ok || old != v {
			out = append(out, Change{Kind: "setenv", Name: k, Value: v})
		}
	}
	for k := range bad {
		if _, ok := good[k]; !ok {
			out = append(out, Change{Kind: "unsetenv", Name: k})
		}
	}
	slices.SortFunc(out, func(a, b Change) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// Suspects turns everything we know into changes worth testing, in the
// order to try them. used holds paths the bad run opened successfully.
func Suspects(ctx context.Context, good, bad, work, home string, ranked []diverge.Candidate, used []string) ([]Change, error) {
	goodEnv, err := envOf(ctx, good)
	if err != nil {
		return nil, err
	}
	badEnv, err := envOf(ctx, bad)
	if err != nil {
		return nil, err
	}
	g, removeG, err := create(ctx, good, "true")
	if err != nil {
		return nil, err
	}
	defer removeG()
	b, removeB, err := create(ctx, bad, "true")
	if err != nil {
		return nil, err
	}
	defer removeB()
	var first, last []Change
	seen := map[string]bool{}
	// differs reports whether the file at p is not the same in both.
	differs := func(p string) bool {
		x, ok := hashPath(ctx, g, p)
		y, had := hashPath(ctx, b, p)
		return ok && (!had || x != y)
	}
	add := func(list *[]Change, c Change) {
		if !seen[c.Path] {
			seen[c.Path] = true
			*list = append(*list, c)
		}
	}
	for _, c := range ranked {
		p, ok := realPath(c.Path, work, home)
		switch {
		case !ok || c.Op == "chdir" || c.Op == "connect":
		case c.Good == "ok" && c.Bad != "ok" && c.Tier <= 2:
			if _, err := docker(ctx, nil, "cp", g+":"+p, "-"); err == nil {
				add(&first, Change{Kind: "copy", Path: p})
			}
		case c.Good != "" && c.Good != "ok" && c.Bad == "ok":
			add(&last, Change{Kind: "delete", Path: p})
		}
	}
	for _, u := range used {
		if p, ok := realPath(u, work, home); ok && !seen[p] && differs(p) {
			add(&first, Change{Kind: "copy", Path: p})
		}
	}
	out := append(envChanges(goodEnv, badEnv), first...)
	return append(out, last...), nil
}
