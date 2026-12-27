package esi

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

const idPattern = "{id}"

type Route struct {
	raw     string
	pattern string
}

func (r Route) String() string {
	return r.raw
}

func (r Route) Pattern() string {
	if r.pattern == "" {
		return r.raw
	}

	return r.pattern
}

type Arg struct {
	value string
}

func ID(id int) Arg {
	return Arg{value: strconv.Itoa(id)}
}

func Param(value string) Arg {
	return Arg{value: value}
}

func Path(elem ...any) Route {
	if r, ok := staticRoute(elem); ok {
		return r
	}
	raw := make([]string, len(elem))
	pat := make([]string, len(elem))
	for i, e := range elem {
		seg := segmentOf(e)
		raw[i], pat[i] = seg.raw, seg.pattern
	}

	return Route{raw: "/" + strings.Join(raw, "/"), pattern: "/" + strings.Join(pat, "/")}
}

func staticRoute(elem []any) (Route, bool) {
	if len(elem) != 1 {
		return Route{}, false
	}
	s, ok := elem[0].(string)
	if !ok || !strings.HasPrefix(s, "/") {
		return Route{}, false
	}

	return Route{raw: s, pattern: s}, true
}

type segment struct {
	raw     string
	pattern string
}

func segmentOf(e any) segment {
	switch x := e.(type) {
	case Arg:
		return segment{raw: url.PathEscape(x.value), pattern: idPattern}
	case string:
		esc := url.PathEscape(x)

		return segment{raw: esc, pattern: esc}
	default:
		return segment{raw: url.PathEscape(fmt.Sprint(e)), pattern: idPattern}
	}
}
