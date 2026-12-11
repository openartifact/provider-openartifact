// SPDX-FileCopyrightText: The OpenArtifact Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package generic_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"

	"github.com/openartifact/openartifact/pkg/declarative"

	"github.com/openartifact/provider-openartifact/apis/access/v1alpha1"
	"github.com/openartifact/provider-openartifact/internal/controller/generic"
	"github.com/openartifact/provider-openartifact/internal/controller/generic/generictest"
	"github.com/openartifact/provider-openartifact/internal/controller/serviceaccount"
)

func newSA() *v1alpha1.ServiceAccount {
	return &v1alpha1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Name: "k8s-name", Namespace: "ns"}}
}

func ext(a *generictest.Applier) *generic.External[*v1alpha1.ServiceAccount] {
	return generictest.External[*v1alpha1.ServiceAccount](serviceaccount.Adapter{}, fake.NewClientBuilder().Build(), a)
}

func TestExternalNameIsTheServerName(t *testing.T) {
	t.Parallel()

	a := &generictest.Applier{}
	cr := newSA()

	// Without an external name the Kubernetes name is used...
	if _, err := ext(a).Observe(context.Background(), cr); err != nil {
		t.Fatal(err)
	}

	// ...with one, the annotation wins, so names the API server would reject
	// (upper case) can still be managed.
	meta.SetExternalName(cr, "CI_Bot")

	if _, err := ext(a).Observe(context.Background(), cr); err != nil {
		t.Fatal(err)
	}

	if got := a.Calls[0].Object.Name; got != "k8s-name" {
		t.Errorf("first object name = %q, want k8s-name", got)
	}

	if got := a.Calls[1].Object.Name; got != "CI_Bot" {
		t.Errorf("second object name = %q, want CI_Bot", got)
	}
}

func TestObserveReportsDriftedPaths(t *testing.T) {
	t.Parallel()

	a := &generictest.Applier{Observation: &declarative.Observation{
		Exists: true,
		Live:   &declarative.Live{ID: "id-1"},
		Changes: []declarative.Change{
			{Path: "description"}, {Path: "disabled"},
		},
	}}

	obs, err := ext(a).Observe(context.Background(), newSA())
	if err != nil {
		t.Fatal(err)
	}

	if !obs.ResourceExists || obs.ResourceUpToDate || !strings.Contains(obs.Diff, "description") || !strings.Contains(obs.Diff, "disabled") {
		t.Errorf("Observe = %+v, want an existing resource that is out of date with its drifted paths", obs)
	}
}

func TestObserveStopsOnAnImmutableChange(t *testing.T) {
	t.Parallel()

	a := &generictest.Applier{
		Observation: &declarative.Observation{Exists: true, Live: &declarative.Live{ID: "id-1"}},
		ObserveErr:  declarative.ErrImmutable,
	}

	if _, err := ext(a).Observe(context.Background(), newSA()); !errors.Is(err, declarative.ErrImmutable) {
		t.Fatalf("Observe error = %v, want ErrImmutable", err)
	}
}

func TestDeletingAResourceWithAnImmutableChangeStillFindsIt(t *testing.T) {
	t.Parallel()

	a := &generictest.Applier{
		Observation: &declarative.Observation{Exists: true, Live: &declarative.Live{ID: "id-1"}},
		ObserveErr:  declarative.ErrImmutable,
	}
	cr := newSA()
	now := metav1.Now()
	cr.SetDeletionTimestamp(&now)

	e := ext(a)

	obs, err := e.Observe(context.Background(), cr)
	if err != nil || !obs.ResourceExists {
		t.Fatalf("Observe = %+v, %v; the object must be found so it can be deleted", obs, err)
	}

	if _, err := e.Delete(context.Background(), cr); err != nil {
		t.Fatalf("Delete: %v", err)
	}
}

