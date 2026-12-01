package unifi

import "encoding/json"

// This file models the real UniFi Drive local API, reverse-engineered against a
// UNAS Pro (UniFi Drive 4.2.6 / firmware 5.1.15) by capturing the web UI's
// traffic. Two API styles coexist:
//
//   - v2 read endpoints (e.g. GET /proxy/drive/api/v2/drives, /storage) return
//     bare JSON objects.
//   - v1 endpoints (e.g. /proxy/drive/api/v1/shared, /services/nfs/...) wrap the
//     payload in an envelope: {"err":..., "type":"single|collection", "data":...}.
//
// envelope captures the v1 wrapper. err is non-nil on failure.
type envelope struct {
	Err  *apiError       `json:"err"`
	Type string          `json:"type"`
	Data json.RawMessage `json:"data"`
}

// apiError is the v1 error object.
type apiError struct {
	Msg      string          `json:"msg"`
	Code     string          `json:"code"`
	Metadata json.RawMessage `json:"metadata,omitempty"`
}

func (e *apiError) Error() string {
	if e == nil {
		return ""
	}
	if e.Code != "" {
		return e.Msg + " (" + e.Code + ")"
	}
	return e.Msg
}

// --- storage pools (GET /proxy/drive/api/v2/storage) ---

type storageResponse struct {
	Pools []storagePool `json:"pools"`
}

type storagePool struct {
	ID     string `json:"id"`
	Number int    `json:"number"`
	Status string `json:"status"`
}

// --- shared drives (GET/POST /proxy/drive/api/v1/shared) ---
//
// The list response is an envelope of type "collection" wrapping []apiDrive;
// create is an envelope of type "single" wrapping one apiDrive.
type apiDrive struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	StoragePoolID string `json:"storagePoolId"`
	// Quota is the size limit in GB; -1 means unlimited.
	Quota  int64  `json:"quota"`
	Usage  int64  `json:"usage"`
	Status string `json:"status"`
}

// createDriveRequest is the body of POST /proxy/drive/api/v1/shared. The empty
// members/groups slices and security:"none" mirror what the UI sends for a
// plain shared drive (no per-user ACLs — access is governed by the NFS export).
type createDriveRequest struct {
	Name          string   `json:"name"`
	StoragePoolID string   `json:"storagePoolId"`
	Quota         int64    `json:"quota"`
	Members       []string `json:"members"`
	Groups        []string `json:"groups"`
	Security      string   `json:"security"`
}

// --- NFS export config (GET /proxy/drive/api/v1/services/nfs/advanced-settings) ---
//
// NFS access is modelled globally as a list of connections, one per client IP,
// each listing the shared drives that client may access and at what permission.
// Enabling NFS for a drive on a set of node IPs is a read-modify-write of this
// structure.
//
// Newer firmware adds NFS options here (e.g. Drive 4.3.6's isolated mode, and
// 4.6.4's NFSv4.1 support) that this package does not model. Each level keeps
// the members it does not know in extra and writes them back unchanged, so a
// PUT from the driver never resets settings an admin made in the UniFi UI.
type nfsAdvancedSettings struct {
	Connections []nfsConnection `json:"connections"`
	extra       extraFields
}

type nfsConnection struct {
	Client       string        `json:"client"`
	Async        bool          `json:"async"`
	ErrorCodes   []string      `json:"errorCodes"`
	SharedDrives []nfsDriveAcl `json:"sharedDrives"`
	extra        extraFields
}

type nfsDriveAcl struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	Status           string `json:"status"`
	EncryptionStatus string `json:"encryptionStatus"`
	// Permission is "rw" or "ro".
	Permission string `json:"permission"`
	extra      extraFields
}

func (s *nfsAdvancedSettings) UnmarshalJSON(b []byte) error {
	type plain nfsAdvancedSettings
	return decodeWithExtra(b, (*plain)(s), &s.extra)
}

func (s nfsAdvancedSettings) MarshalJSON() ([]byte, error) {
	type plain nfsAdvancedSettings
	return encodeWithExtra(plain(s), s.extra)
}

func (c *nfsConnection) UnmarshalJSON(b []byte) error {
	type plain nfsConnection
	return decodeWithExtra(b, (*plain)(c), &c.extra)
}

func (c nfsConnection) MarshalJSON() ([]byte, error) {
	type plain nfsConnection
	return encodeWithExtra(plain(c), c.extra)
}

func (a *nfsDriveAcl) UnmarshalJSON(b []byte) error {
	type plain nfsDriveAcl
	return decodeWithExtra(b, (*plain)(a), &a.extra)
}

func (a nfsDriveAcl) MarshalJSON() ([]byte, error) {
	type plain nfsDriveAcl
	return encodeWithExtra(plain(a), a.extra)
}

// extraFields holds the JSON members of an object as received, keyed by name.
type extraFields map[string]json.RawMessage

// decodeWithExtra decodes b into known (a struct without custom unmarshalling)
// and also keeps every member of b in extra.
func decodeWithExtra(b []byte, known any, extra *extraFields) error {
	if err := json.Unmarshal(b, known); err != nil {
		return err
	}
	var all extraFields
	if err := json.Unmarshal(b, &all); err != nil {
		return err
	}
	*extra = all
	return nil
}

// encodeWithExtra encodes known, then adds the members of extra that known did
// not write. Modelled fields therefore carry the driver's values, and fields
// the driver does not know keep the appliance's.
func encodeWithExtra(known any, extra extraFields) ([]byte, error) {
	b, err := json.Marshal(known)
	if err != nil || len(extra) == 0 {
		return b, err
	}
	var out map[string]json.RawMessage
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	for k, v := range extra {
		if _, ok := out[k]; !ok {
			out[k] = v
		}
	}
	return json.Marshal(out)
}

// nfsSettings is GET /proxy/drive/api/v1/services/nfs/settings -> {"enable":bool}.
type nfsSettings struct {
	Enable bool `json:"enable"`
}

// batchOperationRequest is the body of
// POST /proxy/drive/api/v1/systems/storage/shared/batch-operation. Shared
// drives are deleted by NAME (not id), via action "delete" (the UI first
// "deactivate"s them). Response data is the string "OK".
type batchOperationRequest struct {
	Action string   `json:"action"`
	Names  []string `json:"names"`
}

// --- auth ---

type csrfResponse struct {
	CSRFToken string `json:"csrfToken"`
}

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}
