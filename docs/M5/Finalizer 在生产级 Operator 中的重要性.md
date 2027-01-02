
## 根因分析

默认情况下，执行 kubectl delete healpolicy demo-policy 后，etcd 会立刻抹掉这条记录，控制器根本来不及做任何善后（比如释放外部资源、清理监控指标标签、或者发一条“策略已下线”的审计告警）。

Finalizer 的核心机制只有 3 句话：
1. 资源刚创建时，控制器给它的 metadata.finalizers 贴上一张 “防删封条”（如 healer.ops.io/finalizer ）；
2. 当用户执行 kubectl delete 时，K8s 不会立刻删掉它，而是给它打上删除时间戳（DeletionTImestamp），进入 Terminating 状态并触发一次 Reconcile；
3. 控制器在 Reconcile 里看到 DeletionTimestamp 不为空，执行完清理逻辑后，撕掉封条（移除 Finalizer）并 Update，K8s 才会真正把它从 etcd 删除。

（小知识：如果以后在开发时不小心在控制器没启动的情况下删了带 Finalizer 的资源，它会一直卡在 Terminating 状态——这是正常现象，启动控制器或者手动 kubectl patch 清空 finalizers 即可解除。）