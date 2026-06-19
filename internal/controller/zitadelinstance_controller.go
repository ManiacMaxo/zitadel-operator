package controller

import (
	"context"
	"errors"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"

	iamv1alpha1 "github.com/ManiacMaxo/zitadel-operator/api/v1alpha1"
	"github.com/ManiacMaxo/zitadel-operator/internal/zitadel"
)

// ZitadelInstanceReconciler validates connectivity to a Zitadel instance.
type ZitadelInstanceReconciler struct {
	base
}

// +kubebuilder:rbac:groups=iam.zitadel.io,resources=zitadelinstances,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=iam.zitadel.io,resources=zitadelinstances/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=iam.zitadel.io,resources=zitadelinstances/finalizers,verbs=update
// +kubebuilder:rbac:groups="",resources=secrets,verbs=get;list;watch;create;update;patch;delete

func (r *ZitadelInstanceReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx)

	var inst iamv1alpha1.ZitadelInstance
	if err := r.Get(ctx, req.NamespacedName, &inst); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	zc, err := r.clientFor(ctx, inst.Name)
	if err != nil {
		setReady(&inst.Status.Conditions, metav1.ConditionFalse, iamv1alpha1.ReasonError,
			"build client: "+err.Error(), inst.Generation)
		return r.finish(ctx, &inst, err)
	}

	// Prove auth + connectivity with one cheap RPC. A NotFound for a bogus org
	// id means the call reached Zitadel and authenticated successfully.
	if _, err := zc.GetOrganization(ctx, "0"); err != nil && !errors.Is(err, zitadel.ErrNotFound) {
		setReady(&inst.Status.Conditions, metav1.ConditionFalse, iamv1alpha1.ReasonError,
			"connect: "+err.Error(), inst.Generation)
		logger.Error(err, "instance not reachable", "instance", inst.Name)
		return r.finish(ctx, &inst, err)
	}

	setReady(&inst.Status.Conditions, metav1.ConditionTrue, iamv1alpha1.ReasonSynced,
		"authenticated and reachable", inst.Generation)
	return r.finish(ctx, &inst, nil)
}

func (r *ZitadelInstanceReconciler) finish(ctx context.Context, inst *iamv1alpha1.ZitadelInstance, recErr error) (ctrl.Result, error) {
	inst.Status.ObservedGeneration = inst.Generation
	if err := r.Status().Update(ctx, inst); err != nil {
		return ctrl.Result{}, err
	}
	if recErr != nil {
		return ctrl.Result{RequeueAfter: pendingRequeue}, nil
	}
	return ctrl.Result{}, nil
}

func (r *ZitadelInstanceReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&iamv1alpha1.ZitadelInstance{}).
		Complete(r)
}
