package protocol

import (
	"encoding/json"
	"time"
)

// OperationType identifies an operation on the Agent's allowlist (spec 7.4).
type OperationType string

const (
	OpServerInfo            OperationType = "server.info"
	OpServerMetrics         OperationType = "server.metrics"
	OpDockerInfo            OperationType = "docker.info"
	OpDockerListContainers  OperationType = "docker.list_containers"
	OpContainerLogs         OperationType = "docker.container.logs"
	OpContainerRestart      OperationType = "docker.container.restart"
	OpContainerStop         OperationType = "docker.container.stop"
	OpContainerStart        OperationType = "docker.container.start"
	OpBuildExecute          OperationType = "build.execute"
	OpImagePull             OperationType = "image.pull"
	OpComposeValidate       OperationType = "compose.validate"
	OpComposeDeploy         OperationType = "compose.deploy"
	OpComposeRemove         OperationType = "compose.remove"
	OpDeploymentHealthCheck OperationType = "deployment.health_check"
	OpServiceDeploy         OperationType = "service.deploy"
	OpServiceRetire         OperationType = "service.retire"
	OpContainerRunOneOff    OperationType = "container.run_one_off"
	OpProxyApplyRoutes      OperationType = "proxy.apply_routes"
	OpPolicyDescribe        OperationType = "policy.describe"
)

// OperationStatus is the lifecycle state of an operation (spec 7.5).
type OperationStatus string

const (
	StatusReceived   OperationStatus = "RECEIVED"
	StatusValidating OperationStatus = "VALIDATING"
	StatusAccepted   OperationStatus = "ACCEPTED"
	StatusRunning    OperationStatus = "RUNNING"
	StatusSucceeded  OperationStatus = "SUCCEEDED"
	StatusFailed     OperationStatus = "FAILED"
	StatusCancelled  OperationStatus = "CANCELLED"
)

// Operation is a unit of work sent to an Agent. Duplicates with the same
// OperationID must not execute twice (spec 7.5, 7.6).
type Operation struct {
	OperationID    string          `json:"operation_id"`
	ServerID       string          `json:"server_id"`
	DeploymentID   string          `json:"deployment_id,omitempty"`
	IdempotencyKey string          `json:"idempotency_key"`
	Type           OperationType   `json:"operation_type"`
	TimeoutSeconds int             `json:"timeout_seconds"`
	Payload        json.RawMessage `json:"payload"`
	CreatedAt      time.Time       `json:"created_at"`
}
