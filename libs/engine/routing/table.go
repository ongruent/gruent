package routing

import (
	"cmp"
	"errors"
	"slices"
	"strings"
	"sync"
)

var (
	// ErrNoRoute means that no published channel serves the path.
	ErrNoRoute = errors.New("no route")
	// ErrMethodNotAllowed means that a channel serves the path, but not with the request's method.
	ErrMethodNotAllowed = errors.New("method not allowed")
)

// Route is a binding of a deployment, with the context needed to invoke it.
type Route[B any] struct {
	Metadata     Metadata
	DeploymentID string
	Environment  string
	PlanVersion  string
	Concurrency  Concurrency
	Binding      B
}

// HTTPRoute, TimerRoute and SubscriptionRoute are the routes of each source type.
type (
	HTTPRoute         = Route[HTTPBinding]
	TimerRoute        = Route[TimerBinding]
	SubscriptionRoute = Route[MessageQueueBinding]
)

// Table is a source service's in-memory routing table. It is safe for concurrent use: triggers read it
// while a Reconciler updates it.
type Table struct {
	mu sync.RWMutex
	// deployments maps the storage key of a route entry to the routed deployment.
	deployments map[string]tableDeployment
	// http maps a path to its routes by method.
	http map[string]map[string]HTTPRoute
}

type tableDeployment struct {
	entry    Entry
	artifact Artifact
}

// NewTable returns an empty routing table.
func NewTable() *Table {
	return &Table{deployments: map[string]tableDeployment{}, http: map[string]map[string]HTTPRoute{}}
}

// Version returns the routing artifact version applied for the entry at a storage key (Target.EntryKey), or
// "" if the deployment is not routed.
func (t *Table) Version(entryKey string) string {
	return t.entry(entryKey).Routing.Version
}

func (t *Table) entry(key string) Entry {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.deployments[key].entry
}

// EntryKeys returns the storage keys of the routed deployments' entries, sorted.
func (t *Table) EntryKeys() []string {
	t.mu.RLock()
	defer t.mu.RUnlock()
	keys := make([]string, 0, len(t.deployments))
	for key := range t.deployments {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

// apply replaces a deployment's routes with the bindings of a verified routing artifact. Under the replace
// publish strategy, a deployment only ever routes to one plan version.
func (t *Table) apply(entry Entry, artifact Artifact) {
	t.mu.Lock()
	defer t.mu.Unlock()
	key := entry.Target().EntryKey()
	t.removeLocked(key)
	t.deployments[key] = tableDeployment{entry: entry, artifact: artifact}
	for _, binding := range artifact.Bindings.HTTP {
		methods := t.http[binding.Path]
		if methods == nil {
			methods = map[string]HTTPRoute{}
			t.http[binding.Path] = methods
		}
		methods[binding.Method] = route(entry, artifact, binding)
	}
}

// remove stops routing the deployment of an entry.
func (t *Table) remove(entryKey string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.removeLocked(entryKey)
}

func (t *Table) removeLocked(entryKey string) {
	deployment, ok := t.deployments[entryKey]
	if !ok {
		return
	}
	for _, binding := range deployment.artifact.Bindings.HTTP {
		delete(t.http[binding.Path], binding.Method)
		if len(t.http[binding.Path]) == 0 {
			delete(t.http, binding.Path)
		}
	}
	delete(t.deployments, entryKey)
}

// MatchHTTP returns the route for an HTTP request. It returns ErrNoRoute if no channel serves the path,
// and ErrMethodNotAllowed, with the allowed methods, if the path is served with other methods only.
func (t *Table) MatchHTTP(method, path string) (HTTPRoute, []string, error) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	methods, ok := t.http[strings.TrimSuffix(path, "/")]
	if !ok {
		return HTTPRoute{}, nil, ErrNoRoute
	}
	if route, ok := methods[method]; ok {
		return route, nil, nil
	}
	allowed := make([]string, 0, len(methods))
	for m := range methods {
		allowed = append(allowed, m)
	}
	slices.Sort(allowed)
	return HTTPRoute{}, allowed, ErrMethodNotAllowed
}

// Timers returns every timer route to schedule, sorted by channel and binding. Sandboxes don't follow their
// timers' schedules, so their timers are not included.
func (t *Table) Timers() []TimerRoute {
	t.mu.RLock()
	defer t.mu.RUnlock()
	var routes []TimerRoute
	for _, deployment := range t.sorted() {
		if deployment.entry.Environment == EnvironmentSandbox {
			continue
		}
		for _, binding := range deployment.artifact.Bindings.Timer {
			routes = append(routes, route(deployment.entry, deployment.artifact, binding))
		}
	}
	return routes
}

// Subscriptions returns every message queue route, sorted by channel and binding.
func (t *Table) Subscriptions() []SubscriptionRoute {
	t.mu.RLock()
	defer t.mu.RUnlock()
	var routes []SubscriptionRoute
	for _, deployment := range t.sorted() {
		for _, binding := range deployment.artifact.Bindings.MessageQueue {
			routes = append(routes, route(deployment.entry, deployment.artifact, binding))
		}
	}
	return routes
}

// sorted returns the deployments by channel, with a channel's production before its sandbox.
func (t *Table) sorted() []tableDeployment {
	deployments := make([]tableDeployment, 0, len(t.deployments))
	for _, deployment := range t.deployments {
		deployments = append(deployments, deployment)
	}
	slices.SortFunc(deployments, func(a, b tableDeployment) int {
		return cmp.Or(
			strings.Compare(a.artifact.Metadata.ChannelID, b.artifact.Metadata.ChannelID),
			strings.Compare(a.entry.Target().EntryKey(), b.entry.Target().EntryKey()),
		)
	})
	return deployments
}

func route[B any](entry Entry, artifact Artifact, binding B) Route[B] {
	environment := entry.Environment
	if environment == "" {
		environment = EnvironmentProduction
	}
	return Route[B]{
		Metadata:     artifact.Metadata,
		DeploymentID: entry.DeploymentID,
		Environment:  environment,
		PlanVersion:  artifact.PlanVersion,
		Concurrency:  artifact.Concurrency,
		Binding:      binding,
	}
}
