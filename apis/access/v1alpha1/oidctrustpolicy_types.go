// SPDX-FileCopyrightText: The OpenArtifact Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package v1alpha1

import (
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"
)

// Interface checks to ensure the types conform to the crossplane-runtime
// interfaces.
var (
	_ resource.ModernManaged = &OIDCTrustPolicy{}
	_ resource.ManagedList   = &OIDCTrustPolicyList{}
)

// OIDCCondition requires a claim of the presented token to match a pattern.
type OIDCCondition struct {
	// Claim name, or a dotted path to a nested claim.
	Claim string `json:"claim"`

	// Patterns of which one must match the claim; '*' and '?' are wildcards.
	// +kubebuilder:validation:MinItems=1
	// +kubebuilder:validation:MaxItems=8
	Patterns []string `json:"patterns"`
}

// OIDCDiscovery tells how the server gets the signing keys of the issuer.
type OIDCDiscovery struct {
	// +kubebuilder:validation:Enum=anonymous;static;serviceaccount
	// +optional
	Mode *string `json:"mode,omitempty"`

	// JWKS is the key set of the static mode.
	// +kubebuilder:pruning:PreserveUnknownFields
	// +kubebuilder:validation:Schemaless
	// +optional
	JWKS *apiextensionsv1.JSON `json:"jwks,omitempty"`
}

// OIDCTrustPolicyParameters are the configurable fields of an OIDCTrustPolicy.
// They carry the names of the openartifact.io/v1 OIDCTrustPolicy manifest.
type OIDCTrustPolicyParameters struct {
	// Issuer URL of the identity provider.
	Issuer string `json:"issuer"`

	// Audience the token must be issued for.
	Audience string `json:"audience"`

	// +kubebuilder:validation:MinItems=1
	// +kubebuilder:validation:MaxItems=16
	Conditions []OIDCCondition `json:"conditions"`

	// ServiceAccount the exchanged tokens act as, by name. Set it directly or
	// let service_account_ref / service_account_selector fill it in.
	// +optional
	ServiceAccount string `json:"service_account,omitempty"`

	// ServiceAccountRef references the ServiceAccount the tokens act as.
	// +optional
	ServiceAccountRef *xpv2.NamespacedReference `json:"service_account_ref,omitempty"`

	// ServiceAccountSelector selects the ServiceAccount the tokens act as.
	// +optional
	ServiceAccountSelector *xpv2.NamespacedSelector `json:"service_account_selector,omitempty"`

	// +kubebuilder:validation:Minimum=60
	// +kubebuilder:validation:Maximum=3600
	// +optional
	TokenTTLSeconds *int64 `json:"token_ttl_seconds,omitempty"`

	// +optional
	Enabled *bool `json:"enabled,omitempty"`

	// +optional
	Discovery *OIDCDiscovery `json:"discovery,omitempty"`

	// +optional
	AllowPrivateIssuer *bool `json:"allow_private_issuer,omitempty"`

	// TokenKind is deploy (the default) or access; only access tokens can
	// call the management API.
	// +kubebuilder:validation:Enum=deploy;access
	// +optional
	TokenKind *string `json:"token_kind,omitempty"`
}

// OIDCTrustPolicyObservation are the observable fields of a OIDCTrustPolicy.
type OIDCTrustPolicyObservation struct {
	// ID of the policy on the server.
	ID string `json:"id,omitempty"`
}

// A OIDCTrustPolicySpec defines the desired state of a OIDCTrustPolicy.
type OIDCTrustPolicySpec struct {
	xpv2.ManagedResourceSpec `json:",inline"`

	ForProvider OIDCTrustPolicyParameters `json:"forProvider"`
}

// A OIDCTrustPolicyStatus represents the observed state of a OIDCTrustPolicy.
type OIDCTrustPolicyStatus struct {
	xpv2.ManagedResourceStatus `json:",inline"`

	AtProvider OIDCTrustPolicyObservation `json:"atProvider,omitempty"`
}

// +kubebuilder:object:root=true

// A OIDCTrustPolicy is a trust policy that exchanges OIDC tokens of an external issuer for OpenArtifact tokens of a service account.
// The external name is the policy name: 1 to 64 characters of letters, digits, '.', '_' and '-'.
// +kubebuilder:printcolumn:name="READY",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].status"
// +kubebuilder:printcolumn:name="SYNCED",type="string",JSONPath=".status.conditions[?(@.type=='Synced')].status"
// +kubebuilder:printcolumn:name="EXTERNAL-NAME",type="string",JSONPath=".metadata.annotations.crossplane\\.io/external-name"
// +kubebuilder:printcolumn:name="AGE",type="date",JSONPath=".metadata.creationTimestamp"
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Namespaced,categories={crossplane,managed,openartifact},shortName=oidcp
type OIDCTrustPolicy struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   OIDCTrustPolicySpec   `json:"spec"`
	Status OIDCTrustPolicyStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// OIDCTrustPolicyList contains a list of OIDCTrustPolicy.
type OIDCTrustPolicyList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []OIDCTrustPolicy `json:"items"`
}
