// SPDX-FileCopyrightText: The OpenArtifact Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package group reconciles Group managed resources.
package group

import (
	ctrl "sigs.k8s.io/controller-runtime"

	"github.com/crossplane/crossplane-runtime/v2/pkg/controller"
	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"

	"github.com/openartifact/openartifact/pkg/declarative"

	"github.com/openartifact/provider-openartifact/apis/access/v1alpha1"
	"github.com/openartifact/provider-openartifact/internal/controller/generic"
)

// Kind describes the Group controller.
func Kind() generic.Kind[*v1alpha1.Group] {
	return generic.Kind[*v1alpha1.Group]{
		GVK:     v1alpha1.GroupGroupVersionKind,
		GK:      v1alpha1.GroupGroupVersionKind.GroupKind(),
		New:     func() *v1alpha1.Group { return &v1alpha1.Group{} },
		List:    func() resource.ManagedList { return &v1alpha1.GroupList{} },
		Adapter: Adapter{},
	}
}

// SetupGated adds the Group controller with safe-start support.
func SetupGated(mgr ctrl.Manager, o controller.Options) error {
	return generic.SetupGated(mgr, o, Kind())
}

// Setup adds the Group controller.
func Setup(mgr ctrl.Manager, o controller.Options) error {
	return generic.Setup(mgr, o, Kind())
}

// Adapter maps a Group to its openartifact.io/v1 manifest.
type Adapter struct{}

// Desired implements generic.Adapter.
func (Adapter) Desired(cr *v1alpha1.Group, name string) (generic.Desired, error) {
	spec, err := generic.Spec(&cr.Spec.ForProvider, "service_account_refs", "service_account_selector")
	if err != nil {
		return generic.Desired{}, err
	}

	return generic.Desired{Kind: declarative.KindGroup, Name: name, Spec: spec}, nil
}

// SetID implements generic.Adapter.
func (Adapter) SetID(cr *v1alpha1.Group, id string) { cr.Status.AtProvider.ID = id }
