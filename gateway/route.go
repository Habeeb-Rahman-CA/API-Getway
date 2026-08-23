package gateway

import (
	"net/http"
	"strings"

	"api-gateway/config"
)

type Router struct {
	routes []config.RouteConfig
}

func NewRouter(routes []config.RouteConfig) *Router {
	return &Router{routes: routes}
}

func (r *Router) Match(req *http.Request) (*config.RouteConfig, bool) {
	path := req.URL.Path

	for _, route := range r.routes {
		if strings.HasPrefix(path, route.PathPrefix) {
			// If allowed methods specified, check if method matches
			if len(route.AllowedMethods) > 0 {
				methodAllowed := false
				for _, m := range route.AllowedMethods {
					if strings.EqualFold(m, req.Method) {
						methodAllowed = true
						break
					}
				}
				if !methodAllowed {
					continue
				}
			}
			return &route, true
		}
	}
	return nil, false
}
