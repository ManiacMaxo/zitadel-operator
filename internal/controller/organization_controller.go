package controller

import (
	"context"
	"errors"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"

	iamv1alpha1 "github.com/ManiacMaxo/zitadel-operator/api/v1alpha1"
	"github.com/ManiacMaxo/zitadel-operator/internal/zitadel"
)

// OrganizationReconciler reconciles an Organization with a Zitadel org.
type OrganizationReconciler struct {
	base
}

// +kubebuilder:rbac:groups=iam.zitadel.io,resources=organizations,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=iam.zitadel.io,resources=organizations/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=iam.zitadel.io,resources=organizations/finalizers,verbs=update

func (r *OrganizationReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx)

	var org iamv1alpha1.Organization
	if err := r.Get(ctx, req.NamespacedName, &org); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	zc, err := r.clientFor(ctx, org.Spec.InstanceRef)
	if err != nil {
		// During deletion we may not be able to reach the instance. If the org
		// was never created, just let the finalizer logic run with a no-op.
		if !org.DeletionTimestamp.IsZero() {
			return r.handleDelete(ctx, &org, nil)
		}
		setReady(&org.Status.Conditions, metav1.ConditionFalse, iamv1alpha1.ReasonInstanceNotReady, err.Error(), org.Generation)
		return r.finish(ctx, &org, pendingRequeue, err)
	}

	if !org.DeletionTimestamp.IsZero() {
		return r.handleDelete(ctx, &org, zc)
	}

	stop, res, err := r.handleFinalizerAndDeletion(ctx, &org, org.Spec.DeletionPolicy, func(ctx context.Context) error {
		if org.Status.OrgID == "" {
			return nil
		}
		return zc.DeleteOrganization(ctx, org.Status.OrgID)
	})
	if stop {
		return res, err
	}

	// Ensure the org exists.
	if org.Status.OrgID == "" {
		id, err := zc.CreateOrganization(ctx, org.Spec.DisplayName)
		if err != nil {
			setReady(&org.Status.Conditions, metav1.ConditionFalse, iamv1alpha1.ReasonError, "create org: "+err.Error(), org.Generation)
			return r.finish(ctx, &org, pendingRequeue, err)
		}
		org.Status.OrgID = id
		if err := r.Status().Update(ctx, &org); err != nil {
			return ctrl.Result{}, err
		}
	} else {
		existing, err := zc.GetOrganization(ctx, org.Status.OrgID)
		switch {
		case errors.Is(err, zitadel.ErrNotFound):
			org.Status.OrgID = "" // recreate next reconcile
			_ = r.Status().Update(ctx, &org)
			return ctrl.Result{Requeue: true}, nil
		case err != nil:
			setReady(&org.Status.Conditions, metav1.ConditionFalse, iamv1alpha1.ReasonError, "get org: "+err.Error(), org.Generation)
			return r.finish(ctx, &org, pendingRequeue, err)
		case existing.Name != org.Spec.DisplayName:
			if err := zc.UpdateOrganization(ctx, org.Status.OrgID, org.Spec.DisplayName); err != nil {
				setReady(&org.Status.Conditions, metav1.ConditionFalse, iamv1alpha1.ReasonError, "rename org: "+err.Error(), org.Generation)
				return r.finish(ctx, &org, pendingRequeue, err)
			}
		}
	}

	// Reconcile domains.
	allVerified, err := r.reconcileDomains(ctx, zc, &org)
	if err != nil {
		setReady(&org.Status.Conditions, metav1.ConditionFalse, iamv1alpha1.ReasonError, "domains: "+err.Error(), org.Generation)
		return r.finish(ctx, &org, pendingRequeue, err)
	}

	if !allVerified {
		setReady(&org.Status.Conditions, metav1.ConditionFalse, iamv1alpha1.ReasonPendingDomain,
			"awaiting domain verification (publish the DNS/HTTP challenge in status.domains)", org.Generation)
		logger.Info("organization reconciled; awaiting domain verification", "orgId", org.Status.OrgID)
		return r.finish(ctx, &org, domainRequeue, nil)
	}

	setReady(&org.Status.Conditions, metav1.ConditionTrue, iamv1alpha1.ReasonSynced, "organization synced", org.Generation)
	return r.finish(ctx, &org, 0, nil)
}

