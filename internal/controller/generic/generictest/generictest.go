// SPDX-FileCopyrightText: The OpenArtifact Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package generictest holds the test doubles of the controller tests: a
// scriptable Applier and a lifecycle check every managed resource kind runs.
package generictest

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"github.com/google/go-cmp/cmp"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"

	"github.com/openartifact/openartifact/pkg/declarative"

	"github.com/openartifact/provider-openartifact/internal/controller/generic"
)

// Call is one request the Applier received.
type Call struct {
	Op     string
	Object *declarative.Object
}

// Applier is a generic.Applier whose answers a test scripts. The zero value
// reports every object as absent and succeeds at everything.
type Applier struct {
	// Observation is what Observe returns; ObserveErr its error.
	Observation *declarative.Observation
	ObserveErr  error
	// ID is returned by Create and Update; CreateErr, UpdateErr and DeleteErr
	// are their errors.
	ID        string
	CreateErr error
	UpdateErr error
	DeleteErr error

	Calls []Call
	// Observed is the observation Update and Delete were called with.
	Observed *declarative.Observation
	// Secrets is the lookup the applier was built with.
	Lookup func(string) (string, bool)
}

// Observe implements generic.Applier.
func (a *Applier) Observe(_ context.Context, o *declarative.Object) (*declarative.Observation, error) {
	a.Calls = append(a.Calls, Call{"observe", o})

	if a.Observation == nil {
		return &declarative.Observation{}, a.ObserveErr
	}

	return a.Observation, a.ObserveErr
}

// Create implements generic.Applier.
func (a *Applier) Create(_ context.Context, o *declarative.Object) (string, error) {
	a.Calls = append(a.Calls, Call{"create", o})

	return a.ID, a.CreateErr
}

// Update implements generic.Applier.
func (a *Applier) Update(_ context.Context, obs *declarative.Observation, o *declarative.Object) (string, error) {
	a.Calls = append(a.Calls, Call{"update", o})
	a.Observed = obs

	return a.ID, a.UpdateErr
}

// Delete implements generic.Applier.
func (a *Applier) Delete(_ context.Context, obs *declarative.Observation) error {
	a.Calls = append(a.Calls, Call{"delete", nil})
	a.Observed = obs

	return a.DeleteErr
}

// NewApplierFn returns the generic.NewApplierFn serving a, remembering the
// secret lookup it is given.
func (a *Applier) NewApplierFn() generic.NewApplierFn {
	return func(lookup func(string) (string, bool)) generic.Applier {
		a.Lookup = lookup

		return a
	}
}

// Ops lists the operations the Applier received, in order.
func (a *Applier) Ops() []string {
	ops := make([]string, len(a.Calls))
	for i, c := range a.Calls {
		ops[i] = c.Op
	}

	return ops
}

// Want is the manifest object a managed resource must turn into.
type Want struct {
	Kind string
	Name string
	Spec map[string]any
}

// External builds a generic.External for adapter over kube and applier.
func External[T resource.Managed](adapter generic.Adapter[T], kube client.Reader, a *Applier) *generic.External[T] {
	return &generic.External[T]{Kube: kube, Adapter: adapter, NewApplier: a.NewApplierFn()}
}

