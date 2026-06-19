package controller

import (
	"context"
	"errors"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	iamv1alpha1 "github.com/ManiacMaxo/zitadel-operator/api/v1alpha1"
	"github.com/ManiacMaxo/zitadel-operator/internal/zitadel"
)

// ProjectReconciler reconciles a Project with a Zitadel project.
type ProjectReconciler struct {
	base
}

// +kubebuilder:rbac:groups=iam.zitadel.io,resources=projects,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=iam.zitadel.io,resources=projects/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=iam.zitadel.io,resources=projects/finalizers,verbs=update

func (r *ProjectReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var proj iamv1alpha1.Project
	if err := r.Get(ctx, req.NamespacedName, &proj); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	zc, cerr := r.clientFor(ctx, proj.Spec.InstanceRef)

	stop, res, err := r.handleFinalizerAndDeletion(ctx, &proj, proj.Spec.DeletionPolicy, func(ctx context.Context) error {
		if cerr != nil || proj.Status.ProjectID == "" {
			return nil
		}
		return zc.DeleteProject(ctx, proj.Status.OrgID, proj.Status.ProjectID)
	})
	if stop {
		return res, err
	}

	if cerr != nil {
		setReady(&proj.Status.Conditions, metav1.ConditionFalse, iamv1alpha1.ReasonInstanceNotReady, cerr.Error(), proj.Generation)
		proj.Status.ObservedGeneration = proj.Generation
		return r.finishStatus(ctx, &proj, pendingRequeue, cerr)
	}

	orgID, perr := r.resolveOrgID(ctx, proj.Namespace, proj.Spec.OrganizationRef)
	if perr != nil {
		reason := iamv1alpha1.ReasonError
		if errors.Is(perr, errParentNotReady) {
			reason = iamv1alpha1.ReasonParentNotReady
		}
		setReady(&proj.Status.Conditions, metav1.ConditionFalse, reason, perr.Error(), proj.Generation)
		proj.Status.ObservedGeneration = proj.Generation
		return r.finishStatus(ctx, &proj, pendingRequeue, perr)
	}
	proj.Status.OrgID = orgID

	input := zitadel.ProjectInput{
		Name:            proj.Spec.Name,
		RoleAssertion:   proj.Spec.RoleAssertion,
		RoleCheck:       proj.Spec.RoleCheck,
		HasProjectCheck: proj.Spec.HasProjectCheck,
	}

	if proj.Status.ProjectID == "" {
		id, err := zc.CreateProject(ctx, orgID, input)
		if err != nil {
			setReady(&proj.Status.Conditions, metav1.ConditionFalse, iamv1alpha1.ReasonError, "create project: "+err.Error(), proj.Generation)
			proj.Status.ObservedGeneration = proj.Generation
			return r.finishStatus(ctx, &proj, pendingRequeue, err)
		}
		proj.Status.ProjectID = id
		if err := r.Status().Update(ctx, &proj); err != nil {
			return ctrl.Result{}, err
		}
	} else {
		_, err := zc.GetProject(ctx, orgID, proj.Status.ProjectID)
		switch {
		case errors.Is(err, zitadel.ErrNotFound):
			proj.Status.ProjectID = ""
			_ = r.Status().Update(ctx, &proj)
			return ctrl.Result{Requeue: true}, nil
		case err != nil:
			setReady(&proj.Status.Conditions, metav1.ConditionFalse, iamv1alpha1.ReasonError, "get project: "+err.Error(), proj.Generation)
			proj.Status.ObservedGeneration = proj.Generation
			return r.finishStatus(ctx, &proj, pendingRequeue, err)
		default:
			if err := zc.UpdateProject(ctx, orgID, proj.Status.ProjectID, input); err != nil {
				setReady(&proj.Status.Conditions, metav1.ConditionFalse, iamv1alpha1.ReasonError, "update project: "+err.Error(), proj.Generation)
				proj.Status.ObservedGeneration = proj.Generation
				return r.finishStatus(ctx, &proj, pendingRequeue, err)
			}
		}
	}

	setReady(&proj.Status.Conditions, metav1.ConditionTrue, iamv1alpha1.ReasonSynced, "project synced", proj.Generation)
	proj.Status.ObservedGeneration = proj.Generation
	return r.finishStatus(ctx, &proj, 0, nil)
}

func (r *ProjectReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&iamv1alpha1.Project{}).
		Complete(r)
}
