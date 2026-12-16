package daytona

// ModelKey is what Remote keeps about a model key it gave to Daytona: where
// the key lives there, and its last characters. It never holds the key.
type ModelKey struct {
	Provider string `json:"provider"`
	// SecretName is the name of the Daytona secret that holds the key.
	SecretName string `json:"secretName"`
	// DaytonaProjectID is the Daytona project the secret was written to.
	DaytonaProjectID string `json:"daytonaProjectId"`
	KeyHint          string `json:"keyHint,omitempty"`
	// Unconfirmed is true when the write of the secret got no answer, so the
	// secret may exist in Daytona although Remote cannot say it does. Such a
	// record has no hint and is reported as no key set; it exists so that
	// disconnecting looks for the secret. A later successful set replaces it.
	Unconfirmed bool `json:"unconfirmed,omitempty"`
	// UpdatedAt is when the key was last written, in unix milliseconds.
	UpdatedAt int64 `json:"updatedAt"`
}

// ModelKeyInfo is what the API reports about one provider's key. It never
// holds the key, only whether one is saved and its last characters.
type ModelKeyInfo struct {
	Provider  string `json:"provider"`
	KeySet    bool   `json:"keySet"`
	KeyHint   string `json:"keyHint,omitempty"`
	UpdatedAt int64  `json:"updatedAt,omitempty"`
}

// ModelKeyUpdate is a request to set a provider's key. Its key is a Secret, so
// the request can be printed or logged without leaking it.
type ModelKeyUpdate struct {
	APIKey Secret `json:"apiKey"`
}

// Providers lists the model providers, in the order the API reports them.
func Providers() []string {
	return []string{ProviderAnthropic, ProviderOpenAI}
}

// ProviderHost returns the one host a provider's key may be sent to, and
// whether provider is one Remote knows.
func ProviderHost(provider string) (string, bool) {
	switch provider {
	case ProviderAnthropic:
		return HostAnthropic, true
	case ProviderOpenAI:
		return HostOpenAI, true
	}
	return "", false
}

// SecretName is the name of the Daytona secret that holds a provider's key for
// the installation with this identifier.
func SecretName(instanceID, provider string) string {
	return SecretNamePrefix + instanceID + "_" + provider
}

// SecretDescription is the description of the Daytona secrets of the
// installation with this identifier. It is fixed, so a secret that carries it
// is known to be this installation's own, and replacing one never reads the
// old description.
func SecretDescription(instanceID string) string {
	return SecretDescriptionPrefix + instanceID
}
