package daytona

import (
	"fmt"
	"math"
	"net/netip"
	"regexp"
	"slices"
	"strings"
)

// Limits are the rules an administrator sets for sandboxes. They are stored
// apart from roles: roles say who may create a sandbox, limits say how many
// and how large.
type Limits struct {
	// Enabled turns creating, starting, and resuming sandboxes on.
	Enabled             bool    `json:"enabled"`
	MaxSandboxesPerUser int     `json:"maxSandboxesPerUser"`
	MaxSandboxes        int     `json:"maxSandboxes"`
	MaxCPU              float64 `json:"maxCpu"`
	MaxMemoryGiB        int     `json:"maxMemoryGiB"`
	MaxDiskGiB          int     `json:"maxDiskGiB"`
	IdleMinutes         int     `json:"idleMinutes"`
	// AllowedImages lists the images a sandbox may boot, by ID or name. Empty
	// allows any image in the Daytona project.
	AllowedImages []string      `json:"allowedImages"`
	Network       NetworkPolicy `json:"network"`
	// SendProjectSecrets lets a chat in a sandbox receive the project's
	// secrets. It is off until an administrator turns it on.
	SendProjectSecrets bool `json:"sendProjectSecrets"`
}

// NetworkPolicy is the outbound network access of a new sandbox. The zero
// value leaves it unrestricted.
type NetworkPolicy struct {
	BlockAll     bool     `json:"blockAll"`
	AllowDomains []string `json:"allowDomains"`
	AllowCIDRs   []string `json:"allowCidrs"`
}

// domainPattern matches a host name or a "*." wildcard over one.
var domainPattern = regexp.MustCompile(`^(\*\.)?[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)*$`)

// DefaultLimits returns the limits of an installation that has never set any.
func DefaultLimits() Limits {
	return Limits{
		MaxSandboxesPerUser: DefaultMaxSandboxesPerUser,
		MaxSandboxes:        DefaultMaxSandboxes,
		MaxCPU:              DefaultMaxCPU,
		MaxMemoryGiB:        DefaultMaxMemoryGiB,
		MaxDiskGiB:          DefaultMaxDiskGiB,
		IdleMinutes:         DefaultIdleMinutes,
		AllowedImages:       []string{},
		Network:             NetworkPolicy{AllowDomains: []string{}, AllowCIDRs: []string{}},
	}
}

// Clone returns a copy that shares no slice with l, with every list present
// so it encodes as [] and never as null.
func (l Limits) Clone() Limits {
	l.AllowedImages = append([]string{}, l.AllowedImages...)
	l.Network.AllowDomains = append([]string{}, l.Network.AllowDomains...)
	l.Network.AllowCIDRs = append([]string{}, l.Network.AllowCIDRs...)
	return l
}

// Checked returns l normalized (names trimmed, domains lower case, lists
// present) or an error naming the first value outside its bounds.
func (l Limits) Checked() (Limits, error) {
	l = l.Clone()
	for i, image := range l.AllowedImages {
		l.AllowedImages[i] = strings.TrimSpace(image)
	}
	for i, domain := range l.Network.AllowDomains {
		l.Network.AllowDomains[i] = strings.ToLower(strings.TrimSpace(domain))
	}
	for i, cidr := range l.Network.AllowCIDRs {
		l.Network.AllowCIDRs[i] = strings.TrimSpace(cidr)
	}
	if err := l.validate(); err != nil {
		return Limits{}, fmt.Errorf("%w: %s", ErrInvalid, err)
	}
	return l, nil
}

