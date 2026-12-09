package cliapp

import (
	"net/url"
	"path"
	"strings"

	core "github.com/nostalume/mountweave"
)

const trashVolume = "trash:"

// mountedPath accepts CLI spelling. Core still validates the resulting path.
func mountedPath(value string, directory bool) string {
	value = strings.ReplaceAll(value, "\\", "/")
	if strings.HasPrefix(value, trashVolume) {
		return value
	}
	if value != "" && value[0] != '/' {
		value = "/" + value
	}
	if directory {
		return directoryPath(value)
	}
	return value
}

func directoryPath(value string) string {
	if len(value) > 2 {
		return strings.TrimSuffix(value, "/")
	}
	return value
}

// trashTarget resolves the implicit view against saved topology. Only an exact
// mount needs a Driver. Ancestors use the ordinary virtual directory listing.
func trashTarget(saved ConfigSnapshot, suffix string, shell bool) (core.Address, fileView, error) {
	if suffix == "" || suffix[0] != '/' && suffix[0] != '\\' {
		return core.Address{}, regularView, core.Fail(core.InvalidPath, nil)
	}
	path := mountedPath(suffix, false)
	if shell {
		path = shellTreePath(path)
	}
	path = directoryPath(path)
	target := core.Path(path)
	if err := target.Validate(); err != nil {
		return core.Address{}, regularView, err
	}
	found := path == "/"
	for _, mount := range saved.Value.Mounts {
		if mount.At == path {
			return target, trashMountView, nil
		}
		found = found || core.Within(mount.At, path)
	}
	if !found {
		return core.Address{}, regularView, core.Fail(core.NotFound, nil)
	}
	return target, trashDirectoryView, nil
}

func mountForPath(mounts []MountRecord, path string) (MountRecord, bool) {
	for _, m := range mounts {
		if path != "" && core.Within(path, m.At) {
			return m, true
		}
	}
	return MountRecord{}, false
}

func fileList(address core.Address, grouped bool) core.Query {
	if address.IsPrefix() {
		if grouped {
			return core.Keys(address.Space(), address.Value(), "/").After(address.Value())
		}
		return core.Keys(address.Space(), address.Value(), "")
	}
	return core.Children(address)
}

type fileView uint8

const (
	regularView fileView = iota
	groupedKeyView
	trashDirectoryView
	trashMountView
)

func (app *App) fileAddress(saved ConfigSnapshot, operand, cwd string, listing bool) (core.Address, fileView, error) {
	raw, keyAddress := strings.CutPrefix(operand, "key:")
	if keyAddress {
		encodedMount, key, ok := strings.Cut(raw, ":")
		mount, err := url.PathUnescape(encodedMount)
		if !ok || err != nil {
			return core.Address{}, regularView, core.Fail(core.InvalidPath, nil)
		}
		mount = mountedPath(mount, true)
		if listing {
			return core.Prefix(mount, key), regularView, nil
		}
		return core.Key(mount, key), regularView, nil
	}
	shell := cwd != ""
	if shell {
		operand = shellPath(cwd, operand)
	}
	if suffix, trash := strings.CutPrefix(operand, trashVolume); trash {
		if !listing {
			return core.Address{}, regularView, &Problem{
				Code: string(core.UnsupportedOperation), Message: "Use ls or cd to browse recycle-bin paths.",
			}
		}
		return trashTarget(saved, suffix, shell)
	}
	raw = operand
	if shell {
		raw = shellKeyPath(raw)
	}
	if raw != "" && raw[0] != '/' && raw[0] != '\\' {
		raw = "/" + raw
	}
	tree := strings.ReplaceAll(raw, "\\", "/")
	if mount, ok := mountForPath(saved.Value.Mounts, tree); ok {
		if route, _ := app.mountRoute(mount); route != nil && route.DefaultNamespace == core.KeyNamespace {
			first := len(mount.At)
			if mount.At != "/" && first < len(raw) {
				first++
			}
			key := raw[first:]
			if listing {
				if key != "" && !strings.HasSuffix(key, "/") {
					key += "/"
				}
				return core.Prefix(mount.At, key), groupedKeyView, nil
			}
			return core.Key(mount.At, key), regularView, nil
		}
	}
	if shell {
		tree = shellTreePath(mountedPath(operand, false))
	}
	if listing {
		tree = directoryPath(tree)
	}
	return core.Path(tree), regularView, nil
}

func shellTreePath(value string) string {
	if value == "" || strings.Contains(value, "//") {
		return value
	}
	clean := path.Clean(value)
	if clean != "/" && strings.HasSuffix(value, "/") {
		clean += "/"
	}
	return clean
}

func addressText(address core.Address) string {
	if address.Namespace() == core.KeyNamespace {
		space := strings.ReplaceAll(address.Space(), "%", "%25")
		space = strings.ReplaceAll(space, ":", "%3A")
		return "key:" + space + ":" + address.Value()
	}
	return address.Value()
}
