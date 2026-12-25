//go:build darwin && cgo

// A statically linked adapter for the AppKit front end. No listening socket,
// child service or browser. Only copied strings cross the C boundary.
package main

import "C"

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"sync"

	"github.com/WD-CHINA/AndroidPad/portable/internal/core"
)

var session struct {
	sync.Once
	manager *core.Manager
}

type reply struct {
	core.State
	Error string `json:"error,omitempty"`
}

func encode(state core.State, err error) *C.char {
	response := reply{State: state}
	if err != nil {
		response.Error = err.Error()
	}
	b, e := json.Marshal(response)
	if e != nil {
		return C.CString(`{"error":"无法编码管理器响应"}`)
	}
	return C.CString(string(b))
}

//export AndroidPadStart
func AndroidPadStart(path *C.char) *C.char {
	home := C.GoString(path)
	if !filepath.IsAbs(home) {
		return encode(core.State{}, errors.New("无法确定用户目录"))
	}
	session.Do(func() {
		session.manager = core.NewMac(home)
		session.manager.Resume()
	})
	return encode(session.manager.Snapshot(), nil)
}

//export AndroidPadRequest
func AndroidPadRequest(payload *C.char) *C.char {
	m := session.manager
	var q core.Request
	if m == nil || json.Unmarshal([]byte(C.GoString(payload)), &q) != nil {
		return encode(core.State{}, errors.New("无效的管理器请求"))
	}
	var err error
	switch q.Action {
	case "state":
	case "refresh":
		m.Refresh()
	case "fresh-versions":
		state := m.Snapshot()
		state.AndroidTargets = m.FreshVersions()
		return encode(state, nil)
	case "plan-create":
		if q.Fresh == nil {
			return encode(core.State{}, errors.New("缺少新建设备配置"))
		}
		packages, e := m.PlanFresh(*q.Fresh)
		state := m.Snapshot()
		state.Packages = packages
		return encode(state, e)
	case "window":
		d, e := m.Window(q.ID)
		return encode(core.State{Devices: []core.Device{d}}, e)
	default:
		err = m.Action(q)
	}
	return encode(m.Snapshot(), err)
}
func main() {}
