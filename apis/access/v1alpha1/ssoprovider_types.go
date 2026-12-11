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
	_ resource.ModernManaged = &SSOProvider{}
	_ resource.ManagedList   = &SSOProviderList{}
)

// SSOOIDCConfig configures an OIDC provider.
type SSOOIDCConfig struct {
	// Type is empty for standard OIDC with discovery, github or oauth2.
	// +kubebuilder:validation:Enum="";github;oauth2
	// +optional
	Type *string `json:"type,omitempty"`

	// +optional
	DexConnectorID *string `json:"dex_connector_id,omitempty"`

	// +optional
	Issuer *string `json:"issuer,omitempty"`

	// +optional
	ClientID *string `json:"client_id,omitempty"`

	// ClientSecretSecretRef selects the Secret key that holds the client
	// secret (the manifest's client_secret secretRef). It is required.
	// +optional
	ClientSecretSecretRef *xpv2.LocalSecretKeySelector `json:"client_secret_secret_ref,omitempty"`

	// +optional
	Scopes []string `json:"scopes,omitempty"`

	// +optional
	UsernameClaim *string `json:"username_claim,omitempty"`

	// +optional
	EmailClaim *string `json:"email_claim,omitempty"`

	// +optional
	NameClaim *string `json:"name_claim,omitempty"`

	// +optional
	GroupsClaim *string `json:"groups_claim,omitempty"`

	// +optional
	AllowedTenants []string `json:"allowed_tenants,omitempty"`

	// +optional
	HostedDomain *string `json:"hosted_domain,omitempty"`

	// +optional
	RequireEmailVerified *bool `json:"require_email_verified,omitempty"`

	// +optional
	GraphGroups *bool `json:"graph_groups,omitempty"`

	// +optional
	GraphEndpoint *string `json:"graph_endpoint,omitempty"`

	// +optional
	AuthorizationURL *string `json:"authorization_url,omitempty"`

	// +optional
	TokenURL *string `json:"token_url,omitempty"`

	// +optional
	UserinfoURL *string `json:"userinfo_url,omitempty"`

	// +optional
	AuthBaseURL *string `json:"auth_base_url,omitempty"`

	// +optional
	APIBaseURL *string `json:"api_base_url,omitempty"`

	// +optional
	AllowedOrgs []string `json:"allowed_orgs,omitempty"`
}

// SSOSAMLConfig configures a SAML provider.
type SSOSAMLConfig struct {
	// +optional
	IdPMetadataURL *string `json:"idp_metadata_url,omitempty"`

	// +optional
	IdPMetadataXML *string `json:"idp_metadata_xml,omitempty"`

	// +kubebuilder:validation:Minimum=0
	// +optional
	IdPMetadataRefreshSeconds *int64 `json:"idp_metadata_refresh_seconds,omitempty"`

	// +optional
	UsernameAttribute *string `json:"username_attribute,omitempty"`

	// +optional
	EmailAttribute *string `json:"email_attribute,omitempty"`

	// +optional
	NameAttribute *string `json:"name_attribute,omitempty"`

	// +optional
	GroupsAttribute *string `json:"groups_attribute,omitempty"`

	// +optional
	AllowIdPInitiated *bool `json:"allow_idp_initiated,omitempty"`
}

// SSOProviderParameters are the configurable fields of an SSOProvider. They
// carry the names of the openartifact.io/v1 SSOProvider manifest.
type SSOProviderParameters struct {
	// Kind of the provider, oidc or saml. It cannot change.
	// +kubebuilder:validation:Enum=oidc;saml
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="kind is immutable"
	Kind string `json:"kind"`

	DisplayName string `json:"display_name"`

	// +optional
	Icon *string `json:"icon,omitempty"`

	// +optional
	Enabled *bool `json:"enabled,omitempty"`

	// OIDCConfig is required for kind oidc and not allowed for saml.
	// +optional
	OIDCConfig *SSOOIDCConfig `json:"oidc_config,omitempty"`

	// SAMLConfig is required for kind saml and not allowed for oidc.
	// +optional
	SAMLConfig *SSOSAMLConfig `json:"saml_config,omitempty"`

	// ClaimMapping is stored and returned by the server but not used by login.
	// +kubebuilder:pruning:PreserveUnknownFields
	// +kubebuilder:validation:Schemaless
	// +optional
	ClaimMapping *apiextensionsv1.JSON `json:"claim_mapping,omitempty"`

	// GroupMapping maps an identity provider group to a local group name.
	// +optional
	GroupMapping map[string]string `json:"group_mapping,omitempty"`

	// PermissionMapping maps a local group name to a permission target name.
	// +optional
	PermissionMapping map[string]string `json:"permission_mapping,omitempty"`

	// +optional
	AutoProvisionUsers *bool `json:"auto_provision_users,omitempty"`

	// +optional
	LinkByEmail *bool `json:"link_by_email,omitempty"`
}

// SSOProviderObservation are the observable fields of a SSOProvider.
type SSOProviderObservation struct {
	// ID of the provider on the server.
	ID string `json:"id,omitempty"`

	// SecretDigests holds, per secret field, a keyed digest of the Secret
	// value last applied to the server. The provider compares it with the
	// current value to detect a rotation; the value itself is never stored.
	SecretDigests map[string]string `json:"secretDigests,omitempty"`
}

// An SSOProviderSpec defines the desired state of an SSOProvider.
type SSOProviderSpec struct {
	xpv2.ManagedResourceSpec `json:",inline"`

	ForProvider SSOProviderParameters `json:"forProvider"`
}

// An SSOProviderStatus represents the observed state of an SSOProvider.
type SSOProviderStatus struct {
	xpv2.ManagedResourceStatus `json:",inline"`

	AtProvider SSOProviderObservation `json:"atProvider,omitempty"`
}

// +kubebuilder:object:root=true

// An SSOProvider is a single sign-on provider (OIDC or SAML) of an OpenArtifact server.
// The external name is the provider slug: 1 to 64 characters of lowercase letters, digits, '_' and '-'.
// +kubebuilder:printcolumn:name="READY",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].status"
// +kubebuilder:printcolumn:name="SYNCED",type="string",JSONPath=".status.conditions[?(@.type=='Synced')].status"
// +kubebuilder:printcolumn:name="EXTERNAL-NAME",type="string",JSONPath=".metadata.annotations.crossplane\\.io/external-name"
// +kubebuilder:printcolumn:name="AGE",type="date",JSONPath=".metadata.creationTimestamp"
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Namespaced,categories={crossplane,managed,openartifact},shortName=sso
type SSOProvider struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   SSOProviderSpec   `json:"spec"`
	Status SSOProviderStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// SSOProviderList contains a list of SSOProvider.
type SSOProviderList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []SSOProvider `json:"items"`
}
