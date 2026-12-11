// SPDX-FileCopyrightText: The OpenArtifact Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package generic holds the controller machinery shared by every managed
// resource of the provider: each kind describes its desired manifest, the
// declarative engine of OpenArtifact observes, creates, updates and deletes it.
package generic

import (
	"context"
	"encoding/json"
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

	obs *declarative.Observation
}

// object builds the manifest object of cr and resolves its Secret references.
func (e *External[T]) object(ctx context.Context, cr T) (*declarative.Object, map[string]string, error) {
	name := meta.GetExternalName(cr)
	if name == "" {
		name = cr.GetName()
	}

	d, err := e.Adapter.Desired(cr, name)
	if err != nil {
		return nil, nil, errors.Wrap(err, errBuildObject)
	}

	secrets := make(map[string]string, len(d.Secrets))
	spec := d.Spec

	if spec == nil {
		spec = map[string]any{}
	}

	for field, sel := range d.Secrets {
		env := secretEnv(field)

		setPath(spec, field, map[string]any{"secretRef": map[string]any{"env": env}})

		s := &corev1.Secret{}
		if err := e.Kube.Get(ctx, types.NamespacedName{Namespace: cr.GetNamespace(), Name: sel.Name}, s); err != nil {
			return nil, nil, errors.Wrap(err, errGetSecret)
		}

		v, ok := s.Data[sel.Key]
		if !ok {
			return nil, nil, errors.Errorf("%s: key %q not found in Secret %q", errGetSecret, sel.Key, sel.Name)
		}

		secrets[env] = string(v)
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
		return nil, nil, errors.Wrap(err, errBuildObject)
	}

	obj, err := declarative.ParseObject(declarative.DefaultRegistry(), doc)
	if err != nil {
		return nil, nil, errors.Wrap(err, errBuildObject)
	}

	return obj, secrets, nil
}

func (e *External[T]) applier(secrets map[string]string) Applier {
	return e.NewApplier(func(name string) (string, bool) {
		v, ok := secrets[name]

		return v, ok
	})
}

// Observe implements managed.TypedExternalClient.
func (e *External[T]) Observe(ctx context.Context, cr T) (managed.ExternalObservation, error) {
	obj, secrets, err := e.object(ctx, cr)
	if err != nil {
		return managed.ExternalObservation{}, err
	}

	obs, err := e.applier(secrets).Observe(ctx, obj)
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
		return managed.ExternalObservation{ResourceExists: false}, nil
	}

	e.Adapter.SetID(cr, obs.Live.ID)

	if !obs.UpToDate {
		return managed.ExternalObservation{
			ResourceExists:   true,
			ResourceUpToDate: false,
			Diff:             changedPaths(obs.Changes),
		}, nil
	}

	cr.SetConditions(xpv2.Available())

	return managed.ExternalObservation{ResourceExists: true, ResourceUpToDate: true}, nil
}

func changedPaths(changes []declarative.Change) string {
	paths := make([]string, len(changes))
	for i, c := range changes {
		paths[i] = c.Path
	}

	return "changed: " + strings.Join(paths, ", ")
}

// Create implements managed.TypedExternalClient.
func (e *External[T]) Create(ctx context.Context, cr T) (managed.ExternalCreation, error) {
	cr.SetConditions(xpv2.Creating())

	obj, secrets, err := e.object(ctx, cr)
	if err != nil {
		return managed.ExternalCreation{}, err
	}

	id, err := e.applier(secrets).Create(ctx, obj)
	if id != "" {
		// A repository can exist while a follow-up step (quota, policies)
		// failed; the next observation finds it and update completes it.
		e.Adapter.SetID(cr, id)
	}

	if err != nil {
		return managed.ExternalCreation{}, errors.Wrap(err, errCreate)
	}

	return managed.ExternalCreation{}, nil
}

// Update implements managed.TypedExternalClient.
func (e *External[T]) Update(ctx context.Context, cr T) (managed.ExternalUpdate, error) {
	obj, secrets, err := e.object(ctx, cr)
	if err != nil {
		return managed.ExternalUpdate{}, err
	}

	a := e.applier(secrets)

	obs, err := e.observed(ctx, a, obj)
	if err != nil {
		return managed.ExternalUpdate{}, err
	}

	id, err := a.Update(ctx, obs, obj)
	if id != "" {
		e.Adapter.SetID(cr, id)
	}

	if err != nil {
		return managed.ExternalUpdate{}, errors.Wrap(err, errUpdate)
	}

	return managed.ExternalUpdate{}, nil
}

// Delete implements managed.TypedExternalClient.
func (e *External[T]) Delete(ctx context.Context, cr T) (managed.ExternalDelete, error) {
	cr.SetConditions(xpv2.Deleting())

	obj, secrets, err := e.object(ctx, cr)
	if err != nil {
		return managed.ExternalDelete{}, err
	}

	a := e.applier(secrets)

	obs, err := e.observed(ctx, a, obj)
	if err != nil {
		return managed.ExternalDelete{}, err
	}

	if err := a.Delete(ctx, obs); err != nil {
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
