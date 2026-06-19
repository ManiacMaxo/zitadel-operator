package controller

import (
	"context"
	"errors"
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	iamv1alpha1 "github.com/ManiacMaxo/zitadel-operator/api/v1alpha1"
	"github.com/ManiacMaxo/zitadel-operator/internal/zitadel"
)

const (
	// pendingRequeue is used when a dependency (instance or parent) is not ready.
	pendingRequeue = 20 * time.Second
	// domainRequeue is used while org domains await external verification.
	domainRequeue = 60 * time.Second
)

// errParentNotReady signals that a referenced parent resource has not yet been
// reconciled (its Zitadel ID is not set).
var errParentNotReady = errors.New("referenced resource is not ready")

// errInstanceNotFound signals that the referenced ZitadelInstance is missing.
var errInstanceNotFound = errors.New("ZitadelInstance not found")

// base carries the dependencies shared by every reconciler.
type base struct {
	client.Client
	Scheme  *runtime.Scheme
	Zitadel *zitadel.Factory
}

// clientFor resolves the named ZitadelInstance and its key Secret and returns a
// (cached) Zitadel client.
func (b *base) clientFor(ctx context.Context, instanceRef string) (zitadel.Client, error) {
	var inst iamv1alpha1.ZitadelInstance
	if err := b.Get(ctx, types.NamespacedName{Name: instanceRef}, &inst); err != nil {
		if apierrors.IsNotFound(err) {
			return nil, fmt.Errorf("%w: %q", errInstanceNotFound, instanceRef)
		}
		return nil, err
	}

	ref := inst.Spec.KeySecretRef
	keyName := ref.Key
	if keyName == "" {
		keyName = "key.json"
	}
	var secret corev1.Secret
	if err := b.Get(ctx, types.NamespacedName{Name: ref.Name, Namespace: ref.Namespace}, &secret); err != nil {
		return nil, fmt.Errorf("read key secret %s/%s: %w", ref.Namespace, ref.Name, err)
	}
	data, ok := secret.Data[keyName]
	if !ok || len(data) == 0 {
		return nil, fmt.Errorf("secret %s/%s has no key %q", ref.Namespace, ref.Name, keyName)
	}

	cfg := zitadel.InstanceConfig{
		Host:               inst.Spec.Host,
		Port:               inst.Spec.Port,
		Insecure:           inst.Spec.Insecure,
		InsecureSkipVerify: inst.Spec.InsecureSkipVerify,
		KeyData:            data,
		CacheKey:           fmt.Sprintf("%d-%s", inst.Generation, secret.ResourceVersion),
	}
	return b.Zitadel.ClientFor(ctx, instanceRef, cfg)
}

// resolveOrgID returns the Zitadel org ID for the named Organization CR in the
// given namespace, or errParentNotReady if it has not been reconciled yet.
func (b *base) resolveOrgID(ctx context.Context, namespace, orgRef string) (string, error) {
	var org iamv1alpha1.Organization
	if err := b.Get(ctx, types.NamespacedName{Name: orgRef, Namespace: namespace}, &org); err != nil {
		if apierrors.IsNotFound(err) {
			return "", fmt.Errorf("%w: Organization %q", errParentNotReady, orgRef)
		}
		return "", err
	}
	if org.Status.OrgID == "" {
		return "", fmt.Errorf("%w: Organization %q", errParentNotReady, orgRef)
	}
	return org.Status.OrgID, nil
}

// resolveProject returns the org and project IDs for the named Project CR.
func (b *base) resolveProject(ctx context.Context, namespace, projectRef string) (orgID, projectID string, err error) {
	var p iamv1alpha1.Project
	if err := b.Get(ctx, types.NamespacedName{Name: projectRef, Namespace: namespace}, &p); err != nil {
		if apierrors.IsNotFound(err) {
			return "", "", fmt.Errorf("%w: Project %q", errParentNotReady, projectRef)
		}
		return "", "", err
	}
	if p.Status.ProjectID == "" || p.Status.OrgID == "" {
		return "", "", fmt.Errorf("%w: Project %q", errParentNotReady, projectRef)
	}
	return p.Status.OrgID, p.Status.ProjectID, nil
}

