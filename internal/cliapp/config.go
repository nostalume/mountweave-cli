package cliapp

import (
	"bytes"
	"encoding/json"
	"io"
	"reflect"
	"slices"
	"strings"
	"unicode/utf8"

	core "github.com/nostalume/mountweave"
)

type Config struct {
	Version int           `json:"version"`
	Mounts  []MountRecord `json:"mounts"`
	Exports []Export      `json:"exports,omitempty"`
}

type MountRecord struct {
	At         string          `json:"at"`
	Driver     string          `json:"driver"`
	Connection string          `json:"connection,omitempty"`
	Options    json.RawMessage `json:"options"`
	Credential *CredentialRef  `json:"credential,omitempty"`
}

type CredentialRef struct {
	Kind string `json:"kind"`
	Ref  string `json:"ref,omitempty"`
}

func (ref *CredentialRef) managed() bool { return ref != nil && ref.Kind == ManagedCredential }

func (ref *CredentialRef) Valid() bool {
	return ref.managed() || ref != nil && strings.TrimSpace(ref.Ref) != "" &&
		slices.Contains([]string{"env", "file", "profile"}, ref.Kind)
}

func (ref CredentialRef) MarshalJSON() ([]byte, error) {
	type record CredentialRef
	if ref.managed() {
		ref.Ref = ""
	}
	return json.Marshal(record(ref))
}

func (ref *CredentialRef) UnmarshalJSON(data []byte) error {
	type record CredentialRef
	if err := DecodeObject(data, (*record)(ref)); err != nil {
		return err
	}
	if ref.managed() && ref.Ref != "" {
		return InvalidConfig("Managed authorization belongs to the local mount. Omit credential.ref.")
	}
	return nil
}

func InvalidConfig(message string) error {
	return &Problem{Code: "invalid_config", Message: message}
}

func ConfigConflict() error {
	return &Problem{Code: "config_conflict", Message: "The saved configuration changed or the requested mount conflicts.", NextAction: "Review the saved mounts and retry."}
}

func validateRecord(m MountRecord) error {
	options := bytes.TrimSpace(m.Options)
	if core.ValidatePath(m.At) != nil || strings.TrimSpace(m.Driver) == "" || len(options) == 0 || options[0] != '{' {
		return InvalidConfig("A mount needs an absolute path, a Driver and an options object.")
	}
	if m.Credential != nil && !m.Credential.Valid() {
		return InvalidConfig("A mount credential must be a supported reference.")
	}
	if m.Driver == PoolSourceID {
		return validatePool(m)
	}
	return nil
}

func (c Config) validate() error {
	if c.Version != 1 || c.Mounts == nil {
		return InvalidConfig("Configuration requires version 1 and a mounts array.")
	}
	paths := make(map[string]bool, len(c.Mounts))
	for _, m := range c.Mounts {
		if err := validateRecord(m); err != nil {
			return err
		}
		paths[m.At] = true
	}
	if len(paths) != len(c.Mounts) || slices.ContainsFunc(c.Mounts, func(m MountRecord) bool {
		return hasMountPath(paths, filepathToTreeParent(m.At), false)
	}) {
		return InvalidConfig("Mount paths must be unique and non-nested.")
	}
	listeners := make(map[string]bool, len(c.Exports))
	for _, e := range c.Exports {
		if err := e.validate(); err != nil {
			return err
		}
		if listeners[e.Listen] {
			return InvalidConfig("Export listeners must be unique.")
		}
		scope := e.scope()
		if core.ValidatePath(scope.root) != nil || !hasMountPath(paths, scope.root, scope.keys) {
			if scope.keys {
				return InvalidConfig("An S3 export root must be the exact path of a saved object mount.")
			}
			return InvalidConfig("An export root must be within a saved mount.")
		}
		listeners[e.Listen] = true
	}
	return nil
}

