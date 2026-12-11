package main

import (
	"errors"
	"sort"
)

type QueryError struct {
	Code    string
	Message string
}

func (e *QueryError) Error() string      { return e.Code + ": " + e.Message }
func problem(code, message string) error { return &QueryError{code, message} }
func errorCode(err error) string {
	var e *QueryError
	if errors.As(err, &e) {
		return e.Code
	}
	return "internal_error"
}

type Principal struct {
	User, Tenant string
	Regions      []string
}

func (p Principal) valid() bool {
	if p.User == "" || p.Tenant == "" || len(p.Regions) == 0 || len(p.Regions) > 3 {
		return false
	}
	seen := map[string]bool{}
	for _, r := range p.Regions {
		if (r != "华东" && r != "华南" && r != "华北") || seen[r] {
			return false
		}
		seen[r] = true
	}
	return true
}
func (p Principal) regions(requested *string) ([]string, error) {
	if !p.valid() {
		return nil, problem("identity_config", "身份没有有效的查询范围")
	}
	if requested != nil {
		for _, r := range p.Regions {
			if r == *requested {
				return []string{r}, nil
			}
		}
		return nil, problem("forbidden", "该身份无权查询此地区")
	}
	copyOf := append([]string{}, p.Regions...)
	sort.Strings(copyOf)
	return copyOf, nil
}
