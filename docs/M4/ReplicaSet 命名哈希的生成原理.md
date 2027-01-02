
```bash

"admin@Odys-MacBook-Pro k8s-healer % kubectl -n default delete deployment log-crash-pod

deployment.apps "log-crash-pod" deleted from default namespace

admin@Odys-MacBook-Pro k8s-healer % kubectl -n default get pod

No resources found in default namespace.

admin@Odys-MacBook-Pro k8s-healer % kubectl -n default get deployment

No resources found in default namespace.

admin@Odys-MacBook-Pro k8s-healer % kubectl create deployment log-crash-pod --image=busybox -- /bin/sh -c "echo 'FATAL: failed to connect to mysql at 10.0.0.5:3306' && exit 1"

deployment.apps/log-crash-pod created"

```

怎么这样操作后，没有刷新 Replicaset，还是显示熔断？

## 根因分析

这是因为 K8s 的 ReplicaSet 命名是确定性哈希（pod-template-hash） 生成的，不是随机字符串。

具体原因链条如下：
1. K8s 计算 ReplicaSet 名字的规则是 <Deployment 名>-<Pod 模板哈希>;
2. 删掉 Pod 后，用完全一模一样的命令重新创建了 log-crash-pod （镜像、启动命令、参数一个字都没变），所以算出来的模板哈希完全相同，新 ReplicaSet 依然叫 log-crash-pod-56644cb885；
3. 而集群里的 demo-policy 的 status.records 里还留着刚才那条 targetName: ReplicaSet/log-crash-pod-56644cb885（retryCount: 2），所以控制器一眼认出它，直接接续熔断。

## 解决方案

从代码根治，在 K8s 里，哪怕一个资源删掉后用完全相同的名字重建，API Server 也会给它分配一个全新的全局唯一 UID。把 internal/controller/healpolicy_controller.go 里的 getTargetKey 加上 owner.UID (取前 8 位或完整 UID 均可)：

```go
func getTargetKey(pod *corev1.Pod) string {
	if len(pod.OwnerReference) > 0 {
		owner := pod.OwnerReference[0]
		return fmt.Sprintf("%s/%s/%s", owner.Kind, owner.Name, owner.UID)
	}
	return fmt.Sprintf("Pod/%s/%s", pod.Name, pod.UID)
}
```
