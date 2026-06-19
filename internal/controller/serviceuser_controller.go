package controller

import (
	"context"
	"errors"
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	iamv1alpha1 "github.com/ManiacMaxo/zitadel-operator/api/v1alpha1"
	"github.com/ManiacMaxo/zitadel-operator/internal/zitadel"
)

// ServiceUserReconciler reconciles a ServiceUser with a Zitadel machine user.
type ServiceUserReconciler struct {
	base
}

// +kubebuilder:rbac:groups=iam.zitadel.io,resources=serviceusers,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=iam.zitadel.io,resources=serviceusers/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=iam.zitadel.io,resources=serviceusers/finalizers,verbs=update

func (r *ServiceUserReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var su iamv1alpha1.ServiceUser
	if err := r.Get(ctx, req.NamespacedName, &su); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	zc, cerr := r.clientFor(ctx, su.Spec.InstanceRef)

	stop, res, err := r.handleFinalizerAndDeletion(ctx, &su, su.Spec.DeletionPolicy, func(ctx context.Context) error {
		if cerr != nil || su.Status.UserID == "" {
			return nil
		}
		return zc.DeleteUser(ctx, su.Status.OrgID, su.Status.UserID)
	})
	if stop {
		return res, err
	}

	if cerr != nil {
		return r.fail(ctx, &su, iamv1alpha1.ReasonInstanceNotReady, cerr)
	}

	orgID, perr := r.resolveOrgID(ctx, su.Namespace, su.Spec.OrganizationRef)
	if perr != nil {
		reason := iamv1alpha1.ReasonError
		if errors.Is(perr, errParentNotReady) {
			reason = iamv1alpha1.ReasonParentNotReady
		}
		return r.fail(ctx, &su, reason, perr)
	}
	su.Status.OrgID = orgID

	// Ensure the machine user exists.
	if su.Status.UserID == "" {
		id, err := zc.CreateMachineUser(ctx, orgID, zitadel.MachineUserInput{
			UserName:        su.Spec.UserName,
			Name:            su.Spec.Name,
			Description:     su.Spec.Description,
			AccessTokenType: string(su.Spec.AccessTokenType),
		})
		if err != nil {
			return r.fail(ctx, &su, iamv1alpha1.ReasonError, fmt.Errorf("create machine user: %w", err))
		}
		su.Status.UserID = id
		if err := r.Status().Update(ctx, &su); err != nil {
			return ctrl.Result{}, err
		}
	} else {
		_, err := zc.GetMachineUser(ctx, orgID, su.Status.UserID)
		switch {
		case errors.Is(err, zitadel.ErrNotFound):
			su.Status.UserID = ""
			su.Status.KeyID = ""
			su.Status.TokenID = ""
			_ = r.Status().Update(ctx, &su)
			return ctrl.Result{Requeue: true}, nil
		case err != nil:
			return r.fail(ctx, &su, iamv1alpha1.ReasonError, fmt.Errorf("get machine user: %w", err))
		}
	}

	// Generate a machine key once, if requested.
	if su.Spec.Key != nil && su.Spec.Key.Enabled && su.Status.KeyID == "" {
		key, err := zc.AddMachineKey(ctx, orgID, su.Status.UserID, timePtr(su.Spec.Key.ExpirationDate))
		if err != nil {
			return r.fail(ctx, &su, iamv1alpha1.ReasonError, fmt.Errorf("add machine key: %w", err))
		}
		if err := r.upsertCredentialsSecret(ctx, &su, r.credentialsSecretName(&su), map[string][]byte{"key.json": key.KeyData}); err != nil {
			return r.fail(ctx, &su, iamv1alpha1.ReasonError, fmt.Errorf("write key secret: %w", err))
		}
		su.Status.KeyID = key.KeyID
		su.Status.CredentialsSecretName = r.credentialsSecretName(&su)
		if err := r.Status().Update(ctx, &su); err != nil {
			return ctrl.Result{}, err
		}
	}

	// Generate a PAT once, if requested.
	if su.Spec.PAT != nil && su.Spec.PAT.Enabled && su.Status.TokenID == "" {
		pat, err := zc.AddPersonalAccessToken(ctx, orgID, su.Status.UserID, timePtr(su.Spec.PAT.ExpirationDate))
		if err != nil {
			return r.fail(ctx, &su, iamv1alpha1.ReasonError, fmt.Errorf("add personal access token: %w", err))
		}
		if err := r.upsertCredentialsSecret(ctx, &su, r.credentialsSecretName(&su), map[string][]byte{"token": []byte(pat.Token)}); err != nil {
			return r.fail(ctx, &su, iamv1alpha1.ReasonError, fmt.Errorf("write token secret: %w", err))
		}
		su.Status.TokenID = pat.TokenID
		su.Status.CredentialsSecretName = r.credentialsSecretName(&su)
		if err := r.Status().Update(ctx, &su); err != nil {
			return ctrl.Result{}, err
		}
	}

	setReady(&su.Status.Conditions, metav1.ConditionTrue, iamv1alpha1.ReasonSynced, "service user synced", su.Generation)
	su.Status.ObservedGeneration = su.Generation
	return r.finishStatus(ctx, &su, 0, nil)
}

func (r *ServiceUserReconciler) fail(ctx context.Context, su *iamv1alpha1.ServiceUser, reason string, err error) (ctrl.Result, error) {
	setReady(&su.Status.Conditions, metav1.ConditionFalse, reason, err.Error(), su.Generation)
	su.Status.ObservedGeneration = su.Generation
	return r.finishStatus(ctx, su, pendingRequeue, err)
}

func (r *ServiceUserReconciler) credentialsSecretName(su *iamv1alpha1.ServiceUser) string {
	if su.Spec.CredentialsSecretName != "" {
		return su.Spec.CredentialsSecretName
	}
	return su.Name + "-credentials"
}

func timePtr(t *metav1.Time) *time.Time {
	if t == nil {
		return nil
	}
	tt := t.Time
	return &tt
}

func (r *ServiceUserReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&iamv1alpha1.ServiceUser{}).
		Owns(&corev1.Secret{}).
		Complete(r)
}
