// SPDX-FileCopyrightText: The OpenArtifact Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package generic

import (
	"context"

	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/crossplane/crossplane-runtime/v2/pkg/controller"
	"github.com/crossplane/crossplane-runtime/v2/pkg/errors"
	"github.com/crossplane/crossplane-runtime/v2/pkg/event"
	"github.com/crossplane/crossplane-runtime/v2/pkg/feature"
	"github.com/crossplane/crossplane-runtime/v2/pkg/ratelimiter"
	"github.com/crossplane/crossplane-runtime/v2/pkg/reconciler/managed"
	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	"github.com/crossplane/crossplane-runtime/v2/pkg/statemetrics"

	"github.com/openartifact/openartifact/pkg/declarative"

	"github.com/openartifact/provider-openartifact/apis/v1alpha1"
	"github.com/openartifact/provider-openartifact/internal/clients"
)

const (
	errTrackPCUsage = "cannot track ProviderConfig usage"
	errGetPC        = "cannot get ProviderConfig"
	errGetCPC       = "cannot get ClusterProviderConfig"
	errNewClient    = "cannot create the OpenArtifact client"

	kindProviderConfig        = "ProviderConfig"
	kindClusterProviderConfig = "ClusterProviderConfig"
)

// Kind describes one managed resource kind to Setup.
type Kind[T resource.ModernManaged] struct {
	// GVK and GK identify the managed resource type.
	GVK schema.GroupVersionKind
	GK  schema.GroupKind
	// New returns an empty managed resource; List an empty list of them.
	New  func() T
	List func() resource.ManagedList
	// Adapter builds the manifest of a managed resource.
	Adapter Adapter[T]
}

// SetupGated registers the controller of kind with the CRD gate so it only
// starts once the CRD is installed (safe-start).
func SetupGated[T resource.ModernManaged](mgr ctrl.Manager, o controller.Options, k Kind[T]) error {
	o.Gate.Register(func() {
		if err := Setup(mgr, o, k); err != nil {
			panic(errors.Wrapf(err, "cannot setup %s controller", k.GK.Kind))
		}
	}, k.GVK)

	return nil
}

// Setup adds the controller of kind to the manager.
func Setup[T resource.ModernManaged](mgr ctrl.Manager, o controller.Options, k Kind[T]) error {
	name := managed.ControllerName(k.GK.String())

	conn := &Connector[T]{
		Kube:    mgr.GetClient(),
		Usage:   resource.NewProviderConfigUsageTracker(mgr.GetClient(), &v1alpha1.ProviderConfigUsage{}),
		Clients: clients.NewFactory(mgr.GetClient()),
		Adapter: k.Adapter,
		NewApplier: func(api declarative.API) NewApplierFn {
			return func(lookup func(string) (string, bool)) Applier {
				r := declarative.NewReconciler(declarative.DefaultRegistry(), api)
				r.Resolver.LookupEnv = lookup

				return r
			}
		},
	}

	opts := []managed.ReconcilerOption{
		managed.WithTypedExternalConnector[T](conn),
		managed.WithLogger(o.Logger.WithValues("controller", name)),
		managed.WithPollInterval(o.PollInterval),
		managed.WithRecorder(event.NewAPIRecorder(mgr.GetEventRecorderFor(name))), //nolint:staticcheck // see crossplane/crossplane#7152
	}

	if o.Features.Enabled(feature.EnableBetaManagementPolicies) {
		opts = append(opts, managed.WithManagementPolicies())
	}

	if o.Features.Enabled(feature.EnableAlphaChangeLogs) {
		opts = append(opts, managed.WithChangeLogger(o.ChangeLogOptions.ChangeLogger))
	}

	if o.MetricOptions != nil {
		opts = append(opts, managed.WithMetricRecorder(o.MetricOptions.MRMetrics))
	}

	if o.MetricOptions != nil && o.MetricOptions.MRStateMetrics != nil {
		rec := statemetrics.NewMRStateRecorder(
			mgr.GetClient(), o.Logger, o.MetricOptions.MRStateMetrics, k.List(), o.MetricOptions.PollStateMetricInterval,
		)
		if err := mgr.Add(rec); err != nil {
			return errors.Wrapf(err, "cannot register MR state metrics recorder for kind %s", k.GK.Kind)
		}
	}

	opts = append(opts, managed.WithReferenceResolver(managed.NewAPISimpleReferenceResolver(mgr.GetClient())))

	r := managed.NewReconciler(mgr, resource.ManagedKind(k.GVK), opts...)

	return ctrl.NewControllerManagedBy(mgr).
		Named(name).
		WithOptions(o.ForControllerRuntime()).
		WithEventFilter(resource.DesiredStateChanged()).
		For(k.New()).
		Complete(ratelimiter.NewReconciler(name, r, o.GlobalRateLimiter))
}

// Connector produces an External for a managed resource: it tracks the use of
// the provider config, looks it up and builds the API client from it.
type Connector[T resource.ModernManaged] struct {
	Kube    client.Client
	Usage   *resource.ProviderConfigUsageTracker
	Clients *clients.Factory
	Adapter Adapter[T]
	// NewApplier returns the applier factory for an API client.
	NewApplier func(api declarative.API) NewApplierFn
}

// Connect implements managed.TypedExternalConnector.
func (c *Connector[T]) Connect(ctx context.Context, cr T) (managed.TypedExternalClient[T], error) {
	if err := c.Usage.Track(ctx, cr); err != nil {
		return nil, errors.Wrap(err, errTrackPCUsage)
	}

	spec, err := c.providerConfigSpec(ctx, cr)
	if err != nil {
		return nil, err
	}

	api, err := c.Clients.API(ctx, spec)
	if err != nil {
		return nil, errors.Wrap(err, errNewClient)
	}

	return &External[T]{Kube: c.Kube, Adapter: c.Adapter, NewApplier: c.NewApplier(api), API: api}, nil
}

func (c *Connector[T]) providerConfigSpec(ctx context.Context, cr T) (v1alpha1.ProviderConfigSpec, error) {
	ref := cr.GetProviderConfigReference()
	if ref == nil {
		return v1alpha1.ProviderConfigSpec{}, errors.New("the resource has no providerConfigRef")
	}

	switch ref.Kind {
	case kindProviderConfig:
		pc := &v1alpha1.ProviderConfig{}
		if err := c.Kube.Get(ctx, types.NamespacedName{Name: ref.Name, Namespace: cr.GetNamespace()}, pc); err != nil {
			return v1alpha1.ProviderConfigSpec{}, errors.Wrap(err, errGetPC)
		}

		return pc.Spec, nil
	case kindClusterProviderConfig:
		cpc := &v1alpha1.ClusterProviderConfig{}
		if err := c.Kube.Get(ctx, types.NamespacedName{Name: ref.Name}, cpc); err != nil {
			return v1alpha1.ProviderConfigSpec{}, errors.Wrap(err, errGetCPC)
		}

		return cpc.Spec, nil
	default:
		return v1alpha1.ProviderConfigSpec{}, errors.Errorf("unsupported provider config kind: %s", ref.Kind)
	}
}
