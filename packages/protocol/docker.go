package protocol

import "time"

// Payloads and results of the read-only Docker operations. They carry only
// what the dashboard shows: never container environment variables, which
// often hold secrets.

// DockerInfo is the result of docker.info.
type DockerInfo struct {
	ServerVersion     string `json:"server_version"`
	APIVersion        string `json:"api_version"`
	OperatingSystem   string `json:"operating_system"`
	KernelVersion     string `json:"kernel_version"`
	Architecture      string `json:"architecture"`
	CPUs              int    `json:"cpus"`
	MemoryBytes       int64  `json:"memory_bytes"`
	StorageDriver     string `json:"storage_driver"`
	CgroupVersion     string `json:"cgroup_version"`
	Containers        int    `json:"containers"`
	ContainersRunning int    `json:"containers_running"`
	ContainersPaused  int    `json:"containers_paused"`
	ContainersStopped int    `json:"containers_stopped"`
	Images            int    `json:"images"`
	ComposeVersion    string `json:"compose_version,omitempty"`
}

// ListContainersRequest is the payload of docker.list_containers.
type ListContainersRequest struct {
	// All includes stopped containers.
	All bool `json:"all"`
}

// ContainerSummary describes one container.
type ContainerSummary struct {
	ID             string            `json:"id"`
	Name           string            `json:"name"`
	Image          string            `json:"image"`
	ImageID        string            `json:"image_id"`
	Command        string            `json:"command"`
	State          string            `json:"state"`  // created, running, paused, restarting, removing, exited, dead
	Status         string            `json:"status"` // e.g. "Up 3 hours (healthy)"
	CreatedAt      time.Time         `json:"created_at"`
	Ports          []ContainerPort   `json:"ports"`
	Networks       []string          `json:"networks"`
	ComposeProject string            `json:"compose_project,omitempty"`
	ComposeService string            `json:"compose_service,omitempty"`
	Labels         map[string]string `json:"labels,omitempty"`
}

// ContainerPort is a port of a container, published or not.
type ContainerPort struct {
	PrivatePort int    `json:"private_port"`
	PublicPort  int    `json:"public_port,omitempty"`
	IP          string `json:"ip,omitempty"`
	Type        string `json:"type"`
}

// ListContainersResult is the result of docker.list_containers.
type ListContainersResult struct {
	Containers []ContainerSummary `json:"containers"`
}

// ContainerLogsRequest is the payload of docker.container.logs.
type ContainerLogsRequest struct {
	// Container is a container ID (or unique prefix) or name.
	Container string `json:"container"`
	// Tail is the number of most recent lines, 1 to MaxLogLines.
	Tail int `json:"tail"`
	// Since, when set, returns only lines after this time.
	Since *time.Time `json:"since,omitempty"`
}

// Log limits keep a result inside one WebSocket message (MaxMessageBytes).
const (
	MaxLogLines     = 2000
	MaxLogBytes     = 512 << 10
	MaxLogLineBytes = 8 << 10
)

// LogLine is one line of container output.
type LogLine struct {
	Stream string    `json:"stream"` // stdout or stderr
	Time   time.Time `json:"time"`
	Text   string    `json:"text"`
}

// ContainerLogsResult is the result of docker.container.logs.
type ContainerLogsResult struct {
	Lines []LogLine `json:"lines"`
	// Truncated reports that lines were dropped to respect MaxLogBytes.
	Truncated bool `json:"truncated"`
}

// NetworkSummary describes one Docker network.
type NetworkSummary struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Driver     string    `json:"driver"`
	Scope      string    `json:"scope"`
	Internal   bool      `json:"internal"`
	Attachable bool      `json:"attachable"`
	Subnets    []string  `json:"subnets"`
	Containers []string  `json:"containers"` // names of attached containers
	CreatedAt  time.Time `json:"created_at"`
}

// ListNetworksResult is the result of docker.list_networks.
type ListNetworksResult struct {
	Networks []NetworkSummary `json:"networks"`
}
