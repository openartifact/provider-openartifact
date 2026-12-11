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
	_ resource.ProviderConfig           = &ProviderConfig{}
	_ resource.ProviderConfig           = &ClusterProviderConfig{}
	_ resource.TypedProviderConfigUsage = &ProviderConfigUsage{}
	_ resource.ProviderConfigUsageList  = &ProviderConfigUsageList{}
)

const (
	// CredentialsSourceOIDC exchanges a projected Kubernetes service account
	// token for an OpenArtifact token at POST /api/v1/auth/oidc/exchange.
	CredentialsSourceOIDC xpv2.CredentialsSource = "OIDC"

	// DefaultOIDCTokenFile is where the provider pod is expected to find the
	// projected service account token when oidc.tokenFile is not set.
	DefaultOIDCTokenFile = "/var/run/secrets/tokens/openartifact/token"
)

// A ProviderConfigStatus defines the observed status of a ProviderConfig.
type ProviderConfigStatus struct {
	xpv2.ProviderConfigStatus `json:",inline"`
}

// OIDCCredentials configures the OIDC token exchange: the provider reads a
// projected service account token from a file and trades it for an OpenArtifact
// token at the OIDC exchange endpoint of the server.
type OIDCCredentials struct {
	// Policy is the name of the OIDC trust policy to exchange against. It can
	// be left out when the token matches exactly one policy.
	// +optional
	Policy string `json:"policy,omitempty"`

	// TokenFile is the path in the provider pod of the projected service
	// account token. Its audience must be the one the trust policy expects.
	// +kubebuilder:default="/var/run/secrets/tokens/openartifact/token"
	// +optional
	TokenFile string `json:"tokenFile,omitempty"`
}

// ProviderCredentials required to authenticate.
//
// +kubebuilder:validation:XValidation:rule="self.source != 'Secret' || has(self.secretRef)",message="secretRef is required when source is Secret"
// +kubebuilder:validation:XValidation:rule="self.source != 'OIDC' || has(self.oidc)",message="oidc is required when source is OIDC"
type ProviderCredentials struct {
	// Source of the provider credentials.
	// +kubebuilder:validation:Enum=Secret;OIDC
	Source xpv2.CredentialsSource `json:"source"`

	// SecretRef is the key of a Secret holding an OpenArtifact API token with
	// the manage permission. Used when source is Secret.
	// +optional
	SecretRef *xpv2.SecretKeySelector `json:"secretRef,omitempty"`

	// OIDC configures the token exchange. Used when source is OIDC.
	// +optional
	OIDC *OIDCCredentials `json:"oidc,omitempty"`
}

// A ProviderConfigSpec defines the desired state of a ProviderConfig.
type ProviderConfigSpec struct {
	// Endpoint is the base URL of the OpenArtifact server, for example
	// https://artifacts.example.com.
	// +kubebuilder:validation:Pattern=`^https?://.+`
	Endpoint string `json:"endpoint"`

	// Credentials required to authenticate to the server.
	Credentials ProviderCredentials `json:"credentials"`
}

// +kubebuilder:object:root=true
// +kubebuilder:storageversion

// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="AGE",type="date",JSONPath=".metadata.creationTimestamp"
// +kubebuilder:printcolumn:name="ENDPOINT",type="string",JSONPath=".spec.endpoint"
// +kubebuilder:printcolumn:name="SOURCE",type="string",JSONPath=".spec.credentials.source"
// +kubebuilder:resource:scope=Namespaced,categories={crossplane,provider,openartifact}
// A ProviderConfig configures a connection to an OpenArtifact server.
type ProviderConfig struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   ProviderConfigSpec   `json:"spec"`
	Status ProviderConfigStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// ProviderConfigList contains a list of ProviderConfig.
type ProviderConfigList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []ProviderConfig `json:"items"`
}

// +kubebuilder:object:root=true
// +kubebuilder:storageversion

// +kubebuilder:printcolumn:name="AGE",type="date",JSONPath=".metadata.creationTimestamp"
// +kubebuilder:printcolumn:name="CONFIG-NAME",type="string",JSONPath=".providerConfigRef.name"
// +kubebuilder:printcolumn:name="RESOURCE-KIND",type="string",JSONPath=".resourceRef.kind"
// +kubebuilder:printcolumn:name="RESOURCE-NAME",type="string",JSONPath=".resourceRef.name"
// +kubebuilder:resource:scope=Namespaced,categories={crossplane,provider,openartifact}
// A ProviderConfigUsage indicates that a resource is using a ProviderConfig or
// a ClusterProviderConfig. There is deliberately no cluster scoped usage type:
// usages live in the namespace of the managed resource that created them and
// record which kind of config they refer to.
type ProviderConfigUsage struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	xpv2.TypedProviderConfigUsage `json:",inline"`
}

// +kubebuilder:object:root=true

// ProviderConfigUsageList contains a list of ProviderConfigUsage.
type ProviderConfigUsageList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []ProviderConfigUsage `json:"items"`
}

// +kubebuilder:object:root=true

// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="AGE",type="date",JSONPath=".metadata.creationTimestamp"
// +kubebuilder:printcolumn:name="ENDPOINT",type="string",JSONPath=".spec.endpoint"
// +kubebuilder:printcolumn:name="SOURCE",type="string",JSONPath=".spec.credentials.source"
// +kubebuilder:resource:scope=Cluster,categories={crossplane,provider,openartifact}
// A ClusterProviderConfig configures a connection to an OpenArtifact server for
// managed resources in any namespace.
type ClusterProviderConfig struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   ProviderConfigSpec   `json:"spec"`
	Status ProviderConfigStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// ClusterProviderConfigList contains a list of ClusterProviderConfig.
type ClusterProviderConfigList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []ClusterProviderConfig `json:"items"`
}
