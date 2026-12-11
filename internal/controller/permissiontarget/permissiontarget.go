// SPDX-FileCopyrightText: The OpenArtifact Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package permissiontarget reconciles PermissionTarget managed resources.
package permissiontarget

import (
	ctrl "sigs.k8s.io/controller-runtime"

	"github.com/crossplane/crossplane-runtime/v2/pkg/controller"
	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"

	"github.com/openartifact/openartifact/pkg/declarative"

	"github.com/openartifact/provider-openartifact/apis/access/v1alpha1"
	"github.com/openartifact/provider-openartifact/internal/controller/generic"
)

// Kind describes the PermissionTarget controller.
func Kind() generic.Kind[*v1alpha1.PermissionTarget] {
	return generic.Kind[*v1alpha1.PermissionTarget]{
		GVK:     v1alpha1.PermissionTargetGroupVersionKind,
		GK:      v1alpha1.PermissionTargetGroupVersionKind.GroupKind(),
		New:     func() *v1alpha1.PermissionTarget { return &v1alpha1.PermissionTarget{} },
		List:    func() resource.ManagedList { return &v1alpha1.PermissionTargetList{} },
		Adapter: Adapter{},
	}
}

// SetupGated adds the PermissionTarget controller with safe-start support.
func SetupGated(mgr ctrl.Manager, o controller.Options) error {
	return generic.SetupGated(mgr, o, Kind())
}

// Setup adds the PermissionTarget controller.
func Setup(mgr ctrl.Manager, o controller.Options) error {
	return generic.Setup(mgr, o, Kind())
}

// Adapter maps a PermissionTarget to its openartifact.io/v1 manifest.
type Adapter struct{}

// Desired implements generic.Adapter.
func (Adapter) Desired(cr *v1alpha1.PermissionTarget, name string) (generic.Desired, error) {
	p := &cr.Spec.ForProvider

	spec, err := generic.Spec(p, "assignments")
	if err != nil {
		return generic.Desired{}, err
	}

	if a := p.Assignments; a != nil {
		assignments := map[string]any{}

		if len(a.Users) > 0 {
			assignments["users"] = a.Users
		}

		if len(a.Groups) > 0 {
			assignments["groups"] = a.Groups
		}

		spec["assignments"] = assignments
	}

	return generic.Desired{Kind: declarative.KindPermissionTarget, Name: name, Spec: spec}, nil
}

// SetID implements generic.Adapter.
func (Adapter) SetID(cr *v1alpha1.PermissionTarget, id string) { cr.Status.AtProvider.ID = id }
