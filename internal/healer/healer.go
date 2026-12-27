package healer

import (
	"context"
	"fmt"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// Healer 负责执行具体的自愈动作
type Healer struct {
	Client client.Client
}

// New 创建一个 Healer 实例
func New(c client.Client) *Healer {
	return &Healer{Client: c}
}

// Execute 根据策略动作执行自愈，返回执行结果描述
func (h *Healer) Execute(ctx context.Context, action string, pod *corev1.Pod) (string, error) {
	switch action {
	case "NotifyOnly":
		// 仅告警不干预，直接返回
		return "NotifyOnly", nil

	case "DeletePod":
		// 删除故障 Pod，由上层 Deployment/ReplicaSet 自动拉起新实例
		if err := h.Client.Delete(ctx, pod); err != nil {
			return "", fmt.Errorf("删除 Pod %s/%s 失败: %w", pod.Namespace, pod.Name, err)
		}
		return "DeletePod", nil

	default:
		return "", fmt.Errorf("不支持的自愈动作：%s", action)
	}
}
