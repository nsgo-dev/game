package render3d

import "github.com/nsgo-dev/nsgo/gpu"

type gpuDebugGroupTarget interface {
	PushDebugGroup(label string)
	PopDebugGroup()
}

type gpuDebugMarkerTarget interface {
	InsertDebugMarker(label string)
}

func pushDebugGroup(target any, label string) {
	if target == nil || label == "" {
		return
	}
	if dg, ok := target.(gpuDebugGroupTarget); ok {
		dg.PushDebugGroup(label)
	}
}

func popDebugGroup(target any) {
	if target == nil {
		return
	}
	if dg, ok := target.(gpuDebugGroupTarget); ok {
		dg.PopDebugGroup()
	}
}

func insertDebugMarker(target any, label string) {
	if target == nil || label == "" {
		return
	}
	if dm, ok := target.(gpuDebugMarkerTarget); ok {
		dm.InsertDebugMarker(label)
	}
}

func pushPassDebugGroup(pass *gpu.RenderPass, label string) {
	if pass != nil && label != "" {
		pass.PushDebugGroup(label)
	}
}

func popPassDebugGroup(pass *gpu.RenderPass) {
	if pass != nil {
		pass.PopDebugGroup()
	}
}

func insertPassDebugMarker(pass *gpu.RenderPass, label string) {
	if pass != nil && label != "" {
		pass.InsertDebugMarker(label)
	}
}