// handleFinalizerAndDeletion keeps the finalizer in sync with the deletion
// policy and performs remote deletion when the object is being deleted under a
// Delete policy. It returns stop=true when the caller should return immediately
// with the provided result/error.
func (b *base) handleFinalizerAndDeletion(
	ctx context.Context,
	obj client.Object,
	policy iamv1alpha1.DeletionPolicy,
	remoteDelete func(context.Context) error,
) (stop bool, result ctrl.Result, err error) {
	if !obj.GetDeletionTimestamp().IsZero() {
		if controllerutil.ContainsFinalizer(obj, iamv1alpha1.Finalizer) {
			if policy == iamv1alpha1.DeletionPolicyDelete {
				if derr := remoteDelete(ctx); derr != nil {
					return true, ctrl.Result{}, derr
				}
			}
			controllerutil.RemoveFinalizer(obj, iamv1alpha1.Finalizer)
			if uerr := b.Update(ctx, obj); uerr != nil {
				return true, ctrl.Result{}, uerr
			}
		}
		return true, ctrl.Result{}, nil
	}

	switch policy {
	case iamv1alpha1.DeletionPolicyDelete:
		if !controllerutil.ContainsFinalizer(obj, iamv1alpha1.Finalizer) {
			controllerutil.AddFinalizer(obj, iamv1alpha1.Finalizer)
			if uerr := b.Update(ctx, obj); uerr != nil {
				return true, ctrl.Result{}, uerr
			}
			return true, ctrl.Result{Requeue: true}, nil
		}
	default: // Orphan
		if controllerutil.ContainsFinalizer(obj, iamv1alpha1.Finalizer) {
			controllerutil.RemoveFinalizer(obj, iamv1alpha1.Finalizer)
			if uerr := b.Update(ctx, obj); uerr != nil {
				return true, ctrl.Result{}, uerr
			}
			return true, ctrl.Result{Requeue: true}, nil
		}
	}
	return false, ctrl.Result{}, nil
}

// finishStatus persists the object's status and returns a Result. The caller
// is expected to have set ObservedGeneration and the Ready condition already.
// A non-zero requeueAfter (or a non-nil recErr) requeues the object.
func (b *base) finishStatus(ctx context.Context, obj client.Object, requeueAfter time.Duration, recErr error) (ctrl.Result, error) {
	if err := b.Status().Update(ctx, obj); err != nil {
		return ctrl.Result{}, err
	}
	if recErr != nil && requeueAfter == 0 {
		requeueAfter = pendingRequeue
	}
	if requeueAfter > 0 {
		return ctrl.Result{RequeueAfter: requeueAfter}, nil
	}
	return ctrl.Result{}, nil
}

// readyCondition builds a Ready condition.
func readyCondition(status metav1.ConditionStatus, reason, msg string, gen int64) metav1.Condition {
	return metav1.Condition{
		Type:               iamv1alpha1.ConditionReady,
		Status:             status,
		Reason:             reason,
		Message:            msg,
		ObservedGeneration: gen,
	}
}

// setReady records a Ready condition on the given condition slice.
func setReady(conds *[]metav1.Condition, status metav1.ConditionStatus, reason, msg string, gen int64) {
	meta.SetStatusCondition(conds, readyCondition(status, reason, msg, gen))
}

// upsertCredentialsSecret creates or updates a Secret owned by owner with the
// given data, returning its name.
func (b *base) upsertCredentialsSecret(ctx context.Context, owner client.Object, name string, data map[string][]byte) error {
	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: owner.GetNamespace()},
	}
	_, err := controllerutil.CreateOrUpdate(ctx, b.Client, secret, func() error {
		if secret.Data == nil {
			secret.Data = map[string][]byte{}
		}
		for k, v := range data {
			secret.Data[k] = v
		}
		return controllerutil.SetControllerReference(owner, secret, b.Scheme)
	})
	return err
}
