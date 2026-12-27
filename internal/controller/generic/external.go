// SPDX-FileCopyrightText: The OpenArtifact Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package generic holds the controller machinery shared by every managed
// resource of the provider: each kind describes its desired manifest, the
// declarative engine of OpenArtifact observes, creates, updates and deletes it.
package generic

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"slices"
	"strings"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/crossplane/crossplane-runtime/v2/pkg/errors"
	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	"github.com/crossplane/crossplane-runtime/v2/pkg/reconciler/managed"
	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"

	"github.com/openartifact/openartifact/pkg/declarative"
)

const (
	errBuildObject = "cannot build the OpenArtifact object"
	errObserve     = "cannot observe the OpenArtifact object"
	errCreate      = "cannot create the OpenArtifact object"
	errUpdate      = "cannot update the OpenArtifact object"
	errDelete      = "cannot delete the OpenArtifact object"
	errGetSecret   = "cannot read the referenced Secret key"
)

// Applier is the part of declarative.Reconciler the controllers use; tests
// replace it with a fake.
type Applier interface {
	Observe(ctx context.Context, o *declarative.Object) (*declarative.Observation, error)
	Create(ctx context.Context, o *declarative.Object) (string, error)
	Update(ctx context.Context, obs *declarative.Observation, o *declarative.Object) (string, error)
	Delete(ctx context.Context, obs *declarative.Observation) error
}

// NewApplierFn returns an Applier whose secret references resolve through
// lookup.
type NewApplierFn func(lookup func(name string) (string, bool)) Applier

// Desired is the openartifact.io/v1 manifest a managed resource stands for.
type Desired struct {
	// Kind of the manifest (declarative.KindRepository, ...).
	Kind string
	// Name is the object name on the server.
	Name string
	// Meta holds metadata keys other than name (a repository's project).
	Meta map[string]any
	// Spec is the manifest spec, in the field names of openartifact.io/v1.
	Spec map[string]any
	// Secrets maps a spec field, as a dotted path for a nested one
	// (oidc_config.client_secret), to the Secret key holding its value.
	Secrets map[string]xpv2.LocalSecretKeySelector
}

// Adapter ties one managed resource type to its manifest kind.
type Adapter[T resource.Managed] interface {
	// Desired returns the manifest of cr for the object called name.
	Desired(cr T, name string) (Desired, error)
	// SetID records the server-side id in the status of cr.
	SetID(cr T, id string)
}

// Spec renders params, a forProvider struct, as manifest spec: its JSON form
// without the keys that only exist in the Crossplane API (references,
// selectors, secret references) or live in the manifest metadata.
func Spec(params any, drop ...string) (map[string]any, error) {
	raw, err := json.Marshal(params)
	if err != nil {
		return nil, err
	}

	spec := map[string]any{}
	if err := json.Unmarshal(raw, &spec); err != nil {
		return nil, err
	}

	for _, k := range drop {
		delete(spec, k)
	}

	return spec, nil
}

// SecretDigests is implemented by the Adapter of a kind with secret fields. The
// server never returns a secret, so the controller keeps a keyed digest of each
// secret it applied in the status of the managed resource and compares it with
// the digest of the Secret's current value to detect rotation.
type SecretDigests[T resource.Managed] interface {
	// SecretDigests returns the recorded digests, by secret field path.
	SecretDigests(cr T) map[string]string
	// SetSecretDigests records the digests of cr.
	SetSecretDigests(cr T, digests map[string]string)
}

// digest is a keyed digest of a secret value. The key is the UID of the managed
// resource and the field, so equal secrets of different resources or fields
// digest differently and a reader of the status cannot test a guessed value
// against a precomputed table.
func digest(cr resource.Managed, field, value string) string {
	m := hmac.New(sha256.New, []byte(cr.GetUID()))
	m.Write([]byte(field))
	m.Write([]byte{0})
	m.Write([]byte(value))

	return hex.EncodeToString(m.Sum(nil))
}

