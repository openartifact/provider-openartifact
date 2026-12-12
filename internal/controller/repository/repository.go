// SPDX-FileCopyrightText: The OpenArtifact Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package repository reconciles Repository managed resources.
package repository

import (
	ctrl "sigs.k8s.io/controller-runtime"

	"github.com/crossplane/crossplane-runtime/v2/pkg/controller"
	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"

	"github.com/openartifact/openartifact/pkg/declarative"

	"github.com/openartifact/provider-openartifact/apis/registry/v1alpha1"
	"github.com/openartifact/provider-openartifact/internal/controller/generic"
)

// Kind describes the Repository controller.
func Kind() generic.Kind[*v1alpha1.Repository] {
	return generic.Kind[*v1alpha1.Repository]{
		GVK:     v1alpha1.RepositoryGroupVersionKind,
		GK:      v1alpha1.RepositoryGroupVersionKind.GroupKind(),
		New:     func() *v1alpha1.Repository { return &v1alpha1.Repository{} },
		List:    func() resource.ManagedList { return &v1alpha1.RepositoryList{} },
		Adapter: Adapter{},
	}
}

// SetupGated adds the Repository controller with safe-start support.
func SetupGated(mgr ctrl.Manager, o controller.Options) error {
	return generic.SetupGated(mgr, o, Kind())
}

// Setup adds the Repository controller.
func Setup(mgr ctrl.Manager, o controller.Options) error {
	return generic.Setup(mgr, o, Kind())
}

// Adapter maps a Repository to its openartifact.io/v1 manifest.
type Adapter struct{}

// Desired implements generic.Adapter.
func (Adapter) Desired(cr *v1alpha1.Repository, name string) (generic.Desired, error) {
	p := &cr.Spec.ForProvider

	spec, err := generic.Spec(p, "project", "project_ref", "project_selector", "upstream_password_secret_ref", "member_repos_refs", "member_repos_selector", "purge_on_delete")
	if err != nil {
		return generic.Desired{}, err
	}

	d := generic.Desired{Kind: declarative.KindRepository, Name: name, Spec: spec}

	if p.Project != nil {
		d.Meta = map[string]any{"project": *p.Project}
	}

	if p.UpstreamPasswordSecretRef != nil {
		d.Secrets = map[string]xpv2.LocalSecretKeySelector{"upstream_password": *p.UpstreamPasswordSecretRef}
	}

	return d, nil
}

// SetID implements generic.Adapter.
func (Adapter) SetID(cr *v1alpha1.Repository, id string) { cr.Status.AtProvider.ID = id }

// TrashedObject implements generic.TrashPurger: with purge_on_delete the deleted
// repository is destroyed in the trash it lands in.
func (Adapter) TrashedObject(cr *v1alpha1.Repository) (kind, id string) {
	if p := cr.Spec.ForProvider.PurgeOnDelete; p == nil || !*p {
		return "", ""
	}

	return generic.TrashKindRepository, cr.Status.AtProvider.ID
}

// SecretDigests implements generic.SecretDigests.
func (Adapter) SecretDigests(cr *v1alpha1.Repository) map[string]string {
	return cr.Status.AtProvider.SecretDigests
}

// SetSecretDigests implements generic.SecretDigests.
func (Adapter) SetSecretDigests(cr *v1alpha1.Repository, digests map[string]string) {
	cr.Status.AtProvider.SecretDigests = digests
}
