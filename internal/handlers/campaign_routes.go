package handlers

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

// WriteRule says which campaigns a write route accepts.
type WriteRule uint8

const (
	// LegacyRulesWrite refuses the write unless the campaign uses legacy rules.
	// It is the zero value, so a request with no declared rule gets it.
	LegacyRulesWrite WriteRule = iota
	// AnyRulesWrite admits the write for every rules version. The handler or the
	// engine behind it must enforce its own rules.
	AnyRulesWrite
)

func (r WriteRule) String() string {
	if r == AnyRulesWrite {
		return "any rules"
	}
	return "legacy rules only"
}

type routeKey struct{ method, pattern string }

// CampaignRoutes registers the routes of one /campaigns/{id} subtree behind the
// ownership check. Every write is registered together with its WriteRule. A
// route added straight to the chi router has none, so it is legacy rules only.
type CampaignRoutes struct {
	root   chi.Router // the subtree; matches a request to its declared pattern
	router chi.Router // where the next route is registered
	prefix string     // pattern of router relative to root
	rules  map[routeKey]WriteRule
}

// CampaignRoutes puts the ownership check on r, which must be the router for one
// /campaigns/{id} subtree with no routes yet. Mount it after authentication.
// Engine calls from the local TUI do not pass through this HTTP boundary.
func (h *CampaignHandlers) CampaignRoutes(r chi.Router) *CampaignRoutes {
	routes := &CampaignRoutes{root: r, router: r, rules: map[routeKey]WriteRule{}}
	r.Use(h.requireOwnership(routes))
	return routes
}

// Get registers a read. Reads are open to every rules version, including the
// WebSocket upgrade.
func (c *CampaignRoutes) Get(pattern string, handler http.HandlerFunc) {
	c.router.Get(pattern, handler)
}

// Post registers a POST route with its write rule.
func (c *CampaignRoutes) Post(pattern string, rule WriteRule, handler http.HandlerFunc) {
	c.write(http.MethodPost, pattern, rule, handler)
}

// Put registers a PUT route with its write rule.
func (c *CampaignRoutes) Put(pattern string, rule WriteRule, handler http.HandlerFunc) {
	c.write(http.MethodPut, pattern, rule, handler)
}

// Delete registers a DELETE route with its write rule.
func (c *CampaignRoutes) Delete(pattern string, rule WriteRule, handler http.HandlerFunc) {
	c.write(http.MethodDelete, pattern, rule, handler)
}

func (c *CampaignRoutes) write(method, pattern string, rule WriteRule, handler http.HandlerFunc) {
	c.rules[routeKey{method, c.prefix + pattern}] = rule
	c.router.Method(method, pattern, handler)
}

// With adds middleware to the routes registered through the result.
func (c *CampaignRoutes) With(middlewares ...func(http.Handler) http.Handler) *CampaignRoutes {
	next := *c
	next.router = c.router.With(middlewares...)
	return &next
}

// Route registers a nested group under pattern.
func (c *CampaignRoutes) Route(pattern string, fn func(*CampaignRoutes)) {
	c.router.Route(pattern, func(r chi.Router) {
		next := *c
		next.router, next.prefix = r, c.prefix+pattern
		fn(&next)
	})
}

// DeclaredRule reports the rule declared for a write route. pattern is relative
// to the subtree, such as "/journal/chapters".
func (c *CampaignRoutes) DeclaredRule(method, pattern string) (WriteRule, bool) {
	rule, ok := c.rules[routeKey{method, pattern}]
	return rule, ok
}

// requestRule returns the rule of the route chi will run for r. It matches with
// chi's own tree and the same path and method, so the text of a path parameter
// cannot select another route's rule.
func (c *CampaignRoutes) requestRule(r *http.Request) WriteRule {
	method, path := r.Method, ""
	if rctx := chi.RouteContext(r.Context()); rctx != nil {
		path = rctx.RoutePath
		if rctx.RouteMethod != "" {
			method = rctx.RouteMethod
		}
	}
	if path == "" {
		if path = r.URL.RawPath; path == "" {
			path = r.URL.Path
		}
	}
	rule, _ := c.DeclaredRule(method, c.root.Find(chi.NewRouteContext(), method, path))
	return rule
}