// Lifecycle drives cr through observe, create, update and delete against a
// scripted applier and checks every step: what the server is asked to hold
// (want), what Crossplane is told and what lands in the managed resource.
// newCR returns a fresh copy of the resource for each step; id reads the
// recorded server id back from its status.
func Lifecycle[T resource.Managed](t *testing.T, adapter generic.Adapter[T], kube client.Reader, newCR func() T, id func(T) string, want Want) {
	t.Helper()

	ctx := context.Background()
	const serverID = "id-1"

	check := func(name string, a *Applier) {
		t.Helper()

		if len(a.Calls) == 0 || a.Calls[0].Object == nil {
			return
		}

		got := a.Calls[0].Object
		if got.Kind != want.Kind || got.Name != want.Name {
			t.Errorf("%s: object = %s %q, want %s %q", name, got.Kind, got.Name, want.Kind, want.Name)
		}

		if diff := cmp.Diff(asJSON(t, want.Spec), asJSON(t, got.Spec)); diff != "" {
			t.Errorf("%s: spec (-want +got):\n%s", name, diff)
		}
	}

	t.Run("ObserveAbsent", func(t *testing.T) {
		a := &Applier{}
		cr := newCR()

		obs, err := External(adapter, kube, a).Observe(ctx, cr)
		if err != nil || obs.ResourceExists {
			t.Fatalf("Observe = %+v, %v; want a resource that does not exist", obs, err)
		}

		check("observe", a)
	})

	t.Run("ObserveUpToDate", func(t *testing.T) {
		a := &Applier{Observation: &declarative.Observation{Exists: true, UpToDate: true, Live: &declarative.Live{ID: serverID}}}
		cr := newCR()

		obs, err := External(adapter, kube, a).Observe(ctx, cr)
		if err != nil || !obs.ResourceExists || !obs.ResourceUpToDate {
			t.Fatalf("Observe = %+v, %v; want an existing, up to date resource", obs, err)
		}

		if got := id(cr); got != serverID {
			t.Errorf("status id = %q, want %q", got, serverID)
		}

		if c := cr.GetCondition(xpv2.TypeReady); c.Status != "True" {
			t.Errorf("Ready condition = %+v, want Available", c)
		}
	})

	t.Run("CreateRecordsID", func(t *testing.T) {
		a := &Applier{ID: serverID}
		cr := newCR()

		if _, err := External(adapter, kube, a).Create(ctx, cr); err != nil {
			t.Fatalf("Create: %v", err)
		}

		if got := id(cr); got != serverID {
			t.Errorf("status id = %q, want %q", got, serverID)
		}

		if got := a.Ops(); !cmp.Equal(got, []string{"create"}) {
			t.Errorf("operations = %v, want [create]", got)
		}

		check("create", a)
	})

	t.Run("CreateFailureIsReported", func(t *testing.T) {
		a := &Applier{CreateErr: errBoom}

		if _, err := External(adapter, kube, a).Create(ctx, newCR()); !errors.Is(err, errBoom) {
			t.Fatalf("Create error = %v, want it to wrap the server error", err)
		}
	})

	t.Run("UpdateUsesTheObservation", func(t *testing.T) {
		live := &declarative.Observation{Exists: true, Live: &declarative.Live{ID: serverID}, Changes: []declarative.Change{{Path: "description"}}}
		a := &Applier{Observation: live, ID: serverID}
		cr := newCR()
		ext := External(adapter, kube, a)

		if obs, err := ext.Observe(ctx, cr); err != nil || obs.ResourceUpToDate {
			t.Fatalf("Observe = %+v, %v; want a resource that needs an update", obs, err)
		}

		if _, err := ext.Update(ctx, cr); err != nil {
			t.Fatalf("Update: %v", err)
		}

		if got := a.Ops(); !cmp.Equal(got, []string{"observe", "update"}) {
			t.Errorf("operations = %v, want [observe update]: Update must reuse the observation", got)
		}

		// A kind with secrets gets them added to the changes, so compare the
		// observed object rather than the observation itself.
		if a.Observed.Live != live.Live {
			t.Error("Update was not handed the observation of this reconcile")
		}
	})

	t.Run("UpdateFailureIsReported", func(t *testing.T) {
		a := &Applier{Observation: &declarative.Observation{Exists: true, Live: &declarative.Live{ID: serverID}}, UpdateErr: errBoom}
		ext := External(adapter, kube, a)
		cr := newCR()

		if _, err := ext.Observe(ctx, cr); err != nil {
			t.Fatalf("Observe: %v", err)
		}

		if _, err := ext.Update(ctx, cr); !errors.Is(err, errBoom) {
			t.Fatalf("Update error = %v, want it to wrap the server error", err)
		}
	})

	t.Run("DeleteRemovesTheObservedObject", func(t *testing.T) {
		live := &declarative.Observation{Exists: true, UpToDate: true, Live: &declarative.Live{ID: serverID}}
		a := &Applier{Observation: live}
		cr := newCR()
		meta.SetExternalName(cr, want.Name)

		if _, err := External(adapter, kube, a).Delete(ctx, cr); err != nil {
			t.Fatalf("Delete: %v", err)
		}

		// Nothing observed yet in this reconcile: Delete reads the server first.
		if got := a.Ops(); !cmp.Equal(got, []string{"observe", "delete"}) {
			t.Errorf("operations = %v, want [observe delete]", got)
		}

		if a.Observed != live {
			t.Error("Delete was not handed the observation")
		}
	})
}

var errBoom = errors.New("boom")

// asJSON renders v the way the wire sees it, so a parsed spec (int64, []any)
// and the literal a test writes (int, []string) compare equal.
func asJSON(t *testing.T, v any) string {
	t.Helper()

	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal %v: %v", v, err)
	}

	return string(raw)
}

// API is a declarative.API whose answers a test scripts per request.
type API struct {
	// Handler returns the JSON body to decode into the caller's out (nil for
	// none) or the error of the request.
	Handler func(method, path string) (any, error)

	// Calls lists the requests received as "METHOD path", in order.
	Calls []string
}

// Do implements declarative.API.
func (a *API) Do(_ context.Context, method, path string, _, out any) error {
	a.Calls = append(a.Calls, method+" "+path)

	body, err := a.Handler(method, path)
	if err != nil {
		return err
	}

	if body == nil || out == nil {
		return nil
	}

	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}

	return json.Unmarshal(raw, out)
}

// StatusError is the error the server's answer with status makes.
func StatusError(method, path string, status int) error {
	return &declarative.APIError{Method: method, Path: path, Status: status, Message: http.StatusText(status)}
}

// ExternalWithAPI is External with an API client for what the controller does
// beside the applier.
func ExternalWithAPI[T resource.Managed](adapter generic.Adapter[T], kube client.Reader, a *Applier, api declarative.API) *generic.External[T] {
	e := External(adapter, kube, a)
	e.API = api

	return e
}