// reconcileDomains converges the org's domains with spec and refreshes
// status.Domains. It returns whether every spec domain is verified.
func (r *OrganizationReconciler) reconcileDomains(ctx context.Context, zc zitadel.Client, org *iamv1alpha1.Organization) (bool, error) {
	desired := map[string]bool{}
	for _, d := range org.Spec.Domains {
		desired[d] = true
	}

	current, err := zc.ListOrgDomains(ctx, org.Status.OrgID)
	if err != nil {
		return false, err
	}
	currentByName := map[string]zitadel.OrgDomain{}
	for _, d := range current {
		currentByName[d.Name] = d
	}

	// Add missing desired domains.
	for d := range desired {
		if _, ok := currentByName[d]; !ok {
			if err := zc.AddOrgDomain(ctx, org.Status.OrgID, d); err != nil {
				return false, err
			}
		}
	}

	// Remove previously-managed domains that are no longer desired.
	prevTokens := map[string]iamv1alpha1.DomainStatus{}
	for _, d := range org.Status.Domains {
		prevTokens[d.Name] = d
		if !desired[d.Name] {
			if _, ok := currentByName[d.Name]; ok {
				if err := zc.RemoveOrgDomain(ctx, org.Status.OrgID, d.Name); err != nil {
					return false, err
				}
			}
		}
	}

	// Re-list after add/remove.
	relist := func() error {
		current, err = zc.ListOrgDomains(ctx, org.Status.OrgID)
		if err != nil {
			return err
		}
		currentByName = map[string]zitadel.OrgDomain{}
		for _, d := range current {
			currentByName[d.Name] = d
		}
		return nil
	}
	if err := relist(); err != nil {
		return false, err
	}

	// Set the primary domain once it is verified, then re-list so status
	// reflects the change in the same pass.
	if org.Spec.PrimaryDomain != "" {
		if cur, ok := currentByName[org.Spec.PrimaryDomain]; ok && cur.IsVerified && !cur.IsPrimary {
			if err := zc.SetPrimaryOrgDomain(ctx, org.Status.OrgID, org.Spec.PrimaryDomain); err != nil {
				return false, err
			}
			if err := relist(); err != nil {
				return false, err
			}
		}
	}

	allVerified := true
	var statusDomains []iamv1alpha1.DomainStatus
	for _, d := range org.Spec.Domains {
		cur, ok := currentByName[d]
		if !ok {
			allVerified = false
			continue
		}
		ds := iamv1alpha1.DomainStatus{Name: d, Verified: cur.IsVerified, IsPrimary: cur.IsPrimary}
		if !cur.IsVerified {
			allVerified = false
			// Generate the challenge only once; reuse the persisted token after.
			if prev := prevTokens[d]; prev.ValidationToken != "" {
				ds.ValidationType = prev.ValidationType
				ds.ValidationToken = prev.ValidationToken
			} else {
				val, gerr := zc.GenerateOrgDomainValidation(ctx, org.Status.OrgID, d)
				if gerr != nil {
					return false, gerr
				}
				ds.ValidationType = val.Type
				ds.ValidationToken = val.Token
			}
			// Best-effort: try to validate now in case the record is in place.
			_ = zc.ValidateOrgDomain(ctx, org.Status.OrgID, d)
		}
		statusDomains = append(statusDomains, ds)
	}

	org.Status.Domains = statusDomains
	return allVerified, nil
}

func (r *OrganizationReconciler) handleDelete(ctx context.Context, org *iamv1alpha1.Organization, zc zitadel.Client) (ctrl.Result, error) {
	stop, res, err := r.handleFinalizerAndDeletion(ctx, org, org.Spec.DeletionPolicy, func(ctx context.Context) error {
		if zc == nil || org.Status.OrgID == "" {
			return nil
		}
		return zc.DeleteOrganization(ctx, org.Status.OrgID)
	})
	_ = stop
	return res, err
}

func (r *OrganizationReconciler) finish(ctx context.Context, org *iamv1alpha1.Organization, requeueAfter time.Duration, recErr error) (ctrl.Result, error) {
	org.Status.ObservedGeneration = org.Generation
	if err := r.Status().Update(ctx, org); err != nil {
		return ctrl.Result{}, err
	}
	if recErr != nil || requeueAfter > 0 {
		return ctrl.Result{RequeueAfter: requeueAfter}, nil
	}
	return ctrl.Result{}, nil
}

func (r *OrganizationReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&iamv1alpha1.Organization{}).
		Complete(r)
}
