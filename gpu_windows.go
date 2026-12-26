package main

import (
	"log"
	"math"
	"regexp"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// GPU use, from the counters Task Manager reads too (any maker's card with a WDDM 2
// driver). There is one counter per program and engine (3D, copy, video…): an
// engine's use is the sum over programs, and the GPU's is its busiest engine's.

var (
	pdh                       = windows.NewLazySystemDLL("pdh.dll")
	pPdhOpenQuery             = pdh.NewProc("PdhOpenQueryW")
	pPdhAddEnglishCounter     = pdh.NewProc("PdhAddEnglishCounterW")
	pPdhCollectQueryData      = pdh.NewProc("PdhCollectQueryData")
	pPdhGetFormattedCounterAr = pdh.NewProc("PdhGetFormattedCounterArrayW")
	pPdhCloseQuery            = pdh.NewProc("PdhCloseQuery")
)

const (
	pdhMoreData  = 0x800007D2
	pdhFmtDouble = 0x00000200
	pdhNoCap100  = 0x00008000
)

// gpuSample is one program's use of one engine.
type gpuSample struct {
	name string // "pid_1304_luid_0x00000000_0x00012074_phys_0_eng_0_engtype_3D"
	use  float64
}

var gpuEngine = regexp.MustCompile(`(?i)(luid_\w+?_\w+?_phys_\d+)_eng_(\d+)_engtype_(.*)$`)

// gpuUse is the busiest engine's use in percent; ok is false without a GPU. An
// engine now and then reads far over 100% for a single moment. Such a jump counts
// only if the engine was over in the reading before (over) too.
func gpuUse(samples []gpuSample, over map[string]bool) (use float64, nowOver map[string]bool, ok bool) {
	engines := map[string]float64{} // adapter and engine number → use
	adapterOf := map[string]string{}
	draws := map[string]bool{} // adapters with a 3D engine; an AI chip (NPU) has none
	for _, s := range samples {
		m := gpuEngine.FindStringSubmatch(s.name)
		if m == nil {
			continue
		}
		key := m[1] + "/" + m[2]
		engines[key] += s.use
		adapterOf[key] = m[1]
		if len(m[3]) == 2 && (m[3] == "3D" || m[3] == "3d") {
			draws[m[1]] = true
		}
	}
	nowOver = map[string]bool{}
	for key, v := range engines {
		if !draws[adapterOf[key]] {
			continue
		}
		ok = true
		if v > 110 {
			nowOver[key] = true
			if !over[key] {
				continue
			}
		}
		use = math.Max(use, math.Min(v, 100))
	}
	return use, nowOver, ok
}

var gpu struct {
	sync.Mutex
	query, counter uintptr
	failed         bool // no such counters on this PC
	read           time.Time
	over           map[string]bool
	use            float64
	ok             bool
}

// readGPU is the GPU's use in percent since the reading before; ok is false on a
// PC that doesn't report it. Readings under a second apart return the same figure.
func readGPU() (use float64, ok bool) {
	gpu.Lock()
	defer gpu.Unlock()
	if gpu.failed {
		return 0, false
	}
	if time.Since(gpu.read) < time.Second {
		return gpu.use, gpu.ok
	}
	if gpu.query == 0 {
		if !openGPU() {
			gpu.failed = true
			log.Print("info box: this PC doesn't report its GPU's use")
			return 0, false
		}
		// The first figure needs two readings.
		pPdhCollectQueryData.Call(gpu.query)
		time.Sleep(100 * time.Millisecond)
	}
	gpu.read = time.Now()
	samples := collectGPU()
	gpu.use, gpu.over, gpu.ok = gpuUse(samples, gpu.over)
	return gpu.use, gpu.ok
}

func openGPU() bool {
	if pdh.Load() != nil {
		return false
	}
	if r, _, _ := pPdhOpenQuery.Call(0, 0, uintptr(unsafe.Pointer(&gpu.query))); r != 0 {
		gpu.query = 0
		return false
	}
	if r, _, _ := pPdhAddEnglishCounter.Call(gpu.query, uintptr(unsafe.Pointer(u16(`\GPU Engine(*)\Utilization Percentage`))), 0, uintptr(unsafe.Pointer(&gpu.counter))); r != 0 {
		pPdhCloseQuery.Call(gpu.query)
		gpu.query = 0
		return false
	}
	return true
}

func collectGPU() []gpuSample {
	if r, _, _ := pPdhCollectQueryData.Call(gpu.query); r != 0 {
		return nil
	}
	type item struct { // PDH_FMT_COUNTERVALUE_ITEM_W
		name   *uint16
		status uint32
		_      uint32
		value  float64
	}
	var size, count uint32
	get := func(buf unsafe.Pointer) uintptr {
		r, _, _ := pPdhGetFormattedCounterAr.Call(gpu.counter, pdhFmtDouble|pdhNoCap100, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&count)), uintptr(buf))
		return r
	}
	if r := get(nil); r != pdhMoreData || size == 0 {
		return nil
	}
	buf := make([]uint64, size/8+1) // uint64: the items need 8-byte alignment
	size = uint32(len(buf) * 8)
	if get(unsafe.Pointer(&buf[0])) != 0 {
		return nil
	}
	out := make([]gpuSample, 0, count)
	for _, v := range unsafe.Slice((*item)(unsafe.Pointer(&buf[0])), count) {
		s := gpuSample{name: windows.UTF16PtrToString(v.name)}
		if v.status <= 1 { // valid or new data; a program that just started has none yet
			s.use = v.value
		}
		out = append(out, s)
	}
	return out
}
