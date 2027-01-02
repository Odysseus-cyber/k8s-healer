
```go
type PodPhase string  
  
// These are the valid statuses of pods.  
const (  
    // PodPending means the pod has been accepted by the system, but one or more of the containers    
    // has not been started. This includes time before being bound to a node, as well as time spent    
    // pulling images onto the host.    
    PodPending PodPhase = "Pending"  
    // PodRunning means the pod has been bound to a node and all of the containers have been started.    
    // At least one container is still running or is in the process of being restarted.    
    PodRunning PodPhase = "Running"  
    // PodSucceeded means that all containers in the pod have voluntarily terminated    
    // with a container exit code of 0, and the system is not going to restart any of these containers.    
    PodSucceeded PodPhase = "Succeeded"  
    // PodFailed means that all containers in the pod have terminated, and at least one container has    
    // terminated in a failure (exited with a non-zero exit code or was stopped by the system).    
    PodFailed PodPhase = "Failed"  
    // PodUnknown means that for some reason the state of the pod could not be obtained, typically due    
    // to an error in communicating with the host of the pod.    
    // Deprecated: It isn't being set since 2015 (74da3b14b0c0f658b3bb8d2def5094686d0e9095)    
    PodUnknown PodPhase = "Unknown"  
)
```

## Pod Phase

Pod 本质就五种Phase：(Pending -> Running -> Succeeded/Failed) / (Unknown)
与该状态密切相关的是 Container 的 3 种 Status State：

```go
type ContainerStatusStateAttr string  
  
var (  
    // ContainerStatusStateTerminated is the container has terminated.    ContainerStatusStateTerminated 
    ContainerStatusStateAttr = "terminated"  
    // ContainerStatusStateRunning is the container is running.    ContainerStatusStateRunning 
    ContainerStatusStateAttr = "running"  
    // ContainerStatusStateWaiting is the container is waiting.    ContainerStatusStateWaiting 
    ContainerStatusStateAttr = "waiting"  
)
```

## ContainerStatusReason

排查应该 Focus 在 Container 的 9 种 Status Reason 上

```go
type ContainerStatusReasonAttr string  
  
var (  
    // ContainerStatusReasonContainerCreating is the container is being created.    
    ContainerStatusReasonContainerCreating ContainerStatusReasonAttr = "ContainerCreating"  
    // ContainerStatusReasonCrashLoopBackOff is the container is in a crash loop    
    // back off state.    
    ContainerStatusReasonCrashLoopBackOff ContainerStatusReasonAttr = "CrashLoopBackOff"  
    // ContainerStatusReasonCreateContainerConfigError is the there was an error    
    // creating the container configuration.    
    ContainerStatusReasonCreateContainerConfigError ContainerStatusReasonAttr = "CreateContainerConfigError"  
    // ContainerStatusReasonErrImagePull is the there was an error pulling the    
    // container image.    
    ContainerStatusReasonErrImagePull ContainerStatusReasonAttr = "ErrImagePull"  
    // ContainerStatusReasonImagePullBackOff is the container image pull is in back    
    // off state.    
    ContainerStatusReasonImagePullBackOff ContainerStatusReasonAttr = "ImagePullBackOff"  
    // ContainerStatusReasonOomKilled is the container was killed due to out of    
    // memory.    
    ContainerStatusReasonOomKilled ContainerStatusReasonAttr = "OOMKilled"  
    // ContainerStatusReasonCompleted is the container has completed execution.    
    ContainerStatusReasonCompleted ContainerStatusReasonAttr = "Completed"  
    // ContainerStatusReasonError is the there was an error with the container.    
    ContainerStatusReasonError ContainerStatusReasonAttr = "Error"  
    // ContainerStatusReasonContainerCannotRun is the container cannot run.    ContainerStatusReasonContainerCannotRun 
    ContainerStatusReasonAttr = "ContainerCannotRun"  
)
```