// DropIn removes keys from every element of the list at spec[list], for
// Crossplane-only keys (references, selectors) that live inside list entries.
func DropIn(spec map[string]any, list string, keys ...string) {
	entries, _ := spec[list].([]any)
	for _, e := range entries {
		if m, ok := e.(map[string]any); ok {
			for _, k := range keys {
				delete(m, k)
			}
		}
	}
}

// secretEnv names the environment variable that serves the secret of a spec
// field path to the declarative engine.
func secretEnv(field string) string {
	return "OA_SECRET_" + strings.ToUpper(strings.ReplaceAll(field, ".", "_"))
}

// setPath sets the value at a dotted path of spec, creating the objects on the
// way.
func setPath(spec map[string]any, path string, v any) {
	head, rest, nested := strings.Cut(path, ".")
	if !nested {
		spec[head] = v

		return
	}

	child, ok := spec[head].(map[string]any)
	if !ok {
		child = map[string]any{}
		spec[head] = child
	}

	setPath(child, rest, v)
}

// External is the managed.TypedExternalClient of one managed resource kind.
// Connect builds one per reconcile, so it may keep the observation between
// Observe and the Update or Delete that follows.
type External[T resource.Managed] struct {
	Kube       client.Reader
	Adapter    Adapter[T]
	NewApplier NewApplierFn
	// API is the client the Applier talks through. The controller uses it for
	// what the declarative engine does not cover: purging a trashed object and
	// explaining a refused delete.
	API declarative.API

	obs *declarative.Observation
}

// built is a manifest object together with the secrets it refers to.
type built struct {
	obj *declarative.Object
	// secrets maps the environment variable a secret reference names to the
	// value of the Secret key.
	secrets map[string]string
	// digests maps a secret field path to the digest of its value.
	digests map[string]string
}

// object builds the manifest object of cr and resolves its Secret references.
func (e *External[T]) object(ctx context.Context, cr T) (*built, error) {
	name := meta.GetExternalName(cr)
	if name == "" {
		name = cr.GetName()
	}

	d, err := e.Adapter.Desired(cr, name)
	if err != nil {
		return nil, errors.Wrap(err, errBuildObject)
	}

	secrets := make(map[string]string, len(d.Secrets))
	digests := make(map[string]string, len(d.Secrets))
	spec := d.Spec

	if spec == nil {
		spec = map[string]any{}
	}

	for field, sel := range d.Secrets {
		env := secretEnv(field)

		setPath(spec, field, map[string]any{"secretRef": map[string]any{"env": env}})

		s := &corev1.Secret{}
		if err := e.Kube.Get(ctx, types.NamespacedName{Namespace: cr.GetNamespace(), Name: sel.Name}, s); err != nil {
			return nil, errors.Wrap(err, errGetSecret)
		}

		v, ok := s.Data[sel.Key]
		if !ok {
			return nil, errors.Errorf("%s: key %q not found in Secret %q", errGetSecret, sel.Key, sel.Name)
		}

		secrets[env] = string(v)
		digests[field] = digest(cr, field, string(v))
	}

	metadata := map[string]any{"name": d.Name}
	for k, v := range d.Meta {
		metadata[k] = v
	}

	doc, err := json.Marshal(map[string]any{
		"apiVersion": declarative.APIVersion,
		"kind":       d.Kind,
		"metadata":   metadata,
		"spec":       spec,
	})
	if err != nil {
		return nil, errors.Wrap(err, errBuildObject)
	}

	obj, err := declarative.ParseObject(declarative.DefaultRegistry(), doc)
	if err != nil {
		return nil, errors.Wrap(err, errBuildObject)
	}

	return &built{obj: obj, secrets: secrets, digests: digests}, nil
}

func (e *External[T]) applier(b *built) Applier {
	return e.NewApplier(func(name string) (string, bool) {
		v, ok := b.secrets[name]

		return v, ok
	})
}

// record stores the digests of the secrets just applied (or adopted) in the
// status of cr.
func (e *External[T]) record(cr T, digests map[string]string) {
	if sd, ok := e.Adapter.(SecretDigests[T]); ok && len(digests) > 0 {
		sd.SetSecretDigests(cr, digests)
	}
}

