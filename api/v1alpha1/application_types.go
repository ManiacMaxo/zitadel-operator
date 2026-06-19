package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// ApplicationType selects which kind of application to create.
// +kubebuilder:validation:Enum=OIDC;API;SAML
type ApplicationType string

const (
	ApplicationTypeOIDC ApplicationType = "OIDC"
	ApplicationTypeAPI  ApplicationType = "API"
	ApplicationTypeSAML ApplicationType = "SAML"
)

// OIDCConfig configures an OIDC application. Enum values mirror Zitadel's API.
type OIDCConfig struct {
	// +optional
	RedirectURIs []string `json:"redirectUris,omitempty"`
	// +optional
	PostLogoutRedirectURIs []string `json:"postLogoutRedirectUris,omitempty"`

	// ResponseTypes, e.g. CODE, ID_TOKEN, ID_TOKEN_TOKEN.
	// +optional
	ResponseTypes []string `json:"responseTypes,omitempty"`

	// GrantTypes, e.g. AUTHORIZATION_CODE, IMPLICIT, REFRESH_TOKEN,
	// DEVICE_CODE, CLIENT_CREDENTIALS.
	// +optional
	GrantTypes []string `json:"grantTypes,omitempty"`

	// AppType is the OIDC application type.
	// +kubebuilder:validation:Enum=WEB;USER_AGENT;NATIVE
	// +kubebuilder:default=WEB
	// +optional
	AppType string `json:"appType,omitempty"`

	// AuthMethodType is the token-endpoint auth method.
	// +kubebuilder:validation:Enum=BASIC;POST;NONE;PRIVATE_KEY_JWT
	// +kubebuilder:default=BASIC
	// +optional
	AuthMethodType string `json:"authMethodType,omitempty"`

	// DevMode disables some security checks (e.g. non-https redirect URIs) for
	// local development.
	// +optional
	DevMode bool `json:"devMode,omitempty"`
}

// APIConfig configures an API application.
type APIConfig struct {
	// AuthMethodType is the API auth method.
	// +kubebuilder:validation:Enum=BASIC;PRIVATE_KEY_JWT
	// +kubebuilder:default=BASIC
	// +optional
	AuthMethodType string `json:"authMethodType,omitempty"`
}

// SAMLConfig configures a SAML application. Exactly one of MetadataXML or
// MetadataURL must be set.
type SAMLConfig struct {
	// MetadataXML is the base64-encoded SAML metadata document.
	// +optional
	MetadataXML string `json:"metadataXml,omitempty"`
	// MetadataURL is a URL Zitadel fetches the metadata from.
	// +optional
	MetadataURL string `json:"metadataUrl,omitempty"`
}

// ApplicationSpec describes a Zitadel application within a project.
type ApplicationSpec struct {
	CommonSpec `json:",inline"`

	// ProjectRef is the metadata.name of the Project (in the same namespace)
	// this application belongs to.
	// +kubebuilder:validation:MinLength=1
	ProjectRef string `json:"projectRef"`

	// Name is the application name.
	// +kubebuilder:validation:MinLength=1
	Name string `json:"name"`

	// Type selects the application kind and which config block applies.
	Type ApplicationType `json:"type"`

	// +optional
	OIDC *OIDCConfig `json:"oidc,omitempty"`
	// +optional
	API *APIConfig `json:"api,omitempty"`
	// +optional
	SAML *SAMLConfig `json:"saml,omitempty"`

	// CredentialsSecretName is the Secret the operator creates to hold the
	// generated clientId/clientSecret (for OIDC/API apps using a client
	// secret). Defaults to "<name>-credentials".
	// +optional
	CredentialsSecretName string `json:"credentialsSecretName,omitempty"`
}

// ApplicationStatus reports the reconciled state of the application.
type ApplicationStatus struct {
	CommonStatus `json:",inline"`

	// AppID is the Zitadel application ID.
	// +optional
	AppID string `json:"appId,omitempty"`
	// ClientID is the OIDC/API client ID.
	// +optional
	ClientID string `json:"clientId,omitempty"`
	// ProjectID is the resolved Zitadel project ID.
	// +optional
	ProjectID string `json:"projectId,omitempty"`
	// OrgID is the resolved Zitadel organization ID.
	// +optional
	OrgID string `json:"orgId,omitempty"`
	// CredentialsSecretName is the Secret holding the generated credentials, if
	// any were produced.
	// +optional
	CredentialsSecretName string `json:"credentialsSecretName,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:shortName=app
// +kubebuilder:printcolumn:name="Type",type=string,JSONPath=`.spec.type`
// +kubebuilder:printcolumn:name="App ID",type=string,JSONPath=`.status.appId`
// +kubebuilder:printcolumn:name="Project",type=string,JSONPath=`.spec.projectRef`
// +kubebuilder:printcolumn:name="Ready",type=string,JSONPath=`.status.conditions[?(@.type=="Ready")].status`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`

// Application is a Zitadel application (OIDC, API, or SAML) within a project.
type Application struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   ApplicationSpec   `json:"spec,omitempty"`
	Status ApplicationStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// ApplicationList contains a list of Application.
type ApplicationList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Application `json:"items"`
}

func init() {
	SchemeBuilder.Register(&Application{}, &ApplicationList{})
}
