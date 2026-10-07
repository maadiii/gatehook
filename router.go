package gatehook

import (
	"strings"

	"github.com/cloudwego/hertz/pkg/app"
)

type table struct {
	exact    map[string]*resolvedRoute
	wildcard []*wildcardEntry
}

func (t *table) resolve(method, path string) (*resolvedRoute, bool) {
	if resolved, ok := t.exact[method+" "+path]; ok {
		return resolved, true
	}

	var best *wildcardEntry
	for i := range t.wildcard {
		entry := t.wildcard[i]
		if entry.method != method {
			continue
		}

		if !strings.HasPrefix(path, entry.prefix) {
			continue
		}

		if best == nil || len(entry.prefix) > len(best.prefix) {
			best = entry
		}
	}

	if best != nil {
		return best.route, true
	}

	return nil, false
}

type resolvedRoute struct {
	serviceName       string
	target            string
	preRequestHooks   []app.HandlerFunc
	postResponseHooks []app.HandlerFunc
}

type wildcardEntry struct {
	method string
	prefix string
	route  *resolvedRoute
}