// secretDrift reports the secret fields whose Secret value changed since it was
// applied. A field with no recorded digest (a resource from before digests were
// kept, or an imported one) is adopted: the server is assumed to hold the
// current value, which is recorded without an update. Fields the server
// reports as unset (changes carry them) are left alone, the update sets them.
func (e *External[T]) secretDrift(cr T, b *built, changes []declarative.Change) []string {
	sd, ok := e.Adapter.(SecretDigests[T])
	if !ok || len(b.digests) == 0 {
		return nil
	}

	recorded := sd.SecretDigests(cr)
	pending := make(map[string]bool, len(changes))

	for _, c := range changes {
		pending[c.Path] = true
	}

	var rotated []string

	adopted := maps.Clone(recorded)
	if adopted == nil {
		adopted = map[string]string{}
	}

	for field, now := range b.digests {
		if pending[field] {
			continue
		}

		switch was, known := recorded[field]; {
		case !known:
			adopted[field] = now
		case was != now:
			rotated = append(rotated, field)
		}
	}

	if len(adopted) != len(recorded) {
		sd.SetSecretDigests(cr, adopted)
	}

	slices.Sort(rotated)

	return rotated
}

// Observe implements managed.TypedExternalClient.
func (e *External[T]) Observe(ctx context.Context, cr T) (managed.ExternalObservation, error) {
	b, err := e.object(ctx, cr)
	if err != nil {
		return managed.ExternalObservation{}, err
	}

	obs, err := e.applier(b).Observe(ctx, b.obj)
	if err != nil {
		// A change to an immutable field comes with an observation. It stops
		// the reconcile with the explanation, except for a resource that is
		// being deleted: that one must still be found to be deleted.
		if obs == nil || !errors.Is(err, declarative.ErrImmutable) || !meta.WasDeleted(cr) {
			return managed.ExternalObservation{}, errors.Wrap(err, errObserve)
		}
	}

	e.obs = obs

	if !obs.Exists {
		if err := e.purgeTrashed(ctx, cr); err != nil {
			return managed.ExternalObservation{}, err
		}

		return managed.ExternalObservation{ResourceExists: false}, nil
	}

	e.Adapter.SetID(cr, obs.Live.ID)

	// The server never returns a secret, so a changed Secret is compared with
	// the digest of the value applied last.
	rotated := e.secretDrift(cr, b, obs.Changes)

	if !obs.UpToDate {
		return managed.ExternalObservation{
			ResourceExists:   true,
			ResourceUpToDate: false,
			Diff:             changedPaths(obs.Changes) + rotatedNote(rotated),
		}, nil
	}

	if len(rotated) > 0 {
		return managed.ExternalObservation{
			ResourceExists:   true,
			ResourceUpToDate: false,
			Diff:             "secret changed: " + strings.Join(rotated, ", "),
		}, nil
	}

	cr.SetConditions(xpv2.Available())

	return managed.ExternalObservation{ResourceExists: true, ResourceUpToDate: true}, nil
}

// purgeTrashed destroys the object of a resource being deleted once the server
// no longer has it live, when the Adapter asks for it: a delete only moves the
// object to the server's trash, and this is the step after it. It runs on
// every observation of a deleted resource that finds the object gone, not only
// right after the delete, so a purge that failed is retried until it succeeds
// instead of being lost together with the finalizer. The runtime only observes
// a deleted resource when its management policy allows deleting.
func (e *External[T]) purgeTrashed(ctx context.Context, cr T) error {
	p, ok := e.Adapter.(TrashPurger[T])
	if !ok || !meta.WasDeleted(cr) {
		return nil
	}

	kind, id := p.TrashedObject(cr)
	if kind == "" || id == "" {
		return nil
	}

	return PurgeTrashed(ctx, e.API, kind, id)
}

func changedPaths(changes []declarative.Change) string {
	paths := make([]string, len(changes))
	for i, c := range changes {
		paths[i] = c.Path
	}

	return "changed: " + strings.Join(paths, ", ")
}

func rotatedNote(rotated []string) string {
	if len(rotated) == 0 {
		return ""
	}

	return "; secret changed: " + strings.Join(rotated, ", ")
}

