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
	_ resource.ModernManaged = &ServiceAccount{}
	_ resource.ManagedList   = &ServiceAccountList{}
)

// ServiceAccountParameters are the configurable fields of a ServiceAccount.
// They carry the names of the openartifact.io/v1 ServiceAccount manifest.
type ServiceAccountParameters struct {
	// +optional
	Description *string `json:"description,omitempty"`

	// Disabled accounts cannot authenticate.
	// +optional
	Disabled *bool `json:"disabled,omitempty"`
}

// ServiceAccountObservation are the observable fields of a ServiceAccount.
type ServiceAccountObservation struct {
	// ID of the service account on the server.
	ID string `json:"id,omitempty"`
}

// A ServiceAccountSpec defines the desired state of a ServiceAccount.
type ServiceAccountSpec struct {
	xpv2.ManagedResourceSpec `json:",inline"`

	ForProvider ServiceAccountParameters `json:"forProvider"`
}

// A ServiceAccountStatus represents the observed state of a ServiceAccount.
type ServiceAccountStatus struct {
	xpv2.ManagedResourceStatus `json:",inline"`

	AtProvider ServiceAccountObservation `json:"atProvider,omitempty"`
}

// +kubebuilder:object:root=true

// A ServiceAccount is a non-human identity of an OpenArtifact server.
// The external name is the account name: 3 to 64 characters of letters, digits, '_' and '-'.
// +kubebuilder:printcolumn:name="READY",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].status"
// +kubebuilder:printcolumn:name="SYNCED",type="string",JSONPath=".status.conditions[?(@.type=='Synced')].status"
// +kubebuilder:printcolumn:name="EXTERNAL-NAME",type="string",JSONPath=".metadata.annotations.crossplane\\.io/external-name"
// +kubebuilder:printcolumn:name="AGE",type="date",JSONPath=".metadata.creationTimestamp"
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Namespaced,categories={crossplane,managed,openartifact},shortName=sa
type ServiceAccount struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   ServiceAccountSpec   `json:"spec"`
	Status ServiceAccountStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// ServiceAccountList contains a list of ServiceAccount.
type ServiceAccountList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []ServiceAccount `json:"items"`
}
