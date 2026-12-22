// Package jsondoc edits a JSON settings file that belongs to someone else.
// Members keep their order, and a value nobody changed keeps its own spelling
// (long numbers, escapes). Comments aren't JSON: such a file is refused rather
// than rewritten without them.
package jsondoc

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

type member struct {
	key   string
	value json.RawMessage
}

// Object is a JSON object whose members keep their order.
type Object struct{ members []member }

// Parse reads a JSON object. Blank text is an empty one. name goes in errors.
func Parse(text []byte, name string) (*Object, error) {
	o := &Object{}
	if len(bytes.TrimSpace(text)) == 0 {
		return o, nil
	}
	if err := json.Unmarshal(text, o); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return o, nil
}

// UnmarshalJSON reads the members one by one. A key written twice keeps its
// first place and its last value, which is the value readers of the file use.
func (o *Object) UnmarshalJSON(text []byte) error {
	dec := json.NewDecoder(bytes.NewReader(text))
	open, err := dec.Token()
	if err != nil {
		return err
	}
	if open != json.Delim('{') {
		return fmt.Errorf("not a JSON object")
	}
	o.members = nil
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return err
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return err
		}
		o.Set(key.(string), value)
	}
	return nil
}

func (o *Object) index(key string) int {
	for i, m := range o.members {
		if m.key == key {
			return i
		}
	}
	return -1
}

// Get is the value of key, and whether it is there.
func (o *Object) Get(key string) (json.RawMessage, bool) {
	if i := o.index(key); i >= 0 {
		return o.members[i].value, true
	}
	return nil, false
}

// Set changes key where it stands, or adds it at the end.
func (o *Object) Set(key string, value json.RawMessage) {
	if i := o.index(key); i >= 0 {
		o.members[i].value = value
		return
	}
	o.members = append(o.members, member{key, value})
}

// Delete takes key away.
func (o *Object) Delete(key string) {
	if i := o.index(key); i >= 0 {
		o.members = append(o.members[:i:i], o.members[i+1:]...)
	}
}

// Keys lists the members in order.
func (o *Object) Keys() []string {
	keys := make([]string, 0, len(o.members))
	for _, m := range o.members {
		keys = append(keys, m.key)
	}
	return keys
}

// Len is how many members there are.
func (o *Object) Len() int { return len(o.members) }

// Bytes is the object on indented lines (two spaces), with a final newline.
func (o *Object) Bytes() ([]byte, error) {
	var flat bytes.Buffer
	flat.WriteByte('{')
	for i, m := range o.members {
		if i > 0 {
			flat.WriteByte(',')
		}
		key, err := plainString(m.key)
		if err != nil {
			return nil, err
		}
		flat.Write(key)
		flat.WriteByte(':')
		flat.Write(m.value)
	}
	flat.WriteByte('}')
	var out bytes.Buffer
	if err := json.Indent(&out, flat.Bytes(), "", "  "); err != nil {
		return nil, err
	}
	out.WriteByte('\n')
	return out.Bytes(), nil
}

// plainString is s as JSON, with <, > and & as they are.
func plainString(s string) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	err := enc.Encode(s)
	return bytes.TrimSpace(b.Bytes()), err
}

// WriteFile replaces file in one step: a reader sees the old content or the
// new, never half of it. A symbolic link stays one, and what it points to is
// written (settings are often kept in a dotfiles folder).
func WriteFile(file string, content []byte, mode os.FileMode) (err error) {
	if target, err := filepath.EvalSymlinks(file); err == nil {
		file = target
	}
	tmp, err := os.CreateTemp(filepath.Dir(file), "."+filepath.Base(file)+".*")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			os.Remove(tmp.Name())
		}
	}()
	_, err = tmp.Write(content)
	if err == nil {
		err = tmp.Chmod(mode)
	}
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), file)
	}
	return err
}
