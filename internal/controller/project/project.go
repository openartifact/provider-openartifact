// SPDX-FileCopyrightText: The OpenArtifact Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package project reconciles Project managed resources.
package project

import (
	ctrl "sigs.k8s.io/controller-runtime"

	"github.com/crossplane/crossplane-runtime/v2/pkg/controller"
	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"

	"github.com/openartifact/openartifact/pkg/declarative"

	"github.com/openartifact/provider-openartifact/apis/registry/v1alpha1"
	"github.com/openartifact/provider-openartifact/internal/controller/generic"
)

// Kind describes the Project controller.
func Kind() generic.Kind[*v1alpha1.Project] {
	return generic.Kind[*v1alpha1.Project]{
		GVK:     v1alpha1.ProjectGroupVersionKind,
		GK:      v1alpha1.ProjectGroupVersionKind.GroupKind(),
		New:     func() *v1alpha1.Project { return &v1alpha1.Project{} },
		List:    func() resource.ManagedList { return &v1alpha1.ProjectList{} },
		Adapter: Adapter{},
	}
}

// SetupGated adds the Project controller with safe-start support.
func SetupGated(mgr ctrl.Manager, o controller.Options) error {
	return generic.SetupGated(mgr, o, Kind())
}

// Setup adds the Project controller.
func Setup(mgr ctrl.Manager, o controller.Options) error {
	return generic.Setup(mgr, o, Kind())
}

// Adapter maps a Project to its openartifact.io/v1 manifest.
type Adapter struct{}

// Desired implements generic.Adapter.
func (Adapter) Desired(cr *v1alpha1.Project, name string) (generic.Desired, error) {
	spec, err := generic.Spec(&cr.Spec.ForProvider)
	if err != nil {
		return generic.Desired{}, err
	}

	// References resolve into username and group before they get here.
	generic.DropIn(spec, "members", "service_account_ref", "service_account_selector")
	generic.DropIn(spec, "groups", "group_ref", "group_selector")

	return generic.Desired{Kind: declarative.KindProject, Name: name, Spec: spec}, nil
}

// SetID implements generic.Adapter.
func (Adapter) SetID(cr *v1alpha1.Project, id string) { cr.Status.AtProvider.ID = id }
