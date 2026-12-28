package pair

type Command struct {
	Action  string `json:"action"`  // create, cancel, join, going, busy, clear, unlink
	Note    string `json:"note"`    // optional on clear
	Name    string `json:"name"`    // required on create and join, 1..24 chars
	Code    string `json:"code"`    // join: 6 digits
	Address string `json:"address"` // optional host IPv4 for join when discovery fails
}

// Snapshot is a full replacement for the UI. Empty strings are always included.
type Snapshot struct {
	State   string `json:"state"` // setup, inviting, joining, offline, online
	Name    string `json:"name"`
	Peer    string `json:"peer"`    // other person's name
	Code    string `json:"code"`    // 6 digits when inviting
	Address string `json:"address"` // host IPv4 when inviting
	Expires int64  `json:"expires"` // unix seconds, invitation or round, 0 if idle
	Mine    string `json:"mine"`    // idle, going, busy
	Theirs  string `json:"theirs"`  // idle, going, busy
	Error   string `json:"error"`   // localized error key
	Notice  string `json:"notice"`  // notification key when active, attributed note when idle
}