// Create implements managed.TypedExternalClient.
func (e *External[T]) Create(ctx context.Context, cr T) (managed.ExternalCreation, error) {
	cr.SetConditions(xpv2.Creating())

	b, err := e.object(ctx, cr)
	if err != nil {
		return managed.ExternalCreation{}, err
	}

	id, err := e.applier(b).Create(ctx, b.obj)
	if id != "" {
		// A repository can exist while a follow-up step (quota, policies)
		// failed; the next observation finds it and update completes it.
		e.Adapter.SetID(cr, id)
	}

	if err != nil {
		if x, ok := e.Adapter.(CreateExplainer); ok {
			err = x.ExplainCreate(err)
		}

		return managed.ExternalCreation{}, errors.Wrap(err, errCreate)
	}

	e.record(cr, b.digests)

	return managed.ExternalCreation{}, nil
}

// Update implements managed.TypedExternalClient.
func (e *External[T]) Update(ctx context.Context, cr T) (managed.ExternalUpdate, error) {
	b, err := e.object(ctx, cr)
	if err != nil {
		return managed.ExternalUpdate{}, err
	}

	a := e.applier(b)

	obs, err := e.observed(ctx, a, b.obj)
	if err != nil {
		return managed.ExternalUpdate{}, err
	}

	id, err := a.Update(ctx, withSecrets(obs, b), b.obj)
	if id != "" {
		e.Adapter.SetID(cr, id)
	}

	if err != nil {
		return managed.ExternalUpdate{}, errors.Wrap(err, errUpdate)
	}

	e.record(cr, b.digests)

	return managed.ExternalUpdate{}, nil
}

// withSecrets returns obs with a change for every secret field it lacks, so an
// update sends the current value of each referenced Secret. That applies a
// rotation, which the server's own comparison cannot see, and keeps the server
// from dropping a stored secret when another field of the object moves (a
// proxy repository that changes origin forgets its upstream password).
func withSecrets(obs *declarative.Observation, b *built) *declarative.Observation {
	if obs == nil {
		return obs
	}

	have := make(map[string]bool, len(obs.Changes))
	for _, c := range obs.Changes {
		have[c.Path] = true
	}

	var extra []declarative.Change

	for _, field := range slices.Sorted(maps.Keys(b.digests)) {
		if !have[field] {
			extra = append(extra, declarative.Change{Path: field, New: declarative.SecretRef{Env: secretEnv(field)}, Secret: true})
		}
	}

	if len(extra) == 0 {
		return obs
	}

	cp := *obs
	cp.Changes = append(slices.Clone(obs.Changes), extra...)

	return &cp
}

// Delete implements managed.TypedExternalClient.
func (e *External[T]) Delete(ctx context.Context, cr T) (managed.ExternalDelete, error) {
	cr.SetConditions(xpv2.Deleting())

	b, err := e.object(ctx, cr)
	if err != nil {
		return managed.ExternalDelete{}, err
	}

	a := e.applier(b)

	obs, err := e.observed(ctx, a, b.obj)
	if err != nil {
		return managed.ExternalDelete{}, err
	}

	if err := a.Delete(ctx, obs); err != nil {
		if x, ok := e.Adapter.(DeleteExplainer); ok {
			err = x.ExplainDelete(ctx, e.API, b.obj.Name, err)
		}

		return managed.ExternalDelete{}, errors.Wrap(err, errDelete)
	}

	return managed.ExternalDelete{}, nil
}

// observed returns the observation of this reconcile, reading the server again
// when Observe did not run first.
func (e *External[T]) observed(ctx context.Context, a Applier, obj *declarative.Object) (*declarative.Observation, error) {
	if e.obs != nil {
		return e.obs, nil
	}

	obs, err := a.Observe(ctx, obj)
	if err != nil && (obs == nil || !errors.Is(err, declarative.ErrImmutable)) {
		return nil, errors.Wrap(err, errObserve)
	}

	return obs, nil
}

// Disconnect implements managed.TypedExternalClient.
func (e *External[T]) Disconnect(context.Context) error { return nil }
