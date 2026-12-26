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
	freeDrawingBuffers()
}
