package service

import (
	"context"
	"encoding/json"
	"fmt"
)

// RemoteHost is a machine a project's commands run on instead of this
// server, reached over SSH. User may carry an access token and PrivateKey is
// a secret, so neither is ever printed, logged, or encoded: String,
// GoString, and MarshalJSON leave them out. A struct that holds a RemoteHost
// in an unexported field is still printed by fmt field by field, so do not
// format such a struct.
type RemoteHost struct {
	// Address is the host name or IP address to connect to, and Port its
	// SSH port.
	Address string
	Port    int
	// User is the SSH user name. It may contain an access token.
	User string
	// HostKeys are the machine's pinned public keys, each "type base64".
	// The connection is refused unless the machine presents one of them.
	HostKeys []string
	// PrivateKey is the PEM of the key the machine accepts, or empty when
	// the user name alone signs in.
	PrivateKey []byte
	// UserHome and Workspace are absolute paths on the machine: the home of
	// the user the commands run as and the project's working folder.
	UserHome  string
	Workspace string
	// SendSecrets says the project's secrets may be sent to the machine as
	// environment variables. They are withheld unless it is set.
	SendSecrets bool
	// Release ends the resolver’s lease after command and connection cleanup, even on failure.
	Release func()
}

// RemoteHostResolver says where a project's conversation runs when that is a
// machine other than this server's project container. RemoteHost returns
// nil and no error when the conversation runs in the project's container as
// usual, and an error when the machine it should use cannot be found or used,
// which fails the run rather than falling back to the container. A request
// with Remote set must get a machine: no machine is ErrRemoteRequired.
type RemoteHostResolver interface {
	RemoteHost(ctx context.Context, request ProjectPreparationRequest) (*RemoteHost, error)
}

// String describes the host by its address and port only.
func (h RemoteHost) String() string {
	return fmt.Sprintf("remote host %s:%d", h.Address, h.Port)
}

// GoString describes the host by its address and port only, so %#v is as
// safe as %v.
func (h RemoteHost) GoString() string {
	return h.String()
}

// MarshalJSON encodes the host without its user and private key.
func (h RemoteHost) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Address   string   `json:"address"`
		Port      int      `json:"port"`
		HostKeys  []string `json:"hostKeys"`
		UserHome  string   `json:"userHome"`
		Workspace string   `json:"workspace"`
	}{h.Address, h.Port, h.HostKeys, h.UserHome, h.Workspace})
}
