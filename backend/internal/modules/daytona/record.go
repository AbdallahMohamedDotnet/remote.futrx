package daytona

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strconv"
)

// State is everything Remote keeps about its sandboxes, in state.json. It
// survives the connection being removed.
type State struct {
	Version int `json:"version"`
	// InstanceID identifies this Remote installation. It is created once and
	// labels every sandbox the installation creates.
	InstanceID string `json:"instanceId"`
	// OwnerSalt makes the owner label an opaque hash, not a guessable one.
	OwnerSalt []byte   `json:"ownerSalt"`
	Limits    Limits   `json:"limits"`
	Records   []Record `json:"records"`
	// ModelKeys remembers the model keys given to Daytona, never the keys.
	ModelKeys []ModelKey `json:"modelKeys"`
	// HostKeys holds the SSH host keys of the gateways Daytona named.
	HostKeys []HostKey `json:"hostKeys"`
}

// Record is the ledger entry of one sandbox. The ledger, not Daytona's
// labels, is the authority on who owns a sandbox: anyone holding the Daytona
// key can edit labels.
type Record struct {
	ChatID string `json:"chatId,omitempty"`
	// ID is random. It is the sandbox's futrx.request label and the base of
	// the idempotency key sent to Daytona.
	ID string `json:"id"`
	// DaytonaID is empty until Daytona confirms the sandbox.
	DaytonaID        string `json:"daytonaId,omitempty"`
	DaytonaProjectID string `json:"daytonaProjectId"`
	// OwnerEmail is empty for a sandbox found in Daytona that Remote did
	// not create a record for.
	OwnerEmail        string `json:"ownerEmail,omitempty"`
	OwnerRegisteredAt int64  `json:"ownerRegisteredAt,omitempty"`
	ProjectID         string `json:"projectId,omitempty"`
	Name              string `json:"name"`
	// IdempotencyKey and RequestHash identify the caller's request, so a
	// retry gets the same sandbox and a different request is refused.
	IdempotencyKey string `json:"idempotencyKey,omitempty"`
	RequestHash    string `json:"requestHash,omitempty"`
	// Spec is everything needed to replay the identical create.
	Spec      Spec  `json:"spec"`
	CreatedAt int64 `json:"createdAt"`
	// DeletingAt is when Daytona accepted a delete, or zero.
	DeletingAt int64 `json:"deletingAt,omitempty"`
}

// Spec is the resolved shape of a sandbox at creation: what Daytona is asked
// for, with the image resolved to its ID and the network policy as limits
// set it then.
type Spec struct {
	Image       string        `json:"image,omitempty"`
	CPU         float64       `json:"cpu"`
	MemoryGiB   int           `json:"memoryGiB"`
	DiskGiB     int           `json:"diskGiB"`
	IdleMinutes int           `json:"idleMinutes"`
	Network     NetworkPolicy `json:"network"`
}

// CreateInput is a request to create a sandbox, as the API receives it.
type CreateInput struct {
	ChatID      string  `json:"-"`
	Name        string  `json:"name"`
	Image       string  `json:"image"`
	CPU         float64 `json:"cpu"`
	MemoryGiB   int     `json:"memoryGiB"`
	DiskGiB     int     `json:"diskGiB"`
	IdleMinutes int     `json:"idleMinutes"`
	ProjectID   string  `json:"projectId"`
}

// Clone returns a copy of s that shares nothing with it.
func (s State) Clone() State {
	s.OwnerSalt = append([]byte(nil), s.OwnerSalt...)
	s.Limits = s.Limits.Clone()
	records := make([]Record, len(s.Records))
	for i, record := range s.Records {
		record.Spec.Network.AllowDomains = append([]string{}, record.Spec.Network.AllowDomains...)
		record.Spec.Network.AllowCIDRs = append([]string{}, record.Spec.Network.AllowCIDRs...)
		records[i] = record
	}
	s.Records = records
	s.ModelKeys = append([]ModelKey{}, s.ModelKeys...)
	s.HostKeys = append([]HostKey{}, s.HostKeys...)
	return s
}

// ModelKeyInfos reports both providers' keys for the Daytona project in use,
// anthropic first. Keys written to another project do not count.
func (s State) ModelKeyInfos(projectID string) []ModelKeyInfo {
	infos := make([]ModelKeyInfo, 0, len(Providers()))
	for _, provider := range Providers() {
		info := ModelKeyInfo{Provider: provider}
		for _, key := range s.ModelKeys {
			if key.Provider == provider && key.DaytonaProjectID == projectID && projectID != "" && !key.Unconfirmed {
				info.KeySet, info.KeyHint, info.UpdatedAt = true, key.KeyHint, key.UpdatedAt
			}
		}
		infos = append(infos, info)
	}
	return infos
}

