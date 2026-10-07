// nolint
package main

import (
	"context"
	"fmt"
	"time"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/maadiii/gatehook"
)

func main() {
	opt := &gatehook.Opt{
		Port:    8001,
		DevMode: true,

		MaxConnWaitTime: 2 * time.Second,
		MaxReadTimeout:  10 * time.Second,
		MaxWriteTimeout: 10 * time.Second,
		MaxIdleTimeout:  60 * time.Second,

		MaxRequestBodyBytes: 10 << 20,
		MaxHeaderBytes:      1 << 20,
		MaxKeepBodyBytes:    4 << 20,
	}

	gatehook.Run(opt, users())
}

func users() *gatehook.Service {
	return gatehook.
		NewService(
			"users", "http://localhost:3000",
			gatehook.
				NewRoute("POST", "/api/v1/auth").
				WithHook(gatehook.PreRequestStage, func(c context.Context, ctx *app.RequestContext) {
					fmt.Println("POST Pre Requset Hook")
				}).
				WithHook(gatehook.PostResponseStage, func(c context.Context, ctx *app.RequestContext) {
					fmt.Println("POST Post Response Hook")
				}),
			gatehook.
				NewRoute("GET", "/api/v1/auth").
				WithHook(gatehook.PreRequestStage, func(c context.Context, ctx *app.RequestContext) {
					fmt.Println("GET Pre Request Hook")
				}).
				WithHook(gatehook.PostResponseStage, func(c context.Context, ctx *app.RequestContext) {
					fmt.Println("GET Post Response Hook")
				}),
		)
}
