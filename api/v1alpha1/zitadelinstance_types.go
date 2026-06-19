package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// ZitadelInstanceSpec describes how to connect to a Zitadel instance.
type ZitadelInstanceSpec struct {
	// Host is the Zitadel API domain, e.g. "zitadel.example.com" or
	// "my-instance.zitadel.cloud" (no scheme, no port).
	// +kubebuilder:validation:MinLength=1
	Host string `json:"host"`

	// Port is the API port. Defaults to 443.
	// +kubebuilder:default=443
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=65535
	// +optional
	Port int32 `json:"port,omitempty"`

	// Insecure connects over plaintext h2c instead of TLS (development only).
	// +kubebuilder:default=false
	// +optional
	Insecure bool `json:"insecure,omitempty"`

	// InsecureSkipVerify keeps TLS but skips certificate verification
	// (development only). Ignored when Insecure is true.
	// +kubebuilder:default=false
	// +optional
	InsecureSkipVerify bool `json:"insecureSkipVerify,omitempty"`

	// KeySecretRef references the Secret holding the service-account key JSON
	// for a machine user with the instance-level superuser role (IAM_OWNER).
	KeySecretRef SecretKeyReference `json:"keySecretRef"`
}

// ZitadelInstanceStatus reports connectivity to the instance. "Ready" is True
// when the operator can authenticate against and reach the instance.
type ZitadelInstanceStatus struct {
	CommonStatus `json:",inline"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Cluster,shortName=zi
// +kubebuilder:printcolumn:name="Host",type=string,JSONPath=`.spec.host`
// +kubebuilder:printcolumn:name="Ready",type=string,JSONPath=`.status.conditions[?(@.type=="Ready")].status`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`

// ZitadelInstance is a cluster-scoped connection target. Its metadata.name is
// the short constant other resources reference via spec.instanceRef.
type ZitadelInstance struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   ZitadelInstanceSpec   `json:"spec,omitempty"`
	Status ZitadelInstanceStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// ZitadelInstanceList contains a list of ZitadelInstance.
type ZitadelInstanceList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []ZitadelInstance `json:"items"`
}

func init() {
	SchemeBuilder.Register(&ZitadelInstance{}, &ZitadelInstanceList{})
}
