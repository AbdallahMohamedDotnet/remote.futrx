package daytona

// Status tells any signed-in user whether Daytona sandboxes are available
// and what that user may do with them.
type Status struct {
	Configured bool   `json:"configured"`
	Enabled    bool   `json:"enabled"`
	Reachable  bool   `json:"reachable"`
	Reason     string `json:"reason,omitempty"`
	Can        Can    `json:"can"`
}

// Can lists what the caller may do, from the permission service. It is a
// hint for the interface; every operation checks again.
type Can struct {
	ManageConnection bool `json:"manageConnection"`
	ViewAll          bool `json:"viewAll"`
	ManageAll        bool `json:"manageAll"`
	Create           bool `json:"create"`
	ManageImages     bool `json:"manageImages"`
	ViewUsage        bool `json:"viewUsage"`
}
