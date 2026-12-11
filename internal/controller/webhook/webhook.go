// SPDX-FileCopyrightText: The OpenArtifact Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package webhook reconciles Webhook managed resources.
package webhook

import (
	ctrl "sigs.k8s.io/controller-runtime"

	"github.com/crossplane/crossplane-runtime/v2/pkg/controller"
	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"

	"github.com/openartifact/openartifact/pkg/declarative"

	"github.com/openartifact/provider-openartifact/apis/registry/v1alpha1"
	"github.com/openartifact/provider-openartifact/internal/controller/generic"
)

// Kind describes the Webhook controller.
func Kind() generic.Kind[*v1alpha1.Webhook] {
	return generic.Kind[*v1alpha1.Webhook]{
		GVK:     v1alpha1.WebhookGroupVersionKind,
		GK:      v1alpha1.WebhookGroupVersionKind.GroupKind(),
		New:     func() *v1alpha1.Webhook { return &v1alpha1.Webhook{} },
		List:    func() resource.ManagedList { return &v1alpha1.WebhookList{} },
		Adapter: Adapter{},
	}
}

// SetupGated adds the Webhook controller with safe-start support.
func SetupGated(mgr ctrl.Manager, o controller.Options) error {
	return generic.SetupGated(mgr, o, Kind())
}

// Setup adds the Webhook controller.
func Setup(mgr ctrl.Manager, o controller.Options) error {
	return generic.Setup(mgr, o, Kind())
}

// Adapter maps a Webhook to its openartifact.io/v1 manifest.
type Adapter struct{}

// Desired implements generic.Adapter.
func (Adapter) Desired(cr *v1alpha1.Webhook, name string) (generic.Desired, error) {
	p := &cr.Spec.ForProvider

	spec, err := generic.Spec(p, "repository", "repository_ref", "repository_selector", "secret_secret_ref")
	if err != nil {
		return generic.Desired{}, err
	}

	d := generic.Desired{Kind: declarative.KindWebhook, Name: name, Spec: spec}

	if p.Repository != nil {
		d.Meta = map[string]any{"repository": *p.Repository}
	}

	if p.SecretSecretRef != nil {
		d.Secrets = map[string]xpv2.LocalSecretKeySelector{"secret": *p.SecretSecretRef}
	}

	return d, nil
}

// SetID implements generic.Adapter.
func (Adapter) SetID(cr *v1alpha1.Webhook, id string) { cr.Status.AtProvider.ID = id }

// SecretDigests implements generic.SecretDigests.
func (Adapter) SecretDigests(cr *v1alpha1.Webhook) map[string]string {
	return cr.Status.AtProvider.SecretDigests
}

// SetSecretDigests implements generic.SecretDigests.
func (Adapter) SetSecretDigests(cr *v1alpha1.Webhook, digests map[string]string) {
	cr.Status.AtProvider.SecretDigests = digests
}
