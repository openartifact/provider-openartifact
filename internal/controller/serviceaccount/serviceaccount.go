// SPDX-FileCopyrightText: The OpenArtifact Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package serviceaccount reconciles ServiceAccount managed resources.
package serviceaccount

import (
	ctrl "sigs.k8s.io/controller-runtime"

	"github.com/crossplane/crossplane-runtime/v2/pkg/controller"
	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"

	"github.com/openartifact/openartifact/pkg/declarative"

	"github.com/openartifact/provider-openartifact/apis/access/v1alpha1"
	"github.com/openartifact/provider-openartifact/internal/controller/generic"
)

// Kind describes the ServiceAccount controller.
func Kind() generic.Kind[*v1alpha1.ServiceAccount] {
	return generic.Kind[*v1alpha1.ServiceAccount]{
		GVK:     v1alpha1.ServiceAccountGroupVersionKind,
		GK:      v1alpha1.ServiceAccountGroupVersionKind.GroupKind(),
		New:     func() *v1alpha1.ServiceAccount { return &v1alpha1.ServiceAccount{} },
		List:    func() resource.ManagedList { return &v1alpha1.ServiceAccountList{} },
		Adapter: Adapter{},
	}
}

// SetupGated adds the ServiceAccount controller with safe-start support.
func SetupGated(mgr ctrl.Manager, o controller.Options) error {
	return generic.SetupGated(mgr, o, Kind())
}

// Setup adds the ServiceAccount controller.
func Setup(mgr ctrl.Manager, o controller.Options) error {
	return generic.Setup(mgr, o, Kind())
}

// Adapter maps a ServiceAccount to its openartifact.io/v1 manifest.
type Adapter struct{}

// Desired implements generic.Adapter.
func (Adapter) Desired(cr *v1alpha1.ServiceAccount, name string) (generic.Desired, error) {
	spec, err := generic.Spec(&cr.Spec.ForProvider)
	if err != nil {
		return generic.Desired{}, err
	}

	return generic.Desired{Kind: declarative.KindServiceAccount, Name: name, Spec: spec}, nil
}

// SetID implements generic.Adapter.
func (Adapter) SetID(cr *v1alpha1.ServiceAccount, id string) { cr.Status.AtProvider.ID = id }