// validate checks every bound of normalized limits.
func (l Limits) validate() error {
	switch {
	case l.MaxSandboxesPerUser < 1 || l.MaxSandboxesPerUser > MaxLimitSandboxes:
		return fmt.Errorf("maxSandboxesPerUser must be between 1 and %d", MaxLimitSandboxes)
	case l.MaxSandboxes < 1 || l.MaxSandboxes > MaxLimitSandboxes:
		return fmt.Errorf("maxSandboxes must be between 1 and %d", MaxLimitSandboxes)
	case !ValidCPU(l.MaxCPU) || l.MaxCPU > MaxLimitCPU:
		return fmt.Errorf("maxCpu must be a multiple of %v between %v and %d", CPUStep, CPUStep, MaxLimitCPU)
	case l.MaxMemoryGiB < 1 || l.MaxMemoryGiB > MaxLimitMemoryGiB:
		return fmt.Errorf("maxMemoryGiB must be between 1 and %d", MaxLimitMemoryGiB)
	case l.MaxDiskGiB < 1 || l.MaxDiskGiB > MaxLimitDiskGiB:
		return fmt.Errorf("maxDiskGiB must be between 1 and %d", MaxLimitDiskGiB)
	case l.IdleMinutes < MinIdleMinutes || l.IdleMinutes > MaxIdleMinutes:
		return fmt.Errorf("idleMinutes must be between %d and %d", MinIdleMinutes, MaxIdleMinutes)
	case len(l.AllowedImages) > MaxAllowedImages:
		return fmt.Errorf("allowedImages holds at most %d images", MaxAllowedImages)
	case len(l.Network.AllowDomains) > MaxAllowDomains:
		return fmt.Errorf("allowDomains holds at most %d entries", MaxAllowDomains)
	case len(l.Network.AllowCIDRs) > MaxAllowCIDRs:
		return fmt.Errorf("allowCidrs holds at most %d entries", MaxAllowCIDRs)
	case !l.Network.BlockAll && (len(l.Network.AllowDomains) > 0 || len(l.Network.AllowCIDRs) > 0):
		return fmt.Errorf("allow lists need blockAll")
	}
	for _, image := range l.AllowedImages {
		if !printable(image, MaxImageRefLength) {
			return fmt.Errorf("allowedImages entries must be 1 to %d printable characters without spaces", MaxImageRefLength)
		}
	}
	if hasDuplicate(l.AllowedImages) || hasDuplicate(l.Network.AllowDomains) || hasDuplicate(l.Network.AllowCIDRs) {
		return fmt.Errorf("lists must not repeat an entry")
	}
	for _, domain := range l.Network.AllowDomains {
		if len(domain) > MaxDomainLength || !domainPattern.MatchString(domain) {
			return fmt.Errorf("%q is not a domain, or a *. wildcard over one", domain)
		}
	}
	for _, cidr := range l.Network.AllowCIDRs {
		if _, err := netip.ParsePrefix(cidr); err != nil {
			return fmt.Errorf("%q is not a CIDR range", cidr)
		}
	}
	return nil
}

// ValidCPU reports whether cores is a positive multiple of CPUStep.
func ValidCPU(cores float64) bool {
	if math.IsNaN(cores) || math.IsInf(cores, 0) || cores < CPUStep {
		return false
	}
	steps := cores / CPUStep
	return steps == math.Trunc(steps)
}

// AllowsImage reports whether a sandbox may boot the image with this ID or
// name. Empty AllowedImages allows every image.
func (l Limits) AllowsImage(id, name string) bool {
	if len(l.AllowedImages) == 0 {
		return true
	}
	return slices.Contains(l.AllowedImages, id) || (name != "" && slices.Contains(l.AllowedImages, name))
}

// CheckSize returns ErrSizeLimit, naming the limit, when a sandbox of this
// size is larger than the limits allow.
func (l Limits) CheckSize(cpu float64, memoryGiB, diskGiB int) error {
	switch {
	case cpu > l.MaxCPU:
		return fmt.Errorf("%w: cpu exceeds the limit of %v", ErrSizeLimit, l.MaxCPU)
	case memoryGiB > l.MaxMemoryGiB:
		return fmt.Errorf("%w: memoryGiB exceeds the limit of %d", ErrSizeLimit, l.MaxMemoryGiB)
	case diskGiB > l.MaxDiskGiB:
		return fmt.Errorf("%w: diskGiB exceeds the limit of %d", ErrSizeLimit, l.MaxDiskGiB)
	}
	return nil
}

// printable reports whether text is 1 to max visible ASCII characters.
func printable(text string, max int) bool {
	if len(text) < 1 || len(text) > max {
		return false
	}
	for i := 0; i < len(text); i++ {
		if text[i] < 0x21 || text[i] > 0x7e {
			return false
		}
	}
	return true
}

// hasDuplicate reports whether any entry of items appears twice.
func hasDuplicate(items []string) bool {
	seen := make(map[string]struct{}, len(items))
	for _, item := range items {
		if _, ok := seen[item]; ok {
			return true
		}
		seen[item] = struct{}{}
	}
	return false
}
