package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// DeletionPolicy controls what happens to the underlying Zitadel resource when
// the Kubernetes custom resource is deleted.
// +kubebuilder:validation:Enum=Orphan;Delete
type DeletionPolicy string

const (
	// DeletionPolicyOrphan leaves the Zitadel resource intact when the CR is
	// deleted. This is the default.
	DeletionPolicyOrphan DeletionPolicy = "Orphan"
	// DeletionPolicyDelete removes the underlying Zitadel resource when the CR
	// is deleted. A finalizer is installed to perform the remote deletion.
	DeletionPolicyDelete DeletionPolicy = "Delete"
)

// Finalizer is added to resources whose deletionPolicy is Delete, so the
// controller can remove the remote Zitadel resource before the CR disappears.
const Finalizer = "iam.zitadel.io/finalizer"

// Condition types reported on every resource's status.
const (
	// ConditionReady is True when the resource has been successfully reconciled
	// against Zitadel.
	ConditionReady = "Ready"
)

// Condition reasons.
const (
	ReasonReconciling      = "Reconciling"
	ReasonSynced           = "Synced"
	ReasonInstanceNotReady = "InstanceNotReady"
	ReasonParentNotReady   = "ParentNotReady"
	ReasonError            = "Error"
	ReasonDeleting         = "Deleting"
	ReasonPendingDomain    = "PendingDomainValidation"
)

// CommonSpec holds fields shared by every Zitadel-backed resource (everything
// except ZitadelInstance itself). Embedded inline into each resource spec.
type CommonSpec struct {
	// InstanceRef is the metadata.name of the ZitadelInstance this resource
	// belongs to.
	// +kubebuilder:validation:MinLength=1
	InstanceRef string `json:"instanceRef"`

	// DeletionPolicy controls whether deleting this CR also deletes the
	// underlying Zitadel resource. Defaults to Orphan.
	// +kubebuilder:default=Orphan
	// +optional
	DeletionPolicy DeletionPolicy `json:"deletionPolicy,omitempty"`
}

// CommonStatus holds status fields shared by every resource. Embedded inline.
type CommonStatus struct {
	// Conditions represent the latest observations of the resource's state.
	// +listType=map
	// +listMapKey=type
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the .metadata.generation last reconciled.
	// +optional
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`
}

// SecretKeyReference points at a single key within a Secret. Namespace is
// required because ZitadelInstance is cluster-scoped.
type SecretKeyReference struct {
	// Name of the Secret.
	// +kubebuilder:validation:MinLength=1
	Name string `json:"name"`
	// Namespace of the Secret.
	// +kubebuilder:validation:MinLength=1
	Namespace string `json:"namespace"`
	// Key within the Secret data holding the value. Defaults to "key.json".
	// +kubebuilder:default="key.json"
	// +optional
	Key string `json:"key,omitempty"`
}
