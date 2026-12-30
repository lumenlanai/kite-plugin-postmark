package postmark

type Money struct {
	AmountMinor int64  `json:"amountMinor"`
	Currency    string `json:"currency"`
}

type OpsPolicy struct {
	Read    string `json:"read"`
	Write   string `json:"write"`
	Cost    string `json:"cost"`
	Delete  string `json:"delete"`
	Unrated string `json:"unrated"`
}

type OpsKindCount struct {
	Kind   string `json:"kind"`
	Status string `json:"status"`
	Count  *int   `json:"count,omitempty"`
}

type OpsResources struct {
	Kinds     []OpsKindCount `json:"kinds,omitempty"`
	Access    string         `json:"access,omitempty"`
	Name      string         `json:"name,omitempty"`
	Policy    *OpsPolicy     `json:"policy,omitempty"`
	Status    string         `json:"status"`
	Code      string         `json:"code,omitempty"`
	Total     int            `json:"total"`
	Rows      []OpsResource  `json:"rows"`
	Next      string         `json:"next,omitempty"`
	FetchedAt string         `json:"fetchedAt"`
}

type OpsTerminal struct {
	State    string `json:"state"`
	ServerID string `json:"serverId,omitempty"`
	Kind     string `json:"kind,omitempty"`
	Address  string `json:"address"`
	Name     string `json:"name,omitempty"`
	Joinable bool   `json:"joinable"`
}

type OpsCreated struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
}

type OpsResource struct {
	Terminal        *OpsTerminal `json:"terminal,omitempty"`
	PublicAddresses []string     `json:"publicAddresses,omitempty"`
	ID              string       `json:"id"`
	Kind            string       `json:"kind"`
	Name            string       `json:"name"`
	State           string       `json:"state"`
	Region          string       `json:"region,omitempty"`
	Monthly         *Money       `json:"monthly,omitempty"`
	Detail          string       `json:"detail,omitempty"`
	DeviceID        string       `json:"deviceId,omitempty"`
	KiteManaged     bool         `json:"kiteManaged,omitempty"`
	Actions         []string     `json:"actions"`
}
