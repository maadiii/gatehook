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
	tbl := buildTable(services...)
	cli := getHttpClient(opt.MaxConnWaitTime)

	makeServer(tbl, cli, opt).Spin()
}

type Service struct {
	name   string
	target string
	routes []*Route
}

func NewService(name, target string, routes ...*Route) *Service {
	s := &Service{
		name:   name,
		target: target,
		routes: routes,
	}

	return s
}

type Route struct {
	method        string
	path          string
	preRequests   []app.HandlerFunc
	postResponses []app.HandlerFunc
}

func NewRoute(method, path string) *Route {
	return &Route{
		method:        method,
		path:          path,
		preRequests:   make([]app.HandlerFunc, 0),
		postResponses: make([]app.HandlerFunc, 0),
	}
}

func (r *Route) WithHook(stage stage, hook app.HandlerFunc) *Route {
	switch stage {
	case PreRequestStage:
		r.preRequests = append(r.preRequests, hook)
	case PostResponseStage:
		r.postResponses = append(r.postResponses, hook)
	default:
		panic("stage not supported")
	}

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
}

func buildTable(services ...*Service) *table {
	table := &table{exact: make(map[string]*resolvedRoute)}

	for _, service := range services {
		for _, route := range service.routes {
			resolved := &resolvedRoute{
				serviceName:       service.name,
				target:            service.target,
				preRequestHooks:   route.preRequests,
				postResponseHooks: route.postResponses,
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
