// SPDX-FileCopyrightText: The OpenArtifact Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"
)

// Interface checks to ensure the types conform to the crossplane-runtime
// interfaces.
var (
	_ resource.ModernManaged = &PermissionTarget{}
	_ resource.ManagedList   = &PermissionTargetList{}
)

// Assignments grant a permission target to users and groups.
type Assignments struct {
	// Users granted the actions, by user name or service account name. Set it
	// directly or let service_account_refs / service_account_selector fill it
	// in.
	// +optional
	Users []string `json:"users,omitempty"`

	// ServiceAccountRefs reference ServiceAccount resources that become users.
	// +optional
	ServiceAccountRefs []xpv2.NamespacedReference `json:"service_account_refs,omitempty"`

	// ServiceAccountSelector selects ServiceAccount resources that become
	// users.
	// +optional
	ServiceAccountSelector *xpv2.NamespacedSelector `json:"service_account_selector,omitempty"`

	// Groups granted the actions, by group name. Set it directly or let
	// group_refs / group_selector fill it in.
	// +optional
	Groups []string `json:"groups,omitempty"`

	// GroupRefs reference Group resources that become groups.
	// +optional
	GroupRefs []xpv2.NamespacedReference `json:"group_refs,omitempty"`

	// GroupSelector selects Group resources that become groups.
	// +optional
	GroupSelector *xpv2.NamespacedSelector `json:"group_selector,omitempty"`
}

// PermissionTargetParameters are the configurable fields of a
// PermissionTarget. They carry the names of the openartifact.io/v1
// PermissionTarget manifest.
type PermissionTargetParameters struct {
	// RepositoryFilter is a regular expression over repository names; "*" matches
	// every repository.
	RepositoryFilter string `json:"repository_filter"`

	// PathPattern is a regular expression over artifact paths; "*" matches every
	// path.
	PathPattern string `json:"path_pattern"`

	// Actions granted on the matching artifacts.
	// +kubebuilder:validation:MinItems=1
	// +listType=set
	Actions []PermissionAction `json:"actions"`

	// +optional
	Assignments *Assignments `json:"assignments,omitempty"`
}

// PermissionAction is one action a permission target grants.
// +kubebuilder:validation:Enum=read;write;delete;manage;annotate
type PermissionAction string

// PermissionTargetObservation are the observable fields of a PermissionTarget.
type PermissionTargetObservation struct {
	// ID of the permission target on the server.
	ID string `json:"id,omitempty"`
}

// A PermissionTargetSpec defines the desired state of a PermissionTarget.
type PermissionTargetSpec struct {
	xpv2.ManagedResourceSpec `json:",inline"`

	ForProvider PermissionTargetParameters `json:"forProvider"`
}

// A PermissionTargetStatus represents the observed state of a PermissionTarget.
type PermissionTargetStatus struct {
	xpv2.ManagedResourceStatus `json:",inline"`

	AtProvider PermissionTargetObservation `json:"atProvider,omitempty"`
}

// +kubebuilder:object:root=true

// A PermissionTarget grants actions on the artifacts of matching repositories to users and groups.
// +kubebuilder:printcolumn:name="READY",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].status"
// +kubebuilder:printcolumn:name="SYNCED",type="string",JSONPath=".status.conditions[?(@.type=='Synced')].status"
// +kubebuilder:printcolumn:name="EXTERNAL-NAME",type="string",JSONPath=".metadata.annotations.crossplane\\.io/external-name"
// +kubebuilder:printcolumn:name="AGE",type="date",JSONPath=".metadata.creationTimestamp"
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Namespaced,categories={crossplane,managed,openartifact},shortName=pt
type PermissionTarget struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   PermissionTargetSpec   `json:"spec"`
	Status PermissionTargetStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// PermissionTargetList contains a list of PermissionTarget.
type PermissionTargetList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []PermissionTarget `json:"items"`
}
