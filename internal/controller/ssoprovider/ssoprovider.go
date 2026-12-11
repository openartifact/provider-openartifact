// SPDX-FileCopyrightText: The OpenArtifact Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package ssoprovider reconciles SSOProvider managed resources.
package ssoprovider

import (
	ctrl "sigs.k8s.io/controller-runtime"

	"github.com/crossplane/crossplane-runtime/v2/pkg/controller"
	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"

	"github.com/openartifact/openartifact/pkg/declarative"

	"github.com/openartifact/provider-openartifact/apis/access/v1alpha1"
	"github.com/openartifact/provider-openartifact/internal/controller/generic"
)

// Kind describes the SSOProvider controller.
func Kind() generic.Kind[*v1alpha1.SSOProvider] {
	return generic.Kind[*v1alpha1.SSOProvider]{
		GVK:     v1alpha1.SSOProviderGroupVersionKind,
		GK:      v1alpha1.SSOProviderGroupVersionKind.GroupKind(),
		New:     func() *v1alpha1.SSOProvider { return &v1alpha1.SSOProvider{} },
		List:    func() resource.ManagedList { return &v1alpha1.SSOProviderList{} },
		Adapter: Adapter{},
	}
}

// SetupGated adds the SSOProvider controller with safe-start support.
func SetupGated(mgr ctrl.Manager, o controller.Options) error {
	return generic.SetupGated(mgr, o, Kind())
}

// Setup adds the SSOProvider controller.
func Setup(mgr ctrl.Manager, o controller.Options) error {
	return generic.Setup(mgr, o, Kind())
}

// Adapter maps an SSOProvider to its openartifact.io/v1 manifest.
type Adapter struct{}

// Desired implements generic.Adapter.
func (Adapter) Desired(cr *v1alpha1.SSOProvider, name string) (generic.Desired, error) {
	p := &cr.Spec.ForProvider

	spec, err := generic.Spec(p)
	if err != nil {
		return generic.Desired{}, err
	}

	d := generic.Desired{Kind: declarative.KindSSOProvider, Name: name, Spec: spec}

	if p.OIDCConfig != nil && p.OIDCConfig.ClientSecretSecretRef != nil {
		if oidc, ok := spec["oidc_config"].(map[string]any); ok {
			delete(oidc, "client_secret_secret_ref")
		}

		d.Secrets = map[string]xpv2.LocalSecretKeySelector{"oidc_config.client_secret": *p.OIDCConfig.ClientSecretSecretRef}
	}

	return d, nil
}

// SetID implements generic.Adapter.
func (Adapter) SetID(cr *v1alpha1.SSOProvider, id string) { cr.Status.AtProvider.ID = id }

// SecretDigests implements generic.SecretDigests.
func (Adapter) SecretDigests(cr *v1alpha1.SSOProvider) map[string]string {
	return cr.Status.AtProvider.SecretDigests
}

// SetSecretDigests implements generic.SecretDigests.
func (Adapter) SetSecretDigests(cr *v1alpha1.SSOProvider, digests map[string]string) {
	cr.Status.AtProvider.SecretDigests = digests
}
