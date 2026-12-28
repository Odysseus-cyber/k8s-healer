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

	healerv1alpha1 "github.com/Odysseus-cyber/k8s-healer/api/v1alpha1"
	"github.com/Odysseus-cyber/k8s-healer/internal/healer"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
)

var _ = Describe("HealPolicy Controller", func() {
	const (
		policyName = "test-heal-policy"
		podName    = "test-crash-pod"
		namespace  = "default"
	)

	ctx := context.Background()
	policyKey := types.NamespacedName{Name: policyName, Namespace: namespace}
	podKey := types.NamespacedName{Name: podName, Namespace: namespace}

	AfterEach(func() {
		// 每个用例结束后清理测试资源
		policy := &healerv1alpha1.HealPolicy{}
		if err := k8sClient.Get(ctx, podKey, policy); err == nil {
			controllerutil.RemoveFinalizer(policy, healPolicyFinalizer)
			_ = k8sClient.Update(ctx, policy)
			_ = k8sClient.Delete(ctx, policy)
		}
		pod := &corev1.Pod{}
		if err := k8sClient.Get(ctx, podKey, pod); err == nil {
			_ = k8sClient.Delete(ctx, pod)
		}
	})

	It("应该自动添加 Finalizer、删除 CrashLoopBackOff Pod 并更新 Status", func() {
		// 创建一个 HealPolicy
		policy := &healerv1alpha1.HealPolicy{
			ObjectMeta: metav1.ObjectMeta{
				Name:      policyName,
				Namespace: namespace,
			},
			Spec: healerv1alpha1.HealPolicySpec{
				Enabled:         true,
				FaultTypes:      []string{"CrashLoopBackOff"},
				Action:          "DeletePod",
				CooldownSeconds: 20,
				MaxRetries:      2,
			},
		}
		Expect(k8sClient.Create(ctx, policy)).To(Succeed())

		// 创建一个模拟的 CrashLoopBackOff Pod（先创建，再更新它的 Status）
		pod := &corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{
				Name:      podName,
				Namespace: namespace,
			},
			Spec: corev1.PodSpec{
				Containers: []corev1.Container{
					{Name: "app", Image: "busybox"},
				},
			},
		}
		Expect(k8sClient.Create(ctx, pod)).To(Succeed())

		pod.Status.ContainerStatuses = []corev1.ContainerStatus{
			{
				Name: "app",
				State: corev1.ContainerState{
					Waiting: &corev1.ContainerStateWaiting{Reason: "CrashLoopBackOff"},
				},
			},
		}
		Expect(k8sClient.Status().Update(ctx, pod)).To(Succeed())

		// 初始化被测试的 Reconciler （不注入 Collector 和 Notifier, 专注测核心状态机与自愈）
		reconciler := &HealPolicyReconciler{
			Client: k8sClient,
			Scheme: k8sClient.Scheme(),
			Healer: healer.New(k8sClient),
		}

		// 第一次 Reconcile: 应该贴上 Finalizer
		_, err := reconciler.Reconcile(ctx, reconcile.Request{NamespacedName: policyKey})
		Expect(err).NotTo(HaveOccurred())

		updatePolicy := &healerv1alpha1.HealPolicy{}
		Expect(k8sClient.Get(ctx, policyKey, updatePolicy)).To(Succeed())
		Expect(controllerutil.ContainsFinalizer(updatePolicy, healPolicyFinalizer)).To(BeTrue())

		// 第二次 Reconcile：应该识别故障、删掉 Pod 并把 TotalHealedCount 更新为 1
		_, err = reconciler.Reconcile(ctx, reconcile.Request{NamespacedName: policyKey})
		Expect(err).NotTo(HaveOccurred())

		// 验证 Pod 已被删除
		checkPod := &corev1.Pod{}
		err = k8sClient.Get(ctx, podKey, checkPod)
		Expect(apierrors.IsNotFound(err)).To(BeTrue())

		// 验证 Status 已持久化记录
		Expect(k8sClient.Get(ctx, policyKey, updatePolicy)).To(Succeed())
		Expect(updatePolicy.Status.TotalHealedCount).To(Equal(int64(1)))
		Expect(updatePolicy.Status.Records).To(HaveLen(1))
	})
})
