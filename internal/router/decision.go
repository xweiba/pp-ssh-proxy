package router

import (
	"time"

	"ssh-proxy/internal/models"
)

// Config controls the smart router runtime behavior.
type Config struct {
	Mode                    string
	DirectFirstWindow       time.Duration
	DirectFirstMaxWindow    time.Duration
	BackgroundProbeEnabled  bool
	BackgroundProbeAllNodes bool
	QuickProbeCount         int
	GlobalProbeConcurrency  int
	DomainProbeConcurrency  int
	DomainProbeCooldown     time.Duration
	NodeCooldown            time.Duration
	DecisionTraceEnabled    bool
	LoadBalanceEnabled      bool
	LoadBalanceWindow       time.Duration
	LoadBalancePenalty      time.Duration
	SpeedProbeMinBytes      int64
	RuleGroups              []models.RouteRuleGroup
}

func DefaultConfig() Config {
	return Config{
		Mode:                    "best_experience",
		DirectFirstWindow:       300 * time.Millisecond,
		DirectFirstMaxWindow:    500 * time.Millisecond,
		BackgroundProbeEnabled:  true,
		BackgroundProbeAllNodes: true,
		QuickProbeCount:         10,
		GlobalProbeConcurrency:  8,
		DomainProbeConcurrency:  2,
		DomainProbeCooldown:     10 * time.Minute,
		NodeCooldown:            60 * time.Minute,
		DecisionTraceEnabled:    true,
		LoadBalanceEnabled:      true,
		LoadBalanceWindow:       30 * time.Minute,
		LoadBalancePenalty:      250 * time.Millisecond,
		SpeedProbeMinBytes:      50 * 1024,
	}
}

func ConfigFromModel(m models.SmartRoutingConfig) Config {
	cfg := DefaultConfig()
	if m.Mode != "" {
		cfg.Mode = m.Mode
	}
	if m.DirectFirstWindowMs > 0 {
		cfg.DirectFirstWindow = time.Duration(m.DirectFirstWindowMs) * time.Millisecond
	}
	if m.DirectFirstMaxWindowMs > 0 {
		cfg.DirectFirstMaxWindow = time.Duration(m.DirectFirstMaxWindowMs) * time.Millisecond
	}
	if cfg.DirectFirstWindow > cfg.DirectFirstMaxWindow {
		cfg.DirectFirstWindow = cfg.DirectFirstMaxWindow
	}
	cfg.BackgroundProbeEnabled = m.BackgroundProbeEnabled
	cfg.BackgroundProbeAllNodes = m.BackgroundProbeAllNodes
	if m.QuickProbeCount > 0 {
		cfg.QuickProbeCount = m.QuickProbeCount
	}
	if m.GlobalProbeConcurrency > 0 {
		cfg.GlobalProbeConcurrency = m.GlobalProbeConcurrency
	}
	if m.DomainProbeCooldownMinutes > 0 {
		cfg.DomainProbeCooldown = time.Duration(m.DomainProbeCooldownMinutes) * time.Minute
	}
	if m.NodeCooldownMinutes > 0 {
		cfg.NodeCooldown = time.Duration(m.NodeCooldownMinutes) * time.Minute
	}
	cfg.DecisionTraceEnabled = m.DecisionTraceEnabled
	cfg.LoadBalanceEnabled = m.LoadBalanceEnabled
	if m.LoadBalanceWindowMinutes > 0 {
		cfg.LoadBalanceWindow = time.Duration(m.LoadBalanceWindowMinutes) * time.Minute
	}
	if m.LoadBalancePenaltyMs > 0 {
		cfg.LoadBalancePenalty = time.Duration(m.LoadBalancePenaltyMs) * time.Millisecond
	}
	return cfg
}

