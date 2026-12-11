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
	_ resource.ModernManaged = &Group{}
	_ resource.ManagedList   = &GroupList{}
)

// GroupParameters are the configurable fields of a Group. They carry the names
// of the openartifact.io/v1 Group manifest.
type GroupParameters struct {
	// +optional
	Description *string `json:"description,omitempty"`

	// Members of the group, by user name or service account name. Set it
	// directly or let service_account_refs / service_account_selector fill it
	// in.
	// +optional
	Members []string `json:"members,omitempty"`

	// ServiceAccountRefs reference ServiceAccount resources that become
	// members.
	// +optional
	ServiceAccountRefs []xpv2.NamespacedReference `json:"service_account_refs,omitempty"`

	// ServiceAccountSelector selects ServiceAccount resources that become
	// members.
	// +optional
	ServiceAccountSelector *xpv2.NamespacedSelector `json:"service_account_selector,omitempty"`
}

// GroupObservation are the observable fields of a Group.
type GroupObservation struct {
	// ID of the group on the server.
	ID string `json:"id,omitempty"`
}

// A GroupSpec defines the desired state of a Group.
type GroupSpec struct {
	xpv2.ManagedResourceSpec `json:",inline"`

	ForProvider GroupParameters `json:"forProvider"`
}

// A GroupStatus represents the observed state of a Group.
type GroupStatus struct {
	xpv2.ManagedResourceStatus `json:",inline"`

	AtProvider GroupObservation `json:"atProvider,omitempty"`
}

// +kubebuilder:object:root=true

// A Group is a group of users and service accounts of an OpenArtifact server.
// +kubebuilder:printcolumn:name="READY",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].status"
// +kubebuilder:printcolumn:name="SYNCED",type="string",JSONPath=".status.conditions[?(@.type=='Synced')].status"
// +kubebuilder:printcolumn:name="EXTERNAL-NAME",type="string",JSONPath=".metadata.annotations.crossplane\\.io/external-name"
// +kubebuilder:printcolumn:name="AGE",type="date",JSONPath=".metadata.creationTimestamp"
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Namespaced,categories={crossplane,managed,openartifact},shortName=grp
type Group struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   GroupSpec   `json:"spec"`
	Status GroupStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// GroupList contains a list of Group.
type GroupList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Group `json:"items"`
}
