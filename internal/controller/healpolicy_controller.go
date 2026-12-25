/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package controller

import (
	"context"
	"fmt"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	healerv1alpha1 "github.com/Odysseus-cyber/k8s-healer/api/v1alpha1"
)

// HealPolicyReconciler reconciles a HealPolicy object
type HealPolicyReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

func (r *HealPolicyReconciler) findPoliciesForPod(ctx context.Context, obj client.Object) []reconcile.Request {
	logger := log.FromContext(ctx)

	// 1. 查出和该 Pod 在同一 Namespace 下的所有 []HealPolicy
	var policyList healerv1alpha1.HealPolicyList
	if err := r.List(ctx, &policyList, client.InNamespace(obj.GetNamespace())); err != nil {
		logger.Error(err, "查询同 Namespace 下的 HealPolicy 失败", "pod", obj.GetName())
		return nil
	}

	// 2. 把每个 HealPolicy 转换成 reconcile.Request (由 Namespace 和 Name 构成)
	requests := make([]reconcile.Request, 0, len(policyList.Items))
	for _, policy := range policyList.Items {
		requests = append(requests, reconcile.Request{
			NamespacedName: types.NamespacedName{
				Name:      policy.Name,
				Namespace: policy.Namespace,
			},
		})
	}
	return requests

}

// +kubebuilder:rbac:groups="",resources=pods,verbs=list;watch
// +kubebuilder:rbac:groups=healer.ops.io,resources=healpolicies,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=healer.ops.io,resources=healpolicies/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=healer.ops.io,resources=healpolicies/finalizers,verbs=update

// Reconcile records whether the policy's namespace contains failed Pods.
func (r *HealPolicyReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx)
	logger.Info("触发 Reconcile", "namespace", req.Namespace, "name", req.Name)

	var policy healerv1alpha1.HealPolicy
	if err := r.Get(ctx, req.NamespacedName, &policy); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	if !policy.DeletionTimestamp.IsZero() {
		return ctrl.Result{}, nil
	}

	var pods corev1.PodList
	if err := r.List(ctx, &pods, client.InNamespace(policy.Namespace)); err != nil {
		return ctrl.Result{}, err
	}
	failed := 0
	for i := range pods.Items {
		if pods.Items[i].Status.Phase == corev1.PodFailed {
			failed++
		}
	}

	condition := metav1.Condition{
		Type:               "PodsFailed",
		Status:             metav1.ConditionFalse,
		Reason:             "NoFailedPods",
		Message:            "No Pods in the namespace are in the Failed phase",
		ObservedGeneration: policy.Generation,
	}
	if failed > 0 {
		condition.Status = metav1.ConditionTrue
		condition.Reason = "FailedPodsFound"
		condition.Message = fmt.Sprintf("Pods in the Failed phase: %d", failed)
	}
	if !meta.SetStatusCondition(&policy.Status.Conditions, condition) {
		return ctrl.Result{}, nil
	}
	return ctrl.Result{}, client.IgnoreNotFound(r.Status().Update(ctx, &policy))
}

// SetupWithManager sets up the controller with the Manager.
func (r *HealPolicyReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&healerv1alpha1.HealPolicy{}).
		// 监听集群里的 Pod，变动时调用上面的映射函数
		Watches(
			&corev1.Pod{},
			handler.EnqueueRequestsFromMapFunc(r.findPoliciesForPod),
		).
		Complete(r)
}
