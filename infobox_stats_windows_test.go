package main

import (
	"testing"
	"time"
)

func TestReadStats(t *testing.T) {
	d := readStats(pcStats{})
	time.Sleep(200 * time.Millisecond)
	d = readStats(d)
	if d.cpu < 0 || d.cpu > 100 || d.ram <= 0 || d.ram >= 100 {
		t.Errorf("CPU %v%%, memory %v%%", d.cpu, d.ram)
	}
	if len(d.drives) == 0 || d.drives[0].total == 0 {
		t.Errorf("drives: %v", d.drives)
	}
}

func TestStatCells(t *testing.T) {
	const gb = 1 << 30
	d := pcStats{cpu: 11.4, ram: 36, drives: []driveSpace{{`C:\`, 424 * gb, 923 * gb}, {`D:\`, 0, 0}, {`E:\`, 2048 * gb, 60000 * gb}}}
	want := []statCell{{"CPU", "11%", 11, levelOK}, {"Memory", "36%", 36, levelOK}, {"C:", "424 GB free", 54, levelOK}, {"D:", "Empty", 0, levelOK}, {"E:", "2.0 TB free", 97, levelUrgent}}
	for i, c := range d.cells() {
		if c != want[i] {
			t.Errorf("cell %d: %v, want %v", i, c, want[i])
		}
	}
	d.hasBattery, d.battery = true, 15
	if c := d.cells()[2]; c != (statCell{"Battery", "15%", 15, levelLow}) {
		t.Errorf("battery: %v", c)
	}
	d.pluggedIn = true
	if c := d.cells()[2]; c != (statCell{"Battery", "⚡15%", 15, levelOK}) {
		t.Errorf("battery, plugged in: %v", c)
	}
	// the text stays readable with everything there can be
	d.cpu, d.ram, d.battery = 100, 100, 100
	if size := statSize(newCanvas(10, 10, 1), d.cells()); size < 11 {
		t.Errorf("text size %v with %d figures", size, len(d.cells()))
	}
	if links := statsLinks(d); len(links) != 5 || links[4].url != `E:\` {
		t.Errorf("click areas: %v", links)
	}
	d.hasGPU, d.gpu = true, 100
	if c := d.cells()[1]; c != (statCell{"GPU", "100%", 100, levelOK}) {
		t.Errorf("GPU: %v", c)
	}
	if size := statSize(newCanvas(10, 10, 1), d.cells()); size < 11 {
		t.Errorf("text size %v with %d figures", size, len(d.cells()))
	}
	x, _ := statColumn(3, 7)
	if links := statsLinks(d); len(links) != 5 || links[1].kind != linkBattery || links[1].x != x-8 || links[0].x+links[0].w > links[1].x+8 {
		t.Errorf("click areas with a GPU: %v", links)
	}
	freeDrawingBuffers()
}

func TestGPUUse(t *testing.T) {
	const radeon, npu = "luid_0x00000000_0x00012074_phys_0", "luid_0x00000000_0x0001412f_phys_0"
	s := []gpuSample{
		{"pid_1_" + radeon + "_eng_0_engtype_3D", 20}, {"pid_2_" + radeon + "_eng_0_engtype_3D", 15},
		{"pid_1_" + radeon + "_eng_1_engtype_Copy", 30}, {"pid_1_" + npu + "_eng_0_engtype_Compute", 90},
	}
	use, over, ok := gpuUse(s, nil)
	if use != 35 || !ok {
		t.Errorf("the busiest engine: %v %v", use, ok)
	}
	s = append(s, gpuSample{"pid_2_" + radeon + "_eng_2_engtype_Compute 0", 274.6})
	if use, over, _ = gpuUse(s, over); use != 35 {
		t.Errorf("a momentary jump: %v", use)
	}
	if use, _, _ = gpuUse(s, over); use != 100 {
		t.Errorf("busy twice in a row: %v", use)
	}
	if _, _, ok = gpuUse(s[3:4], nil); ok {
		t.Error("an AI chip alone isn't a GPU")
	}
	if _, _, ok = gpuUse(nil, nil); ok {
		t.Error("no counters, but a GPU")
	}
}