func hasMountPath(paths map[string]bool, path string, exact bool) bool {
	for !exact && path != "" && !paths[path] {
		path = filepathToTreeParent(path)
	}
	return paths[path]
}

func filepathToTreeParent(name string) string {
	if name == "/" {
		return ""
	}
	i := strings.LastIndexByte(name, '/')
	if i == 0 {
		return "/"
	}
	return name[:i]
}

// Decode validates object spelling and duplicates before interpreting values.
func DecodeObject(data []byte, value any) error {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || data[0] != '{' || !utf8.Valid(data) {
		return InvalidConfig("Expected a UTF-8 JSON object.")
	}
	scanner := json.NewDecoder(bytes.NewReader(data))
	scanner.UseNumber()
	if !scanJSON(scanner, reflect.TypeOf(value).Elem()) {
		return InvalidConfig("JSON contains invalid syntax, an unknown field or duplicate fields.")
	}
	if _, err := scanner.Token(); err != io.EOF {
		return InvalidConfig("Expected exactly one JSON object.")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(value); err != nil {
		if problem, ok := err.(*Problem); ok {
			return problem
		}
		return InvalidConfig("JSON has an unknown field or invalid field value.")
	}
	return nil
}

func scanJSON(d *json.Decoder, shape reflect.Type) bool {
	if shape != nil && shape.Kind() == reflect.Pointer {
		shape = shape.Elem()
	}
	token, err := d.Token()
	if err != nil {
		return false
	}
	switch token {
	case json.Delim('{'):
		keys := map[string]bool{}
		for d.More() {
			raw, err := d.Token()
			key, ok := raw.(string)
			field, known := jsonField(shape, key)
			if err != nil || !ok || !known || keys[key] || !scanJSON(d, field) {
				return false
			}
			keys[key] = true
		}
	case json.Delim('['):
		var element reflect.Type
		if shape != nil && (shape.Kind() == reflect.Slice || shape.Kind() == reflect.Array) {
			element = shape.Elem()
		}
		for d.More() {
			if !scanJSON(d, element) {
				return false
			}
		}
	default:
		return true
	}
	_, err = d.Token()
	return err == nil
}

// Only the declared spelling is accepted for typed configuration. Raw options
// are checked against the selected Driver's type when they are used.
func jsonField(shape reflect.Type, name string) (reflect.Type, bool) {
	if shape == nil || shape.Kind() != reflect.Struct {
		return nil, true
	}
	for i := 0; i < shape.NumField(); i++ {
		field := shape.Field(i)
		key, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if key == name && key != "" && key != "-" {
			return field.Type, true
		}
	}
	return nil, false
}

const (
	AliPanWebsiteSource = "alipan-web"
	MobilePanSource     = "mobilepan"
	UcSource            = "uc"
	QuarkSource         = "quark"
	LanZouSource        = "lanzou"
)

// Version 1 omitted the connection on some records. Keep that spelling and
// its protection policy readable even in hosts without the stock catalog.
var savedV1Sources = map[string]struct {
	canonical, method string
	protected         bool
}{
	AliPanWebsiteSource: {canonical: "alipan", method: "website", protected: true},
	"alipan":            {method: "open"},
	"baidupan":          {method: "open"},
	"guangyapan":        {method: "open"},
	"pan115":            {method: "open"},
	"pan123":            {method: "open"},
	MobilePanSource:     {protected: true},
	UcSource:            {protected: true},
	QuarkSource:         {protected: true},
	LanZouSource:        {protected: true},
}

func (m MountRecord) SavedSource() (id, method string) {
	if m.Connection != "" {
		return m.Driver, m.Connection
	}
	legacy := savedV1Sources[m.Driver]
	if legacy.canonical != "" {
		return legacy.canonical, legacy.method
	}
	return m.Driver, legacy.method
}

func (m MountRecord) hasProtectedState() bool {
	return m.Credential.managed() || m.Driver == "alipan" && m.Connection == "website" ||
		m.Connection == "" && savedV1Sources[m.Driver].protected
}
