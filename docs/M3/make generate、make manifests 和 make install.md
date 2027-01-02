把这三个命令拆开看，什么时候该跑，什么时候不用跑：

1. **make generate**: 扫描 `api/v1alpha1/*_types.go`，重新生产 zz_generated.deepcopy.go（深拷贝代码）；
2. **make manifests**: 扫描代码里 +kubebuilder:... 注释，生成两类 YAML 文件：
	1. config/crd/ 下的 CRD 定义文件（来自api/目录）
	2. config/rbac/ 下的 权限清单（来自 controller/ 里的 +kubebuilder:rbac 注释）
3. **make install**: 把生成的 CRD YAML 提交给 K8s API Server，让集群认识新的字段。

其中  **make generate** 的原因是：`runtime.Object` 有深拷贝需求：

```go
type Object interface {
	GetObjectKind() schema.ObjectKind
	DeepCopyObject() Object // <- 必须实现
}
```

因此 `make generate` 保证 `zz_generated.deepcopy.go` 始终是当前 `_types.go` 的忠实函数：编译期字段/类型对得上，运行期每个字段都被正确深拷贝、不共享内存。改了类型就必须重生产，否则轻则编译失败，重则静默别名 bug。