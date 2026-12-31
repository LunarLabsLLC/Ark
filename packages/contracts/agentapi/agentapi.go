package agentapi

import "time"

const (
	Enroll  = "/agent/v1/enroll"
	Renew   = "/agent/v1/renew"
	Orders  = "/agent/v1/orders"
	Reports = "/agent/v1/reports"

	LongestWait = 50 * time.Second
	LargestBody = 256 << 10
	MostReports = 50
	MostSystems = 200
	LongestPath = 1000
	LongestType = 100

	HighestNumber = 1 << 53
)

const InventoryScan = "inventory.scan"

var OrderKinds = []string{InventoryScan}

const (
	Started = "agent.started"
	Done    = "order.done"
	Refused = "order.refused"
	Failed  = "order.failed"
)

var ReportKinds = []string{Started, Done, Refused, Failed}

const (
	IsolationComplete    = "complete"
	IsolationClosed      = "closed"
	IsolationUnavailable = "unavailable"
	IsolationFailed      = "failed"

	QueueFull = "queue_full"
	DiskFull  = "disk_full"

	PolicyMissing = "policy_missing"
	PolicyOpen    = "policy_open"
	PolicyInvalid = "policy_invalid"
)

var (
	Isolations     = []string{IsolationComplete, IsolationClosed, IsolationUnavailable, IsolationFailed}
	Problems       = []string{"", QueueFull, DiskFull}
	PolicyProblems = []string{"", PolicyMissing, PolicyOpen, PolicyInvalid}
)

type Enrollment struct {
	Agent              string `json:"agent"`
	Token              string `json:"token"`
	CertificateRequest string `json:"certificate_request"`
	Connection         string `json:"connection"`
}

type Enrolled struct {
	Certificate string `json:"certificate"`
	LastOrder   int64  `json:"last_order"`
	LastReport  int64  `json:"last_report"`
}

type Renewal struct {
	CertificateRequest string `json:"certificate_request"`
}

type Renewed struct {
	Certificate string `json:"certificate"`
}

type Order struct {
	Number int64  `json:"number"`
	Kind   string `json:"kind"`
}

type OrderList struct {
	Orders []Order `json:"orders"`
}

type Batch struct {
	Heartbeat Heartbeat `json:"heartbeat"`
	Reports   []Report  `json:"reports"`
}

type Received struct {
	LastReport int64 `json:"last_report"`
}

type Heartbeat struct {
	Version        string `json:"version"`
	Platform       string `json:"platform"`
	Isolation      string `json:"isolation"`
	Problem        string `json:"problem"`
	WaitingReports int    `json:"waiting_reports"`
	LostReports    int64  `json:"lost_reports"`
	Policy         Policy `json:"policy"`
}

type Policy struct {
	Problem       string   `json:"problem"`
	AllowedOrders []string `json:"allowed_orders"`
}

type Report struct {
	Number    int64      `json:"number"`
	Kind      string     `json:"kind"`
	At        time.Time  `json:"at"`
	Order     int64      `json:"order,omitzero"`
	Reason    string     `json:"reason,omitzero"`
	Inventory *Inventory `json:"inventory,omitzero"`
}

type Inventory struct {
	FileSystems       []FileSystem `json:"file_systems"`
	MoreFileSystems   bool         `json:"more_file_systems"`
	Databases         []string     `json:"databases"`
	ContainerRuntimes []string     `json:"container_runtimes"`
}

type FileSystem struct {
	Path string `json:"path"`
	Type string `json:"type"`
	Size *int64 `json:"size"`
	Used *int64 `json:"used"`
}
