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

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	healerv1alpha1 "github.com/Odysseus-cyber/k8s-healer/api/v1alpha1"
)

// detectPodFault 检查 Pod 的所有容器状态，返回命中的故障类型；正常则返回空字符串
func detectPodFault(pod *corev1.Pod) string {
	for _, cs := range pod.Status.ContainerStatuses {
		if cs.State.Waiting != nil {
			// 1. 检查正在等待启动的异常（如 CrashLoopBackOff, ImagePullBackOff）
			switch cs.State.Waiting.Reason {
			case "CrashLoopBackOff":
				return "CrashLoopBackOff"
			case "ImagePullBackOff", "ErrImagePull":
				return "ImagePullBackOff"
			}
		}

		// 2. 检查当前或上一次终止的原因（如 OOMKilled）
		if cs.State.Terminated != nil && cs.State.Terminated.Reason == "OOMKilled" {
			return "OOMKilled"
		}

		if cs.LastTerminationState.Terminated != nil && cs.LastTerminationState.Terminated.Reason == "OOMKilled" {
			return "OOMKilled"
		}
	}
	return ""
}

// containsFault 判断检测到的故障是否在策略配置的 FaultTypes 列表中
func containsFault(faultTypes []string, target string) bool {
	for _, ft := range faultTypes {
		if ft == target {
			return true
		}
	}
	return false
}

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

	var policy healerv1alpha1.HealPolicy
	if err := r.Get(ctx, req.NamespacedName, &policy); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	if !policy.Spec.Enabled {
		logger.Info("策略未启用，跳过巡检", "policy", policy.Name)
		return ctrl.Result{}, nil
	}

	var podList corev1.PodList
	if err := r.List(ctx, &podList, client.InNamespace(req.Namespace)); err != nil {
		logger.Error(err, "获取 Pod 列表失败")
		return ctrl.Result{}, err
	}

	for i := range podList.Items {
		pod := &podList.Items[i]

		if !pod.DeletionTimestamp.IsZero() {
			continue
		}

		fault := detectPodFault(pod)
		if fault != "" && containsFault(policy.Spec.FaultTypes, fault) {
			logger.Info("捕获到异常 Pod!",
				"policy", policy.Name,
				"pod", pod.Name,
				"fault", fault,
				"plannedAction", policy.Spec.Action,
			)
		}
	}
	return ctrl.Result{}, nil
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
