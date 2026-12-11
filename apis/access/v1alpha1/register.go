// SPDX-FileCopyrightText: The OpenArtifact Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package v1alpha1

import (
	"reflect"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

// Package type metadata.
const (
	GroupName = "access.openartifact.crossplane.io"
	Version   = "v1alpha1"
)

var (
	// SchemeGroupVersion is the group version used to register these objects.
	SchemeGroupVersion = schema.GroupVersion{Group: GroupName, Version: Version}

	// SchemeBuilder is used to add go types to the GroupVersionKind scheme.
	SchemeBuilder = runtime.NewSchemeBuilder(addKnownTypes)
)

// PermissionTarget type metadata.
var (
	PermissionTargetKind             = reflect.TypeOf(PermissionTarget{}).Name()
	PermissionTargetGroupKind        = schema.GroupKind{Group: GroupName, Kind: PermissionTargetKind}.String()
	PermissionTargetKindAPIVersion   = PermissionTargetKind + "." + SchemeGroupVersion.String()
	PermissionTargetGroupVersionKind = SchemeGroupVersion.WithKind(PermissionTargetKind)
)

// ServiceAccount type metadata.
var (
	ServiceAccountKind             = reflect.TypeOf(ServiceAccount{}).Name()
	ServiceAccountGroupKind        = schema.GroupKind{Group: GroupName, Kind: ServiceAccountKind}.String()
	ServiceAccountKindAPIVersion   = ServiceAccountKind + "." + SchemeGroupVersion.String()
	ServiceAccountGroupVersionKind = SchemeGroupVersion.WithKind(ServiceAccountKind)
)

// Group type metadata.
var (
	GroupKind             = reflect.TypeOf(Group{}).Name()
	GroupGroupKind        = schema.GroupKind{Group: GroupName, Kind: GroupKind}.String()
	GroupKindAPIVersion   = GroupKind + "." + SchemeGroupVersion.String()
	GroupGroupVersionKind = SchemeGroupVersion.WithKind(GroupKind)
)

// OIDCTrustPolicy type metadata.
var (
	OIDCTrustPolicyKind             = reflect.TypeOf(OIDCTrustPolicy{}).Name()
	OIDCTrustPolicyGroupKind        = schema.GroupKind{Group: GroupName, Kind: OIDCTrustPolicyKind}.String()
	OIDCTrustPolicyKindAPIVersion   = OIDCTrustPolicyKind + "." + SchemeGroupVersion.String()
	OIDCTrustPolicyGroupVersionKind = SchemeGroupVersion.WithKind(OIDCTrustPolicyKind)
)

// SSOProvider type metadata.
var (
	SSOProviderKind             = reflect.TypeOf(SSOProvider{}).Name()
	SSOProviderGroupKind        = schema.GroupKind{Group: GroupName, Kind: SSOProviderKind}.String()
	SSOProviderKindAPIVersion   = SSOProviderKind + "." + SchemeGroupVersion.String()
	SSOProviderGroupVersionKind = SchemeGroupVersion.WithKind(SSOProviderKind)
)

func addKnownTypes(s *runtime.Scheme) error {
	s.AddKnownTypes(SchemeGroupVersion,
		&PermissionTarget{},
		&PermissionTargetList{},
		&ServiceAccount{},
		&ServiceAccountList{},
		&Group{},
		&GroupList{},
		&OIDCTrustPolicy{},
		&OIDCTrustPolicyList{},
		&SSOProvider{},
		&SSOProviderList{},
	)
	metav1.AddToGroupVersion(s, SchemeGroupVersion)

	return nil
}
