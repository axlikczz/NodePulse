// Package protocol defines the messages exchanged between agent and server.
package protocol

// Host describes a machine; it is sent once after the agent connects.
type Host struct {
	Hostname     string `json:"hostname"`
	OS           string `json:"os"`
	Kernel       string `json:"kernel"`
	Arch         string `json:"arch"`
	Model        string `json:"model"`
	Cores        int    `json:"cores"`
	AgentVersion string `json:"agentVersion"`
	Docker       bool   `json:"docker"`
	Control      bool   `json:"control"`
}

type Disk struct {
	Mount string `json:"mount"`
	Used  uint64 `json:"used"`
	Total uint64 `json:"total"`
}

// Metrics is one sample. Rx and Tx are rates in bytes per second.
type Metrics struct {
	TS        int64    `json:"ts"`
	CPU       float64  `json:"cpu"`
	Load1     float64  `json:"load1"`
	MemUsed   uint64   `json:"memUsed"`
	MemTotal  uint64   `json:"memTotal"`
	SwapUsed  uint64   `json:"swapUsed"`
	SwapTotal uint64   `json:"swapTotal"`
	Disks     []Disk   `json:"disks"`
	Rx        float64  `json:"rx"`
	Tx        float64  `json:"tx"`
	Uptime    int64    `json:"uptime"`
	Temp      *float64 `json:"temp"`
}

type Container struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Image     string   `json:"image"`
	State     string   `json:"state"`
	Health    string   `json:"health"`
	Ports     []string `json:"ports"`
	CPU       float64  `json:"cpu"`
	MemUsed   uint64   `json:"memUsed"`
	MemLimit  uint64   `json:"memLimit"`
	Protected bool     `json:"protected"`
}

// Message types.
const (
	TypeHello      = "hello"
	TypeMetrics    = "metrics"
	TypeContainers = "containers"
	TypeCommand    = "command"
	TypeResult     = "result"
)

type Message struct {
	Type       string      `json:"type"`
	Host       *Host       `json:"host,omitempty"`
	Metrics    *Metrics    `json:"metrics,omitempty"`
	Containers []Container `json:"containers,omitempty"`
	Command    *Command    `json:"command,omitempty"`
	Result     *Result     `json:"result,omitempty"`
}

type Command struct {
	ID        string `json:"id"`
	Action    string `json:"action"`
	Container string `json:"container"`
}

type Result struct {
	ID    string `json:"id"`
	Error string `json:"error"`
}

// ValidAction reports whether a container action is supported.
func ValidAction(a string) bool { return a == "start" || a == "stop" || a == "restart" }
