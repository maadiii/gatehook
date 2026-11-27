package gatehook

import (
	"fmt"
	"log"
	"time"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/client"
	"github.com/cloudwego/hertz/pkg/app/server"
)

func Run(opt *Opt, services ...*Service) {
	tbl := buildTable(opt, services...)
	cli := getHttpClient(opt.MaxConnWaitTime)

	makeServer(tbl, cli, opt).Spin()
}

type hooks struct {
	preRequests   []app.HandlerFunc
	postResponses []app.HandlerFunc
}

func (h *hooks) with(stage stage, hook app.HandlerFunc) {
	switch stage {
	case PreRequestStage:
		h.preRequests = append(h.preRequests, hook)
	case PostResponseStage:
		h.postResponses = append(h.postResponses, hook)
	default:
		panic("stage not supported")
	}
}

type Service struct {
	name   string
	target string
	routes []*Route
	hooks  hooks
}

func NewService(name, target string, routes ...*Route) *Service {
	s := &Service{
		name:   name,
		target: target,
		routes: routes,
	}

	return s
}

// WithHook registers a hook that runs for every route of the service.
func (s *Service) WithHook(stage stage, hook app.HandlerFunc) *Service {
	s.hooks.with(stage, hook)

	return s
}

type Route struct {
	method string
	path   string
	hooks  hooks
}

func NewRoute(method, path string) *Route {
	return &Route{
		method: method,
		path:   path,
	}
}

func (r *Route) WithHook(stage stage, hook app.HandlerFunc) *Route {
	r.hooks.with(stage, hook)

	return r
}

type Opt struct {
	Port                int
	DevMode             bool
	MaxConnWaitTime     time.Duration
	MaxReadTimeout      time.Duration
	MaxWriteTimeout     time.Duration
	MaxIdleTimeout      time.Duration
	MaxRequestBodyBytes int
	MaxHeaderBytes      int
	MaxKeepBodyBytes    int

	hooks hooks
}

// WithHook registers a GLOBAL hook that runs for every route of every service.
func (o *Opt) WithHook(stage stage, hook app.HandlerFunc) *Opt {
	o.hooks.with(stage, hook)

	return o
}

func buildTable(opt *Opt, services ...*Service) *table {
	table := &table{exact: make(map[string]*resolvedRoute)}

	for _, service := range services {
		for _, route := range service.routes {
			resolved := &resolvedRoute{
				serviceName: service.name,
				target:      service.target,
				preRequestHooks: mergeHooks(
					opt.hooks.preRequests,
					service.hooks.preRequests,
					route.hooks.preRequests,
				),
				postResponseHooks: mergeHooks(
					opt.hooks.postResponses,
					service.hooks.postResponses,
					route.hooks.postResponses,
				),
			}

			if prefix, isWildcard := wildcardPrefix(route.path); isWildcard {
				table.wildcard = append(table.wildcard, &wildcardEntry{
					method: route.method,
					prefix: prefix,
					route:  resolved,
				})
			} else {
				key := route.method + " " + route.path
				table.exact[key] = resolved
			}
		}
	}

	return table
}

func getHttpClient(maxConnWaitTime time.Duration) *client.Client {
	if maxConnWaitTime == 0 {
		maxConnWaitTime = time.Second * 10
	}

	client, err := client.NewClient(
		client.WithMaxConnWaitTimeout(maxConnWaitTime),
	)
	if err != nil {
		log.Fatalf("creating hertz client: %v", err)
	}

	return client
}

func mergeHooks(parts ...[]app.HandlerFunc) []app.HandlerFunc {
	total := 0
	for _, part := range parts {
		total += len(part)
	}

	if total == 0 {
		return nil
	}

	merged := make([]app.HandlerFunc, 0, total)
	for _, part := range parts {
		merged = append(merged, part...)
	}

	return merged
}

func wildcardPrefix(path string) (string, bool) {
	if len(path) > 0 && path[len(path)-1] == '*' {
		return path[:len(path)-1], true
	}

	return "", false
}

func makeServer(tbl *table, cli *client.Client, opt *Opt) *server.Hertz {
	gw := newGateway(tbl, cli, opt)

	s := server.New(
		server.WithHostPorts(fmt.Sprintf(":%d", opt.Port)),
		server.WithMaxRequestBodySize(opt.MaxRequestBodyBytes),
		server.WithMaxKeepBodySize(opt.MaxKeepBodyBytes),
		server.WithMaxHeaderBytes(opt.MaxHeaderBytes),
		server.WithReadTimeout(opt.MaxReadTimeout),
		server.WithWriteTimeout(opt.MaxWriteTimeout),
		server.WithIdleTimeout(opt.MaxIdleTimeout),
	)

	// set error handler
	s.Any("/*path", gw.Forward)

	return s
}

type stage string

const (
	PreRequestStage   stage = "preRequest"
	PostResponseStage stage = "PostResponse"
)