// WithModelKey returns the state with key saved in place of any key of the
// same provider and Daytona project. Keys of other projects are kept.
func (s State) WithModelKey(key ModelKey) State {
	s = s.WithoutModelKey(key.DaytonaProjectID, key.Provider)
	s.ModelKeys = append(s.ModelKeys, key)
	return s
}

// WithoutModelKey returns the state without the provider's key of the Daytona
// project. Keys of other projects are kept.
func (s State) WithoutModelKey(projectID, provider string) State {
	kept := make([]ModelKey, 0, len(s.ModelKeys))
	for _, key := range s.ModelKeys {
		if key.Provider != provider || key.DaytonaProjectID != projectID {
			kept = append(kept, key)
		}
	}
	s.ModelKeys = kept
	return s
}

// HostKeyInfos describes the host keys of the Daytona address in use. Keys
// seen at another address do not count. The list is never nil.
func (s State) HostKeyInfos(apiURL string) []HostKeyInfo {
	infos := []HostKeyInfo{}
	for _, key := range s.HostKeys {
		if key.APIURL == apiURL {
			infos = append(infos, key.Info())
		}
	}
	return infos
}

// HostKey returns the host key of the gateway at host and port, for the
// Daytona address, and whether there is one.
func (s State) HostKey(apiURL, host string, port int) (HostKey, bool) {
	for _, key := range s.HostKeys {
		if key.APIURL == apiURL && key.Host == host && key.Port == port {
			return key, true
		}
	}
	return HostKey{}, false
}

// WithSeenHostKey returns the state with key recorded as the one the gateway
// presented at time at, adding the gateway when it is new. A confirmed key is
// never changed by it.
func (s State) WithSeenHostKey(apiURL, host string, port int, key string, at int64) State {
	s.HostKeys = slices.Clone(s.HostKeys)
	for i := range s.HostKeys {
		if s.HostKeys[i].APIURL == apiURL && s.HostKeys[i].Host == host && s.HostKeys[i].Port == port {
			s.HostKeys[i].Seen, s.HostKeys[i].SeenAt = key, at
			return s
		}
	}
	s.HostKeys = append(s.HostKeys, HostKey{APIURL: apiURL, Host: host, Port: port, Seen: key, SeenAt: at})
	return s
}

// WithConfirmedHostKey returns the state with the key the gateway presented
// last confirmed at time at. A gateway that is not in the state is not added.
func (s State) WithConfirmedHostKey(apiURL, host string, port int, at int64) State {
	s.HostKeys = slices.Clone(s.HostKeys)
	for i := range s.HostKeys {
		if s.HostKeys[i].APIURL == apiURL && s.HostKeys[i].Host == host && s.HostKeys[i].Port == port {
			s.HostKeys[i].Confirmed, s.HostKeys[i].ConfirmedAt = s.HostKeys[i].Seen, at
		}
	}
	return s
}

// Bound returns the record of the Daytona sandbox with this identifier in the
// Daytona project in use, or nil. Records of other projects are ignored. The
// result points into s.
func (s State) Bound(projectID, daytonaID string) *Record {
	for i := range s.Records {
		if s.Records[i].DaytonaID == daytonaID && s.Records[i].DaytonaProjectID == projectID {
			return &s.Records[i]
		}
	}
	return nil
}

// InProject returns the records of the Daytona project in use.
func (s State) InProject(projectID string) []Record {
	records := []Record{}
	for _, record := range s.Records {
		if record.DaytonaProjectID == projectID {
			records = append(records, record)
		}
	}
	return records
}

// OwnerLabel is the opaque value of the futrx.owner-id label for a user: a
// keyed hash of the email and registration time, so a user who was removed
// and invited again is a different owner.
func (s State) OwnerLabel(email string, registeredAt int64) string {
	mac := hmac.New(sha256.New, s.OwnerSalt)
	mac.Write([]byte(email))
	mac.Write([]byte{0})
	mac.Write([]byte(strconv.FormatInt(registeredAt, 10)))
	return hex.EncodeToString(mac.Sum(nil))[:OwnerLabelLength]
}

// OwnedBy reports whether the user with this email and registration time
// owns the sandbox: the same address registered at the same moment.
func (r Record) OwnedBy(email string, registeredAt int64) bool {
	return r.OwnerEmail != "" && r.OwnerEmail == email && r.OwnerRegisteredAt == registeredAt
}

// Hash identifies the request: two requests with the same hash ask for the
// same sandbox.
func (c CreateInput) Hash() string {
	encoded, _ := json.Marshal(c)
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}

// ValidIdempotencyKey reports whether key is 1 to 128 printable ASCII characters.
func ValidIdempotencyKey(key string) bool {
	return len(key) >= MinIdempotencyKeyLength && printable(key, MaxIdempotencyKeyLength)
}
