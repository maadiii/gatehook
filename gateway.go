package gatehook

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"runtime/debug"
	"sync"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/client"
	herrors "github.com/cloudwego/hertz/pkg/common/errors"
	"github.com/hertz-contrib/reverseproxy"
)

type (
	gateway struct {
		tbl *table
		cli *client.Client

		proxyMu sync.RWMutex
		proxies map[string]app.HandlerFunc

		opt *Opt
	}
)

func newGateway(tbl *table, cli *client.Client, opt *Opt) *gateway {
	return &gateway{
		tbl:     tbl,
		cli:     cli,
		proxyMu: sync.RWMutex{},
		proxies: map[string]app.HandlerFunc{},
		opt:     opt,
	}
}

func (g *gateway) Forward(c context.Context, rc *app.RequestContext) {
	defer func() {
		if r := recover(); r != nil {
			_ = rc.AbortWithError(http.StatusInternalServerError, fmt.Errorf("%v\n%s", r, debug.Stack()))
		}
	}()

	route, ok := g.tbl.resolve(string(rc.Method()), string(rc.Path()))
	if !ok {
		rc.AbortWithStatus(http.StatusNotFound)

		return
	}

	proxy, err := g.getOrCreateProxy(route.target)
	if err != nil {
		rc.AbortWithStatus(http.StatusInternalServerError)

		return
	}

	forward(route, proxy, c, rc)
}

func (g *gateway) getOrCreateProxy(target string) (app.HandlerFunc, error) {
	g.proxyMu.RLock()
	p, ok := g.proxies[target]
	g.proxyMu.RUnlock()
	if ok {
		return p, nil
	}

	g.proxyMu.Lock()
	defer g.proxyMu.Unlock()

	if p, ok := g.proxies[target]; ok {
		return p, nil
	}

	p, err := g.newProxyFunc(target, g.cli)
	if err != nil {
		return nil, err
	}

	g.proxies[target] = p

	return p, nil
}

func (g *gateway) newProxyFunc(target string, cli *client.Client) (app.HandlerFunc, error) {
	rp, err := reverseproxy.NewSingleHostReverseProxy(target)
	if err != nil {
		return nil, fmt.Errorf("creating reverse proxy for target %q: %v", target, err)
	}
	rp.SetClient(cli)

	rp.SetClientBehavior(reverseproxy.ClientDoTimeout(g.opt.MaxConnWaitTime))
	rp.SetErrorHandler(func(rc *app.RequestContext, err error) {
		var netErr net.Error

		switch {
		case errors.Is(err, herrors.ErrTimeout):
			fallthrough
		case errors.Is(err, context.DeadlineExceeded):
			fallthrough
		case errors.As(err, &netErr) && netErr.Timeout():
			_ = rc.AbortWithError(http.StatusGatewayTimeout, err)
		case errors.Is(err, context.Canceled):
			_ = rc.AbortWithError(499, err) //nolint:mnd
		case errors.Is(err, herrors.ErrNoFreeConns):
			fallthrough
		case errors.Is(err, herrors.ErrConnectionClosed):
			_ = rc.AbortWithError(http.StatusServiceUnavailable, err)
		default:
			_ = rc.AbortWithError(http.StatusBadGateway, err)
		}
	})

	return rp.ServeHTTP, nil
}

func forward(route *resolvedRoute, proxyFn app.HandlerFunc, c context.Context, rc *app.RequestContext) {
	runStage(c, rc, route.preRequestHooks)
	if rc.IsAborted() {
		return
	}

	proxyFn(c, rc)
	if rc.IsAborted() {
		return
	}

	runStage(c, rc, route.postResponseHooks)
}

func runStage(c context.Context, rc *app.RequestContext, hooks []app.HandlerFunc) {
	for _, hook := range hooks {
		if rc.IsAborted() {
			break
		}

		hook(c, rc)
	}
}