// DecisionTrace is the per-request route graph payload used by logs/API/UI.
type DecisionTrace struct {
	SessionID       string               `json:"sessionId"`
	Target          string               `json:"target"`
	Domain          string               `json:"domain"`
	DomainKey       string               `json:"domainKey"`
	StartedAt       time.Time            `json:"startedAt"`
	UpdatedAt       time.Time            `json:"updatedAt"`
	FinishedAt      *time.Time           `json:"finishedAt,omitempty"`
	DecisionMode    string               `json:"decisionMode"`
	FinalPath       string               `json:"finalPath"`
	SelectedNode    string               `json:"selectedNode"`
	SelectedName    string               `json:"selectedName"`
	SelectedReason  string               `json:"selectedReason"`
	DataStatus      string               `json:"dataStatus,omitempty"`
	HTTPStatus      int                  `json:"httpStatus,omitempty"`
	BytesIn         int64                `json:"bytesIn,omitempty"`
	BytesOut        int64                `json:"bytesOut,omitempty"`
	SessionDuration time.Duration        `json:"sessionDuration,omitempty"`
	DirectResult    *PathResult          `json:"directResult,omitempty"`
	ProxyResult     *PathResult          `json:"proxyResult,omitempty"`
	BackgroundProbe *ProbeTrace          `json:"backgroundProbe,omitempty"`
	DecisionSteps   []DecisionStep       `json:"decisionSteps"`
	SkippedNodes    []SkippedNode        `json:"skippedNodes"`
	DomainPolicy    []NodeHealthSnapshot `json:"domainPolicy"`
}

type PathResult struct {
	Path            string        `json:"path"`
	CandidateSource string        `json:"candidateSource,omitempty"`
	NodeID          string        `json:"nodeId,omitempty"`
	NodeName        string        `json:"nodeName,omitempty"`
	Protocol        string        `json:"protocol,omitempty"`
	Status          string        `json:"status"`
	Latency         time.Duration `json:"latency"`
	Error           string        `json:"error,omitempty"`
}

type DecisionStep struct {
	At       time.Time `json:"at"`
	Stage    string    `json:"stage"`
	Message  string    `json:"message"`
	NodeID   string    `json:"nodeId,omitempty"`
	NodeName string    `json:"nodeName,omitempty"`
	Path     string    `json:"path,omitempty"`
	Status   string    `json:"status,omitempty"`
	Error    string    `json:"error,omitempty"`
}

type SkippedNode struct {
	NodeID        string     `json:"nodeId"`
	NodeName      string     `json:"nodeName"`
	Protocol      string     `json:"protocol"`
	Reason        string     `json:"reason"`
	CooldownUntil *time.Time `json:"cooldownUntil,omitempty"`
	LastError     string     `json:"lastError,omitempty"`
}

type ProbeTrace struct {
	BatchID        string            `json:"batchId"`
	Status         string            `json:"status"`
	NodeCount      int               `json:"nodeCount"`
	CompletedCount int               `json:"completedCount"`
	FailedCount    int               `json:"failedCount,omitempty"`
	LastError      string            `json:"lastError,omitempty"`
	BestNode       string            `json:"bestNode,omitempty"`
	BestName       string            `json:"bestName,omitempty"`
	BestLatency    time.Duration     `json:"bestLatency,omitempty"`
	BestSpeedMbps  float64           `json:"bestSpeedMbps,omitempty"`
	StartedAt      time.Time         `json:"startedAt"`
	UpdatedAt      time.Time         `json:"updatedAt"`
	Nodes          []ProbeNodeResult `json:"nodes,omitempty"`
}

type ProbeNodeResult struct {
	NodeID        string        `json:"nodeId"`
	NodeName      string        `json:"nodeName"`
	Protocol      string        `json:"protocol"`
	Status        string        `json:"status"`
	Latency       time.Duration `json:"latency,omitempty"`
	SpeedMbps     float64       `json:"speedMbps,omitempty"`
	DownloadBytes int64         `json:"downloadBytes,omitempty"`
	Error         string        `json:"error,omitempty"`
	StartedAt     *time.Time    `json:"startedAt,omitempty"`
	FinishedAt    *time.Time    `json:"finishedAt,omitempty"`
}

type NodeHealthSnapshot struct {
	DomainKey     string     `json:"domainKey"`
	NodeID        string     `json:"nodeId"`
	NodeName      string     `json:"nodeName"`
	Protocol      string     `json:"protocol"`
	Status        string     `json:"status"`
	CooldownUntil *time.Time `json:"cooldownUntil,omitempty"`
	LastError     string     `json:"lastError,omitempty"`
	FailCount     int        `json:"failCount"`
	LastLatencyMs int64      `json:"lastLatencyMs"`
	LastSpeedMbps float64    `json:"lastSpeedMbps,omitempty"`
	LastSuccessAt *time.Time `json:"lastSuccessAt,omitempty"`
	LastFailureAt *time.Time `json:"lastFailureAt,omitempty"`
}
