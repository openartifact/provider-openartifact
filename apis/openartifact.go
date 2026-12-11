// SPDX-FileCopyrightText: The OpenArtifact Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package apis contains the API types of provider-openartifact.
package apis

import (
	"k8s.io/apimachinery/pkg/runtime"

	accessv1alpha1 "github.com/openartifact/provider-openartifact/apis/access/v1alpha1"
	registryv1alpha1 "github.com/openartifact/provider-openartifact/apis/registry/v1alpha1"
	openartifactv1alpha1 "github.com/openartifact/provider-openartifact/apis/v1alpha1"
)

func init() {
	// Register the types with the Scheme so the components can map objects to
	// GroupVersionKinds and back.
	AddToSchemes = append(AddToSchemes,
		openartifactv1alpha1.SchemeBuilder.AddToScheme,
		registryv1alpha1.SchemeBuilder.AddToScheme,
		accessv1alpha1.SchemeBuilder.AddToScheme,
	)
}

// AddToSchemes may be used to add all resources defined in the project to a
// Scheme.
var AddToSchemes runtime.SchemeBuilder

// AddToScheme adds all Resources to the Scheme.
func AddToScheme(s *runtime.Scheme) error {
	return AddToSchemes.AddToScheme(s)
}
