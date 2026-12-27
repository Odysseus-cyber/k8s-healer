package healer

import (
	"context"
	"fmt"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

type Healer struct {
	Client client.Client
}

func New(c client.Client) *Healer {
	return &Healer{Client: c}
}

func (h *Healer) Execute(ctx context.Context, action string, pod *corev1.Pod) (string, error) {
	switch action {
	case "NotifyOnly":
		return "NotifyOnly", nil

	case "DeletePod":
		if err := h.Client.Delete(ctx, pod); err != nil {
			return "", fmt.Errorf("删除 Pod %s/%s 失败: %w", pod.Namespace, pod.Name, err)
		}
		return "DeletePod", nil

	default:
		return "", fmt.Errorf("不支持的自愈动作：%s", action)
	}
}