func TestCreateKeepsTheIDOfAPartiallyCreatedObject(t *testing.T) {
	t.Parallel()

	a := &generictest.Applier{ID: "id-1", CreateErr: errors.New("quota step failed")}
	cr := newSA()

	if _, err := ext(a).Create(context.Background(), cr); err == nil {
		t.Fatal("Create succeeded, want the follow-up failure")
	}

	if cr.Status.AtProvider.ID != "id-1" {
		t.Errorf("status id = %q, want the id of the object that exists", cr.Status.AtProvider.ID)
	}
}

// serverAPI is an in-memory OpenArtifact service-account endpoint.
type serverAPI struct {
	accounts []map[string]any
	calls    []string
	created  map[string]any
}

func (s *serverAPI) Do(_ context.Context, method, path string, body, out any) error {
	s.calls = append(s.calls, method+" "+path)

	switch {
	case method == http.MethodGet && strings.HasPrefix(path, "/api/v1/service-accounts"):
		raw, _ := json.Marshal(map[string]any{"data": s.accounts, "total": len(s.accounts)})

		return json.Unmarshal(raw, out)
	case method == http.MethodPost && path == "/api/v1/service-accounts":
		s.created = body.(map[string]any)

		raw, _ := json.Marshal(map[string]any{"id": "sa-1"})

		return json.Unmarshal(raw, out)
	case method == http.MethodDelete:
		return nil
	}

	return &declarative.APIError{Method: method, Path: path, Status: http.StatusNotFound, Message: "no route"}
}

func realExternal(api declarative.API) *generic.External[*v1alpha1.ServiceAccount] {
	return &generic.External[*v1alpha1.ServiceAccount]{
		Kube:    fake.NewClientBuilder().Build(),
		Adapter: serviceaccount.Adapter{},
		NewApplier: func(lookup func(string) (string, bool)) generic.Applier {
			r := declarative.NewReconciler(declarative.DefaultRegistry(), api)
			r.Resolver.LookupEnv = lookup

			return r
		},
	}
}

// The whole path through the real declarative engine: a missing account is
// observed as absent, created with the manifest's fields, and once the server
// has it the observation is up to date.
func TestServiceAccountThroughTheDeclarativeEngine(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	api := &serverAPI{}
	cr := newSA()
	cr.Name = "ci-bot"
	cr.Spec.ForProvider.Description = ptr("CI pipelines")

	e := realExternal(api)

	obs, err := e.Observe(ctx, cr)
	if err != nil || obs.ResourceExists {
		t.Fatalf("Observe = %+v, %v; want absent", obs, err)
	}

	if _, err := e.Create(ctx, cr); err != nil {
		t.Fatalf("Create: %v", err)
	}

	if want := map[string]any{"name": "ci-bot", "description": "CI pipelines"}; !reflect.DeepEqual(api.created, want) {
		t.Errorf("create body = %v, want %v", api.created, want)
	}

	if cr.Status.AtProvider.ID != "sa-1" {
		t.Errorf("status id = %q, want sa-1", cr.Status.AtProvider.ID)
	}

	api.accounts = []map[string]any{{"id": "sa-1", "name": "ci-bot", "description": "CI pipelines"}}

	obs, err = realExternal(api).Observe(ctx, cr)
	if err != nil || !obs.ResourceExists || !obs.ResourceUpToDate {
		t.Fatalf("Observe after create = %+v, %v; want up to date", obs, err)
	}

	cr.Spec.ForProvider.Description = ptr("changed")

	obs, err = realExternal(api).Observe(ctx, cr)
	if err != nil || obs.ResourceUpToDate || !strings.Contains(obs.Diff, "description") {
		t.Fatalf("Observe of a changed description = %+v, %v; want drift on description", obs, err)
	}
}

func TestAnInvalidNameNeverReachesTheServer(t *testing.T) {
	t.Parallel()

	api := &serverAPI{}
	cr := newSA()
	cr.Name = "ab" // service account names have at least 3 characters

	if _, err := realExternal(api).Create(context.Background(), cr); err == nil {
		t.Fatal("Create accepted a 2 character name")
	}

	if len(api.calls) != 0 {
		t.Errorf("the server was called: %v", api.calls)
	}
}

func ptr[T any](v T) *T { return &v }
