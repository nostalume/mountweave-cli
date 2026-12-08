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
	if directory && len(value) > 2 {
		value = strings.TrimSuffix(value, "/")
	}
	return value
}

// trashTarget resolves the implicit view against saved topology. Only an exact
// mount needs a Driver. Ancestors use the ordinary virtual directory listing.
func trashTarget(saved ConfigSnapshot, suffix string) (core.Address, bool, error) {
	if suffix == "" || suffix[0] != '/' && suffix[0] != '\\' {
		return core.Address{}, false, core.Fail(core.InvalidPath, nil)
	}
	path := mountedPath(suffix, true)
	target := core.Path(path)
	if err := target.Validate(); err != nil {
		return core.Address{}, false, err
	}
	found := path == "/"
	for _, mount := range saved.Value.Mounts {
		if mount.At == path {
			return target, true, nil
		}
		found = found || core.Within(mount.At, path)
	}
	if !found {
		return core.Address{}, false, core.Fail(core.NotFound, nil)
	}
	return target, false, nil
}

func mountForPath(mounts []MountRecord, path string) (MountRecord, bool) {
	var best MountRecord
	if path == "" {
		return best, false
	}
	for _, m := range mounts {
		if len(m.At) > len(best.At) && core.Within(path, m.At) {
			best = m
		}
	}
	return best, best.At != ""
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

func (app *App) fileAddress(saved ConfigSnapshot, operand string, listing, shell bool) (core.Address, bool, error) {
	raw, keyAddress := strings.CutPrefix(operand, "key:")
	if keyAddress {
		encodedMount, key, ok := strings.Cut(raw, ":")
		mount, err := url.PathUnescape(encodedMount)
		if !ok || err != nil {
			return core.Address{}, false, core.Fail(core.InvalidPath, nil)
		}
		mount = mountedPath(mount, true)
		if listing {
			return core.Prefix(mount, key), false, nil
		}
		return core.Key(mount, key), false, nil
	}
	if shell {
		raw = shellKeyPath(raw)
	}
	if raw != "" && raw[0] != '/' && raw[0] != '\\' {
		raw = "/" + raw
	}
	if mount, ok := mountForPath(saved.Value.Mounts, strings.ReplaceAll(raw, "\\", "/")); ok {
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
				return core.Prefix(mount.At, key), true, nil
			}
			return core.Key(mount.At, key), false, nil
		}
	}
	operand = mountedPath(operand, false)
	if shell {
		operand = shellTreePath(operand)
	}
	return core.Path(operand), false, nil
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
