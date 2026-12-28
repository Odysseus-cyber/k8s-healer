package collector

import (
	"bytes"
	"context"
	"fmt"
	"io"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

// Evidence 封装采集到的故障现场数据 （M5 发告警/喂大模型直接用这个结构体）
type Evidence struct {
	Logs   string
	Events []string
}

// Collector 负责采集故障 Pod 的日志与事件
type Collector struct {
	Clientset kubernetes.Interface
}

// New 创建一个 Collector 实例
func New(clientset kubernetes.Interface) *Collector {
	return &Collector{Clientset: clientset}
}

// Collect 采集制定 Pod 的末尾日志和相关 K8s Events
func (c *Collector) Collect(ctx context.Context, pod *corev1.Pod, containerName string, tailLines int64) (*Evidence, error) {
	if tailLines <= 0 {
		tailLines = 50
	}

	// 仅在外部未传容器名时兜底取第一个容器，同时方便日志报错展示具体容器名
	targetContainer := containerName
	if targetContainer == "" && len(pod.Spec.Containers) > 0 {
		targetContainer = pod.Spec.Containers[0].Name
	}

	ev := &Evidence{}

	// 采集容器日志（优先拉取上一次崩溃的容器日志，失败则降级拉取当前日志）
	logs, err := c.fetchPodLogs(ctx, pod, targetContainer, tailLines, true)
	if err != nil || logs == "" {
		logs, err = c.fetchPodLogs(ctx, pod, targetContainer, tailLines, false)
		if err != nil {
			ev.Logs = fmt.Sprintf("(容器 %s 日志采集失败：%v", targetContainer, err)
		} else {
			ev.Logs = logs
		}
	} else {
		ev.Logs = logs
	}

	// 采集该 Pod 相关的 K8s Events
	events, err := c.fetchPodEvents(ctx, pod)
	if err != nil {
		ev.Events = []string{fmt.Sprintf("(事件采集失败): %v", err)}
	} else {
		ev.Events = events
	}

	return ev, nil
}

func (c *Collector) fetchPodLogs(ctx context.Context, pod *corev1.Pod, containerName string, tailLines int64, previous bool) (string, error) {
	opts := &corev1.PodLogOptions{
		TailLines: &tailLines,
		Previous:  previous,
	}

	if containerName != "" {
		opts.Container = containerName
	}

	req := c.Clientset.CoreV1().Pods(pod.Namespace).GetLogs(pod.Name, opts)
	stream, err := req.Stream(ctx)
	if err != nil {
		return "", err
	}
	defer stream.Close()

	var buf bytes.Buffer
	if _, err := io.Copy(&buf, stream); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func (c *Collector) fetchPodEvents(ctx context.Context, pod *corev1.Pod) ([]string, error) {
	fieldSelector := fmt.Sprintf("involvedObject.name=%s,involvedObject.kind=Pod", pod.Name)
	eventList, err := c.Clientset.CoreV1().Events(pod.Namespace).List(ctx, metav1.ListOptions{
		FieldSelector: fieldSelector,
	})
	if err != nil {
		return nil, err
	}

	var results []string
	for _, e := range eventList.Items {
		results = append(results, fmt.Sprintf("[%s] %s: %s", e.Type, e.Reason, e.Message))
	}
	return results, nil
}
