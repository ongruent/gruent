package routing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/ongruent/gruent/libs/engine/signing"
)

// ErrObjectNotFound is returned by a Reader when an object does not exist.
var ErrObjectNotFound = errors.New("object not found")

// Reader reads the routing table and routing artifacts from file storage.
type Reader interface {
	// List returns the keys of the objects under a prefix.
	List(ctx context.Context, prefix string) ([]string, error)
	// Get returns an object, or an error wrapping ErrObjectNotFound.
	Get(ctx context.Context, key string) ([]byte, error)
}

// Changes summarizes a reconciliation. Deployments are identified by the storage key of their route entry
// (Target.EntryKey).
type Changes struct {
	// Applied lists the deployments whose routes were added or replaced.
	Applied []string
	// Removed lists the deployments that are no longer routed.
	Removed []string
	// Failed lists the deployments whose entry or routing artifact could not be loaded or verified. Their
	// previous routes, if any, are kept until a later reconciliation succeeds.
	Failed map[string]error
}

// Reconciler converges a Table on the routing table in file storage.
type Reconciler struct {
	Reader  Reader
	Keyring signing.Keyring
	Table   *Table
}

// Reconcile lists the routing table, applies entries that changed, and removes deployments whose
// entry was deleted. Only verified entries and artifacts are applied. A deployment that fails
// verification keeps its previous routes (or stays unrouted), so a partially written or tampered entry
// never changes routing. The error is only set when the table could not be listed.
func (r *Reconciler) Reconcile(ctx context.Context) (Changes, error) {
	changes := Changes{Failed: map[string]error{}}
	var keys []string
	for _, prefix := range []string{EntryPrefix, SandboxEntryPrefix} {
		listed, err := r.Reader.List(ctx, prefix)
		if err != nil {
			return changes, fmt.Errorf("list routing table: %w", err)
		}
		keys = append(keys, listed...)
	}

	listed := map[string]bool{}
	for _, key := range keys {
		if !isEntryKey(key) {
			continue // signatures and unrelated objects
		}
		listed[key] = true

		entry, err := r.entry(ctx, key)
		if err != nil {
			changes.Failed[key] = err
			continue
		}
		if r.Table.entry(key) == entry {
			continue
		}
		artifact, err := r.artifact(ctx, entry)
		if err != nil {
			changes.Failed[key] = err
			continue
		}
		r.Table.apply(entry, artifact)
		changes.Applied = append(changes.Applied, key)
	}

	for _, key := range r.Table.EntryKeys() {
		if !listed[key] {
			r.Table.remove(key)
			changes.Removed = append(changes.Removed, key)
		}
	}
	slices.Sort(changes.Applied)
	return changes, nil
}

func isEntryKey(key string) bool {
	name, ok := strings.CutPrefix(key, EntryPrefix)
	if !ok {
		if name, ok = strings.CutPrefix(key, SandboxEntryPrefix); !ok {
			return false
		}
	}
	id, ok := strings.CutSuffix(name, ".json")
	return ok && id != "" && !strings.Contains(id, "/")
}

// entry loads and verifies a route table entry. An entry is mutable, so its expected version is the
// digest of the bytes read; the signature binds that digest to the entry kind.
func (r *Reconciler) entry(ctx context.Context, key string) (Entry, error) {
	data, err := r.verified(ctx, key, ArtifactRouteEntry, "")
	if err != nil {
		return Entry{}, err
	}
	var entry Entry
	if err := json.Unmarshal(data, &entry); err != nil {
		return Entry{}, fmt.Errorf("decode route entry: %w", err)
	}
	if entry.Kind != KindRouteEntry || entry.APIVersion != APIVersion {
		return Entry{}, fmt.Errorf("unsupported route entry %s %s", entry.APIVersion, entry.Kind)
	}
	if entry.Environment != "" && entry.Environment != EnvironmentProduction && entry.Environment != EnvironmentSandbox {
		return Entry{}, fmt.Errorf("route entry at %s has an unknown environment %q", key, entry.Environment)
	}
	if entry.Target().EntryKey() != key {
		return Entry{}, fmt.Errorf("route entry at %s is for channel %s, deployment %q (%s)", key, entry.Metadata.ChannelID, entry.DeploymentID, entry.Environment)
	}
	if entry.Routing.Kind != ArtifactRouting || entry.Routing.Version == "" || entry.Routing.Key == "" {
		return Entry{}, errors.New("route entry does not reference a routing artifact")
	}
	return entry, nil
}

// artifact loads a routing artifact, verifies it against the version the entry pins, and checks that it
// belongs to the entry's channel and only routes to the entry's deployment.
func (r *Reconciler) artifact(ctx context.Context, entry Entry) (Artifact, error) {
	data, err := r.verified(ctx, entry.Routing.Key, ArtifactRouting, entry.Routing.Version)
	if err != nil {
		return Artifact{}, err
	}
	var artifact Artifact
	if err := json.Unmarshal(data, &artifact); err != nil {
		return Artifact{}, fmt.Errorf("decode routing artifact: %w", err)
	}
	if artifact.Kind != KindSourceRouting || artifact.APIVersion != APIVersion {
		return Artifact{}, fmt.Errorf("unsupported routing artifact %s %s", artifact.APIVersion, artifact.Kind)
	}
	if artifact.Metadata.ChannelID != entry.Metadata.ChannelID || artifact.Metadata.SpaceID != entry.Metadata.SpaceID || artifact.Metadata.OrgID != entry.Metadata.OrgID {
		return Artifact{}, errors.New("routing artifact belongs to a different channel")
	}
	target := entry.Target()
	var subjects []string
	for _, binding := range artifact.Bindings.HTTP {
		if binding.Path != target.HTTPPath() {
			return Artifact{}, fmt.Errorf("HTTP binding %s routes a path that does not belong to the deployment", binding.BindingID)
		}
		subjects = append(subjects, binding.Subject)
	}
	for _, binding := range artifact.Bindings.Timer {
		subjects = append(subjects, binding.Subject)
	}
	for _, binding := range artifact.Bindings.MessageQueue {
		subjects = append(subjects, binding.Subject)
	}
	for _, subject := range subjects {
		if subject != target.InvocationSubject() {
			return Artifact{}, fmt.Errorf("a binding publishes to %s, which does not belong to the deployment", subject)
		}
	}
	return artifact, nil
}

// verified reads an object and its detached signature and verifies them. An empty expected version
// accepts the digest of the object read.
func (r *Reconciler) verified(ctx context.Context, key, kind, expectedVersion string) ([]byte, error) {
	data, err := r.Reader.Get(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", key, err)
	}
	rawEnvelope, err := r.Reader.Get(ctx, key+".sig")
	if err != nil {
		return nil, fmt.Errorf("read signature of %s: %w", key, err)
	}
	var envelope signing.Envelope
	if err := json.Unmarshal(rawEnvelope, &envelope); err != nil {
		return nil, fmt.Errorf("decode signature of %s: %w", key, err)
	}
	if expectedVersion == "" {
		expectedVersion = signing.Digest(data)
	}
	if err := r.Keyring.Verify(kind, expectedVersion, data, envelope); err != nil {
		return nil, fmt.Errorf("verify %s: %w", key, err)
	}
	return data, nil
}
