/*
Copyright 2026.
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
	"time"

	"github.com/Odysseus-cyber/k8s-healer/internal/collector"
	"github.com/Odysseus-cyber/k8s-healer/internal/healer"
	"github.com/Odysseus-cyber/k8s-healer/internal/metrics"
	"github.com/Odysseus-cyber/k8s-healer/internal/notifier"
	"github.com/prometheus/client_golang/prometheus"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	healerv1alpha1 "github.com/Odysseus-cyber/k8s-healer/api/v1alpha1"
)

// detectPodFault 检查 Pod 的所有容器状态，返回命中的故障类型；正常则返回空字符串
func detectPodFault(pod *corev1.Pod) (string, string) {
	for _, cs := range pod.Status.ContainerStatuses {
		if cs.State.Waiting != nil {
			// 1. 检查正在等待启动的异常（如 CrashLoopBackOff, ImagePullBackOff）
			switch cs.State.Waiting.Reason {
			case "CrashLoopBackOff":
				return "CrashLoopBackOff", cs.Name
			case "ImagePullBackOff", "ErrImagePull":
				return "ImagePullBackOff", cs.Name
			}
		}

		// 2. 检查当前或上一次终止的原因（如 OOMKilled）
		if cs.State.Terminated != nil && cs.State.Terminated.Reason == "OOMKilled" {
			return "OOMKilled", cs.Name
		}

		if cs.LastTerminationState.Terminated != nil && cs.LastTerminationState.Terminated.Reason == "OOMKilled" {
			return "OOMKilled", cs.Name
		}
	}
	return "", ""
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

func getTargetKey(pod *corev1.Pod) string {
	if len(pod.OwnerReferences) > 0 {
		owner := pod.OwnerReferences[0]
		// 加上 UID，确保删掉重建的同名 ReplicaSet 不会被旧熔断记录误伤
		return fmt.Sprintf("%s/%s/%s", owner.Kind, owner.Name, owner.UID)
	}
	return fmt.Sprintf("Pod/%s/%s", pod.Name, pod.UID)
}

// checkRateLimit 检查目标 Pod 是否允许被处理
// 返回值：allowed（是否允许）、reason（跳过的原因）
func checkRateLimit(policy *healerv1alpha1.HealPolicy, targetKey string, now time.Time) (bool, string) {
	cooldown := time.Duration(policy.Spec.CooldownSeconds) * time.Second
	if cooldown <= 0 {
		cooldown = 60 * time.Second
	}
	maxRetries := policy.Spec.MaxRetries
	if maxRetries < 0 {
		maxRetries = 3
	}
	// 1. 检查是否达到最大重试次数（熔断）
	for _, rec := range policy.Status.Records {
		if rec.TargetName != targetKey {
			continue
		}
		if rec.RetryCount >= maxRetries {
			return false, "max_retries"
		}
		// 2. 检查是否在冷却窗口内（防抖）
		elapsed := now.Sub(rec.LastHealTime.Time)
		if elapsed < cooldown {
			return false, "cooldown"
		}
	}
	return true, ""
}

// updateHealRecord 在内存中的 policy.Status 里记录本次处理
func updateHealRecord(policy *healerv1alpha1.HealPolicy, targetKey string, fault string, now time.Time) {
	policy.Status.TotalHealedCount++

	for i := range policy.Status.Records {
		if policy.Status.Records[i].TargetName == targetKey {
			policy.Status.Records[i].FaultType = fault
			policy.Status.Records[i].RetryCount++
			policy.Status.Records[i].LastHealTime = metav1.NewTime(now)
			return
		}
	}

	// 如果是第一次遇到这个故障 Pod，追加一条新记录
	policy.Status.Records = append(policy.Status.Records, healerv1alpha1.TargetHealRecord{
		TargetName:   targetKey,
		FaultType:    fault,
		RetryCount:   1,
		LastHealTime: metav1.NewTime(now),
	})

}

const healPolicyFinalizer = "healer.ops.io/finalizer"

// HealPolicyReconciler reconciles a HealPolicy object
type HealPolicyReconciler struct {
	client.Client
	Scheme    *runtime.Scheme
	Healer    *healer.Healer
	Collector *collector.Collector
	Notifier  notifier.Notifier
	Analyzer  notifier.Analyzer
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

// +kubebuilder:rbac:groups="",resources=pods,verbs=get;list;watch;delete
// +kubebuilder:rbac:groups="",resources=pods/log,verbs=get
// +kubebuilder:rbac:groups="",resources=events,verbs=get;list;watch
// +kubebuilder:rbac:groups=healer.ops.io,resources=healpolicies,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=healer.ops.io,resources=healpolicies/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=healer.ops.io,resources=healpolicies/finalizers,verbs=update

// Reconcile records whether the policy's namespace contains failed Pods.
func (r *HealPolicyReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx)

	// 获取触发本次 Reconcile 的 HealPolicy
	var policy healerv1alpha1.HealPolicy
	if err := r.Get(ctx, req.NamespacedName, &policy); err != nil {
		// 如果策略已经被删除了，直接忽略，不要报错重试
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	// 处理 Finalizer 生命周期
	if policy.DeletionTimestamp.IsZero() {
		// 资源未被删除：如果还没有贴封条，先贴上封条并更新
		if !controllerutil.ContainsFinalizer(&policy, healPolicyFinalizer) {
			controllerutil.AddFinalizer(&policy, healPolicyFinalizer)
			if err := r.Update(ctx, &policy); err != nil {
				logger.Error(err, "添加 Finalizer 失败")
				return ctrl.Result{}, err
			}
			// Update 会立刻触发下一次 Reconcile, 这里直接返回即可
			return ctrl.Result{}, nil
		}
	} else {
		// 资源正在被删除 （DeletionTimestamp 不为空）
		if controllerutil.ContainsFinalizer(&policy, healPolicyFinalizer) {
			// 执行删除前的优雅清理（例如打印审计日志、未来可在这里清理 Prometheus 指标或发下线通知）
			logger.Info(
				"正在执行 HealPolicy 删除前清理",
				"policy", policy.Name,
				"totalHealedCount", policy.Status.TotalHealedCount,
			)
			metrics.HealActionTotal.DeletePartialMatch(prometheus.Labels{
				"policy":    policy.Name,
				"namespace": policy.Namespace,
			})
			metrics.HealSkippedTotal.DeletePartialMatch(prometheus.Labels{
				"policy":    policy.Name,
				"namespace": policy.Namespace,
			})

			// 清理完成，撕掉封条
			controllerutil.RemoveFinalizer(&policy, healPolicyFinalizer)
			if err := r.Update(ctx, &policy); err != nil {
				logger.Error(err, "移除 Finalizer 失败")
				return ctrl.Result{}, err
			}
			logger.Info("Finalizer 已移除，资源将由 K8s 彻底删除", "policy", policy.Name)

		}
		// 正在删除的资源不再继续巡检 Pod
		return ctrl.Result{}, nil
	}

	// 如果策略总开关关闭，直接跳过
	if !policy.Spec.Enabled {
		logger.Info("策略未启用，跳过巡检", "policy", policy.Name)
		return ctrl.Result{}, nil
	}

	// 查出同 Namespace 下的所有 Pod
	var podList corev1.PodList
	if err := r.List(ctx, &podList, client.InNamespace(req.Namespace)); err != nil {
		logger.Error(err, "获取 Pod 列表失败")
		return ctrl.Result{}, err
	}

	// 遍历巡检，找出命中策略的异常 Pod
	now := time.Now()
	statusChanged := false

	for i := range podList.Items {
		pod := &podList.Items[i]

		// 正在删除中的 Pod 不处理
		if !pod.DeletionTimestamp.IsZero() {
			continue
		}

		fault, containerName := detectPodFault(pod)
		if fault == "" || !containsFault(policy.Spec.FaultTypes, fault) {
			continue
		}

		targetKey := getTargetKey(pod)

		// 检查防抖冷却与最大重试次数
		allowed, reason := checkRateLimit(&policy, targetKey, now)
		if !allowed {
			logger.Info(
				"跳过异常 Pod",
				"pod", pod.Name,
				"container", containerName,
				"fault", fault,
				"reason", reason,
			)
			metrics.HealSkippedTotal.WithLabelValues(policy.Name, policy.Namespace, reason).Inc()
			continue
		}

		// 先采集故障现场（必须在删 Pod 之前）
		var evidence *collector.Evidence
		if r.Collector != nil {
			var err error
			evidence, err = r.Collector.Collect(ctx, pod, containerName, 50)
			if err != nil {
				logger.Error(err, "采集故障现场出错", "pod", pod.Name, "container", containerName)
			} else {
				logger.Info(
					"已采集故障现场",
					"pod", pod.Name,
					"container", containerName,
					"eventCount", len(evidence.Events),
					"logs", evidence.Logs,
					"events", evidence.Events,
				)
			}
		}

		// 真正执行自愈动作
		result, err := r.Healer.Execute(ctx, policy.Spec.Action, pod)
		if err != nil {
			logger.Error(err, "自愈执行失败", "pod", pod.Name, "container", containerName, "action", policy.Spec.Action)
			metrics.HealActionTotal.WithLabelValues(policy.Name, policy.Namespace, fault, policy.Spec.Action, "error").Inc()
			continue
		}

		logger.Info(
			"自愈执行成功",
			"policy", policy.Name,
			"pod", pod.Name,
			"container", containerName,
			"targetKey", targetKey,
			"fault", fault,
			"result", result,
		)
		metrics.HealActionTotal.WithLabelValues(policy.Name, policy.Namespace, fault, policy.Spec.Action, "success").Inc()

		// 拼装诊断报告并推送告警（告警失败不影响后续更新 Status）
		report := &notifier.Report{
			PolicyName:    policy.Name,
			Namespace:     policy.Namespace,
			PodName:       pod.Name,
			ContainerName: containerName,
			TargetKey:     targetKey,
			FaultType:     fault,
			ActionResult:  result,
			Timestamp:     now,
		}

		if evidence != nil {
			report.Logs = evidence.Logs
			report.Events = evidence.Events
		}

		// 只要开启了大模型摘要，无论是否配置 Webhook 都执行分析并打印日志
		if policy.Spec.EnableLLMSummary && r.Analyzer != nil {
			if summary, err := r.Analyzer.Summarize(ctx, report); err != nil {
				logger.Error(err, "生成大模型摘要失败，降级跳过", "pod", pod.Name, "container", containerName)
			} else {
				report.LLMSummary = summary
				logger.Info("AI 根因分析完成", "pod", pod.Name, "container", containerName, "summary", summary)
			}
		}

		// 如果配置了 Webhook，再推送完整报告（告警失败不影响更新 Status）
		if policy.Spec.WebhookURL != "" && r.Notifier != nil {
			if err := r.Notifier.Send(ctx, policy.Spec.WebhookURL, report); err != nil {
				logger.Error(err, "发送 Webhook 告警失败", "url", policy.Spec.WebhookURL)
			} else {
				logger.Info("告警报告已推送成功", "url", policy.Spec.WebhookURL, "pod", pod.Name, "container", containerName)
			}
		}

		// 更新内存中的 Status 记录
		updateHealRecord(&policy, targetKey, fault, now)
		statusChanged = true
	}

	// 只有状态发生变化时，才向 API Server 提交 Status 更新（注意要用 r.Status().Update）
	if statusChanged {
		if err := r.Status().Update(ctx, &policy); err != nil {
			logger.Error(err, "更新 HealPolicy Status 失败")
			return ctrl.Result{}, err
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
